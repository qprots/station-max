package proxy

import (
	"bytes"
	"context"
	"errors"
	"github.com/xtaci/smux"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

func socksAddress(target string) ([]byte, error) {
	host, ps, e := net.SplitHostPort(target)
	port, pe := strconv.Atoi(ps)
	if e != nil || pe != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid target")
	}
	if ip := net.ParseIP(host); ip != nil {
		return udpAddress(&net.UDPAddr{IP: ip, Port: port}), nil
	}
	if len(host) > 255 {
		return nil, errors.New("host too long")
	}
	return append(append([]byte{3, byte(len(host))}, []byte(host)...), byte(port>>8), byte(port)), nil
}
func openSOCKSUDP(ctx context.Context, c ExitConfig) (net.Conn, *net.UDPConn, error) {
	control, e := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", c.Address)
	if e != nil {
		return nil, nil, e
	}
	ok := false
	defer func() {
		if !ok {
			control.Close()
		}
	}()
	control.SetDeadline(time.Now().Add(12 * time.Second))
	method := byte(0)
	if c.Username != "" {
		method = 2
	}
	if writeAll(control, []byte{5, 1, method}) != nil {
		return nil, nil, io.ErrUnexpectedEOF
	}
	var response [2]byte
	if _, e = io.ReadFull(control, response[:]); e != nil || response != [2]byte{5, method} {
		return nil, nil, errors.New("SOCKS auth rejected")
	}
	if method == 2 {
		auth := append([]byte{1, byte(len(c.Username))}, []byte(c.Username)...)
		auth = append(auth, byte(len(c.Password)))
		auth = append(auth, []byte(c.Password)...)
		if writeAll(control, auth) != nil {
			return nil, nil, io.ErrUnexpectedEOF
		}
		if _, e = io.ReadFull(control, response[:]); e != nil || response[1] != 0 {
			return nil, nil, errors.New("SOCKS password rejected")
		}
	}
	if writeAll(control, []byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}) != nil {
		return nil, nil, io.ErrUnexpectedEOF
	}
	var h [4]byte
	if _, e = io.ReadFull(control, h[:]); e != nil || h[0] != 5 || h[1] != 0 || h[2] != 0 {
		return nil, nil, errors.New("SOCKS UDP unavailable")
	}
	host, port, e := readUDPAddress(control, h[3])
	if e != nil {
		return nil, nil, e
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host, _, _ = net.SplitHostPort(control.RemoteAddr().String())
	}
	addr, e := net.ResolveUDPAddr("udp", net.JoinHostPort(host, strconv.Itoa(port)))
	if e != nil {
		return nil, nil, e
	}
	socket, e := net.DialUDP("udp", nil, addr)
	if e != nil {
		return nil, nil, e
	}
	control.SetDeadline(time.Time{})
	ok = true
	return control, socket, nil
}
func handleUDPUpstream(ctx context.Context, s *smux.Stream, c ExitConfig) {
	var tag [2]byte
	if _, e := io.ReadFull(s, tag[:]); e != nil || tag != [2]byte{'U', 1} {
		return
	}
	if c.Mode == "http" {
		handleHTTPDNS(ctx, s, c)
		return
	}
	control, socket, e := openSOCKSUDP(ctx, c)
	if e != nil {
		writeAll(s, []byte{1})
		return
	}
	defer control.Close()
	defer socket.Close()
	if writeAll(s, []byte{0}) != nil {
		return
	}
	s.SetDeadline(time.Time{})
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done); socket.Close(); control.Close(); s.Close() }) }
	defer stop()
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-done:
		}
	}()
	go func() { io.Copy(io.Discard, control); stop() }()
	go func() {
		defer stop()
		buf := make([]byte, 65535)
		for {
			n, e := socket.Read(buf)
			if e != nil {
				return
			}
			if _, _, e = udpTarget(buf[:n]); e != nil {
				continue
			}
			if writeUDPFrame(s, buf[:n]) != nil {
				return
			}
		}
	}()
	for {
		frame, e := readUDPFrame(s)
		if e != nil {
			return
		}
		if _, _, e = udpTarget(frame); e != nil {
			continue
		}
		if _, e = socket.Write(frame); e != nil {
			return
		}
	}
}

// HTTP CONNECT carries only DNS via DoH; other datagrams are dropped.
var globalDNSSlots = make(chan struct{}, 8)

func handleHTTPDNS(ctx context.Context, s *smux.Stream, c ExitConfig) {
	if writeAll(s, []byte{0}) != nil {
		return
	}
	s.SetDeadline(time.Time{})
	var writes sync.Mutex
	slots := make(chan struct{}, 8)
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	transport := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, target string) (net.Conn, error) { return c.dial(ctx, target) }, TLSHandshakeTimeout: 8 * time.Second, MaxIdleConns: 2, MaxIdleConnsPerHost: 2, IdleConnTimeout: 20 * time.Second, DisableCompression: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		frame, e := readUDPFrame(s)
		if e != nil {
			return
		}
		target, payload, e := udpTarget(frame)
		_, ps, _ := net.SplitHostPort(target)
		if e != nil || ps != "53" || len(payload) < 12 || len(payload) > 65535 {
			continue
		}
		header := append([]byte(nil), frame[:len(frame)-len(payload)]...)
		select {
		case slots <- struct{}{}:
		default:
			continue
		}
		select {
		case globalDNSSlots <- struct{}{}:
		default:
			<-slots
			continue
		}
		go func(payload, header []byte) {
			defer func() { <-slots; <-globalDNSSlots }()
			answer, e := dohResponse(child, client, "https://cloudflare-dns.com/dns-query", payload)
			if e != nil {
				return
			}
			writes.Lock()
			defer writes.Unlock()
			writeUDPFrame(s, append(header, answer...))
		}(append([]byte(nil), payload...), header)
	}
}
func dohResponse(ctx context.Context, client *http.Client, endpoint string, query []byte) ([]byte, error) {
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(query))
	if e != nil {
		return nil, e
	}
	request.Header.Set("Content-Type", "application/dns-message")
	request.Header.Set("Accept", "application/dns-message")
	response, e := client.Do(request)
	if e != nil {
		return nil, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || !strings.HasPrefix(strings.ToLower(response.Header.Get("Content-Type")), "application/dns-message") {
		return nil, errors.New("upstream DNS rejected")
	}
	answer, e := io.ReadAll(io.LimitReader(response.Body, 65536))
	if e != nil || len(answer) < 12 || len(answer) > 65535 {
		return nil, errors.New("invalid upstream DNS response")
	}
	copy(answer[:2], query[:2])
	return answer, nil
}

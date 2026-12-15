package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/xtaci/smux"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

func udpTarget(packet []byte) (string, []byte, error) {
	if len(packet) < 4 || packet[0] != 0 || packet[1] != 0 || packet[2] != 0 {
		return "", nil, errors.New("invalid or fragmented SOCKS UDP packet")
	}
	r := bytes.NewReader(packet[4:])
	host, port, err := readUDPAddress(r, packet[3])
	if err != nil || port == 0 {
		return "", nil, errors.New("invalid UDP destination")
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), packet[len(packet)-r.Len():], nil
}
func readUDPAddress(r io.Reader, atyp byte) (string, int, error) {
	var host string
	switch atyp {
	case 1, 4:
		n := 4
		if atyp == 4 {
			n = 16
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(r, b); e != nil {
			return "", 0, e
		}
		host = net.IP(b).String()
	case 3:
		var n [1]byte
		if _, e := io.ReadFull(r, n[:]); e != nil || n[0] == 0 {
			return "", 0, errors.New("invalid UDP host")
		}
		b := make([]byte, int(n[0]))
		if _, e := io.ReadFull(r, b); e != nil {
			return "", 0, e
		}
		for _, c := range b {
			if c <= 32 || c >= 127 || c == ':' || c == '/' || c == '\\' {
				return "", 0, errors.New("invalid UDP hostname")
			}
		}
		host = string(b)
	default:
		return "", 0, errors.New("unsupported UDP address")
	}
	var port [2]byte
	if _, e := io.ReadFull(r, port[:]); e != nil {
		return "", 0, e
	}
	return host, int(binary.BigEndian.Uint16(port[:])), nil
}
func udpAddress(a *net.UDPAddr) []byte {
	ip := a.IP.To4()
	kind := byte(1)
	if ip == nil {
		ip = a.IP.To16()
		kind = 4
	}
	b := append([]byte{kind}, ip...)
	return append(b, byte(a.Port>>8), byte(a.Port))
}
func writeUDPFrame(w io.Writer, p []byte) error {
	if len(p) < 4 || len(p) > 65535 {
		return errors.New("invalid UDP frame size")
	}
	var n [2]byte
	binary.BigEndian.PutUint16(n[:], uint16(len(p)))
	if e := writeAll(w, n[:]); e != nil {
		return e
	}
	return writeAll(w, p)
}
func readUDPFrame(r io.Reader) ([]byte, error) {
	var h [2]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return nil, e
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n < 4 {
		return nil, errors.New("invalid UDP frame")
	}
	b := make([]byte, n)
	_, e := io.ReadFull(r, b)
	return b, e
}

func handleUDPAssociate(ctx context.Context, c net.Conn, session *smux.Session, atyp byte) {
	host, _, err := readUDPAddress(c, atyp)
	if err != nil {
		reply(c, 8)
		return
	}
	if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
		reply(c, 2)
		return
	}
	localHost, _, _ := net.SplitHostPort(c.LocalAddr().String())
	localIP := net.ParseIP(localHost)
	if localIP == nil {
		localIP = net.IPv4(127, 0, 0, 1)
	}
	socket, err := net.ListenUDP("udp", &net.UDPAddr{IP: localIP})
	if err != nil {
		reply(c, 1)
		return
	}
	defer socket.Close()
	stream, err := session.OpenStream()
	if err != nil {
		reply(c, 1)
		return
	}
	defer stream.Close()
	stream.SetDeadline(time.Now().Add(15 * time.Second))
	if writeAll(stream, []byte{0, 0, 'U', 1}) != nil {
		return
	}
	var status [1]byte
	if _, err = io.ReadFull(stream, status[:]); err != nil || status[0] != 0 {
		reply(c, 1)
		return
	}
	if writeAll(c, append([]byte{5, 0, 0}, udpAddress(socket.LocalAddr().(*net.UDPAddr))...)) != nil {
		return
	}
	c.SetDeadline(time.Time{})
	stream.SetDeadline(time.Time{})
	var mu sync.Mutex
	var peer *net.UDPAddr
	var once sync.Once
	done := make(chan struct{})
	stop := func() { once.Do(func() { close(done); socket.Close(); stream.Close(); c.Close() }) }
	defer stop()
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-done:
		}
	}()
	go func() { _, _ = io.Copy(io.Discard, c); stop() }()
	go func() {
		defer stop()
		for {
			b, e := readUDPFrame(stream)
			if e != nil {
				return
			}
			mu.Lock()
			address := peer
			mu.Unlock()
			if address != nil {
				_, _ = socket.WriteToUDP(b, address)
			}
		}
	}()
	b := make([]byte, 65535)
	for {
		n, address, e := socket.ReadFromUDP(b)
		if e != nil {
			return
		}
		if !address.IP.IsLoopback() {
			continue
		}
		mu.Lock()
		if peer == nil {
			peer = address
		}
		valid := peer.IP.Equal(address.IP) && peer.Port == address.Port
		mu.Unlock()
		if !valid {
			continue
		}
		if _, _, e = udpTarget(b[:n]); e != nil {
			continue
		}
		if writeUDPFrame(stream, b[:n]) != nil {
			return
		}
	}
}
func handleUDPExit(ctx context.Context, s *smux.Stream) {
	var tag [2]byte
	if _, e := io.ReadFull(s, tag[:]); e != nil || tag != [2]byte{'U', 1} {
		return
	}
	packet, err := net.ListenPacket("udp", ":0")
	if err != nil {
		_ = writeAll(s, []byte{1})
		return
	}
	defer packet.Close()
	if writeAll(s, []byte{0}) != nil {
		return
	}
	s.SetDeadline(time.Time{})
	var mu sync.Mutex
	allowed := map[string]time.Time{}
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done); packet.Close(); s.Close() }) }
	defer stop()
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-done:
		}
	}()
	go func() {
		defer stop()
		b := make([]byte, 65535)
		for {
			n, source, e := packet.ReadFrom(b)
			if e != nil {
				return
			}
			address, ok := source.(*net.UDPAddr)
			if !ok {
				continue
			}
			mu.Lock()
			last, ok := allowed[address.String()]
			mu.Unlock()
			if !ok || time.Since(last) > 3*time.Minute {
				continue
			}
			reply := append([]byte{0, 0, 0}, udpAddress(address)...)
			reply = append(reply, b[:n]...)
			if writeUDPFrame(s, reply) != nil {
				return
			}
		}
	}()
	for {
		b, e := readUDPFrame(s)
		if e != nil {
			return
		}
		target, payload, e := udpTarget(b)
		if e != nil || len(payload) > 65507 {
			continue
		}
		address, e := net.ResolveUDPAddr("udp", target)
		if e != nil {
			continue
		}
		mu.Lock()
		if len(allowed) >= 256 {
			for k, t := range allowed {
				if time.Since(t) > 3*time.Minute {
					delete(allowed, k)
				}
			}
		}
		if _, existing := allowed[address.String()]; existing || len(allowed) < 256 {
			allowed[address.String()] = time.Now()
		}
		_, ok := allowed[address.String()]
		mu.Unlock()
		if ok {
			_, _ = packet.WriteTo(payload, address)
		}
	}
}

package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	xproxy "golang.org/x/net/proxy"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ExitConfig selects one outbound route; failed upstreams never fall back to direct.
type ExitConfig struct {
	Mode     string `json:"mode"`
	Address  string `json:"address,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (c ExitConfig) Validate() error {
	if c.Mode == "" || c.Mode == "direct" {
		return nil
	}
	if c.Mode != "socks5" && c.Mode != "http" {
		return errors.New("unsupported upstream mode")
	}
	host, port, e := net.SplitHostPort(c.Address)
	n, pe := strconv.Atoi(port)
	if e != nil || pe != nil || host == "" || n < 1 || n > 65535 || strings.ContainsAny(c.Address+c.Username+c.Password, "\r\n") || len(c.Username) > 255 || len(c.Password) > 255 {
		return errors.New("invalid upstream settings")
	}
	return nil
}
func (c ExitConfig) dial(ctx context.Context, target string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second}
	switch c.Mode {
	case "", "direct":
		return d.DialContext(ctx, "tcp", target)
	case "socks5":
		var auth *xproxy.Auth
		if c.Username != "" {
			auth = &xproxy.Auth{User: c.Username, Password: c.Password}
		}
		p, e := xproxy.SOCKS5("tcp", c.Address, auth, d)
		if e != nil {
			return nil, e
		}
		return p.(xproxy.ContextDialer).DialContext(ctx, "tcp", target)
	case "http":
		conn, e := d.DialContext(ctx, "tcp", c.Address)
		if e != nil {
			return nil, e
		}
		conn.SetDeadline(time.Now().Add(12 * time.Second))
		request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
		if c.Username != "" {
			request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.Username+":"+c.Password)))
		}
		if e = request.Write(conn); e != nil {
			conn.Close()
			return nil, errors.New("HTTP upstream write failed")
		}
		reader := bufio.NewReaderSize(conn, 4096)
		response, e := http.ReadResponse(reader, request)
		if e != nil {
			conn.Close()
			return nil, errors.New("invalid HTTP proxy response")
		}
		if response.StatusCode != 200 {
			conn.Close()
			return nil, fmt.Errorf("HTTP proxy status %d", response.StatusCode)
		}
		conn.SetDeadline(time.Time{})
		return &bufferedConn{Conn: conn, r: reader}, nil
	default:
		return nil, errors.New("unsupported upstream")
	}
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.r.Read(b) }
func (c *bufferedConn) CloseWrite() error {
	if x, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return x.CloseWrite()
	}
	return nil
}
func closeOnContext(ctx context.Context, c io.Closer) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			c.Close()
		case <-done:
		}
	}()
	return func() { close(done) }
}

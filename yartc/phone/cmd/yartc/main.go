package main

import (
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"yartc/internal/callapp"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Println("CALL_ERROR", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) >= 2 && args[0] == "vpn" {
		return runVPN(ctx, args[1], args[2:])
	}
	if len(args) >= 1 && args[0] == "proxy" {
		return runProxy(ctx, args[1:])
	}
	if len(args) >= 1 && args[0] == "bench-sink" {
		return runBenchSink(ctx, args[1:])
	}
	if len(args) >= 1 && args[0] == "bench" {
		return runBenchClient(ctx, args[1:])
	}
	return callapp.Run(ctx, args)
}

// runBenchSink serves a local TCP throughput sink/source:
// first byte 'U': discard incoming bytes and reply with 8-byte big-endian byte count at EOF;
// first byte 'D' + 8-byte big-endian size: stream that many bytes to client.
func runBenchSink(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench-sink", flag.ContinueOnError)
	listen := fs.String("listen", "127.0.0.1:18080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	go func() { <-ctx.Done(); _ = ln.Close() }()
	fmt.Println("BENCH_SINK_READY", ln.Addr().String())
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func(conn net.Conn) {
			defer conn.Close()
			var op [1]byte
			if _, err := io.ReadFull(conn, op[:]); err != nil {
				return
			}
			buf := make([]byte, 32*1024)
			if op[0] == 'U' {
				n, _ := io.CopyBuffer(io.Discard, conn, buf)
				var out [8]byte
				binary.BigEndian.PutUint64(out[:], uint64(n))
				_, _ = conn.Write(out[:])
				return
			}
			if op[0] == 'D' {
				var sz [8]byte
				if _, err := io.ReadFull(conn, sz[:]); err != nil {
					return
				}
				rem := int64(binary.BigEndian.Uint64(sz[:]))
				for rem > 0 {
					chunk := min(int64(len(buf)), rem)
					w, err := conn.Write(buf[:chunk])
					if err != nil {
						return
					}
					rem -= int64(w)
				}
			}
		}(c)
	}
}

func runBenchClient(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	socks := fs.String("socks", "127.0.0.1:1088", "local SOCKS5 proxy")
	target := fs.String("target", "127.0.0.1:18080", "bench-sink target host:port on station")
	bytesN := fs.Int64("bytes", 2*1024*1024, "bytes per direction")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dialTarget := func() (net.Conn, error) {
		c, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", *socks)
		if err != nil {
			return nil, err
		}
		if _, err := c.Write([]byte{5, 1, 0}); err != nil {
			c.Close()
			return nil, err
		}
		var resp [2]byte
		if _, err := io.ReadFull(c, resp[:]); err != nil || resp != [2]byte{5, 0} {
			c.Close()
			return nil, errors.New("SOCKS5 greeting failed")
		}
		host, portStr, err := net.SplitHostPort(*target)
		if err != nil {
			c.Close()
			return nil, err
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || len(host) > 255 {
			c.Close()
			return nil, errors.New("invalid target")
		}
		req := append([]byte{5, 1, 0, 3, byte(len(host))}, []byte(host)...)
		req = append(req, byte(port>>8), byte(port))
		if _, err := c.Write(req); err != nil {
			c.Close()
			return nil, err
		}
		var rep [10]byte
		if _, err := io.ReadFull(c, rep[:]); err != nil || rep[1] != 0 {
			c.Close()
			return nil, fmt.Errorf("SOCKS5 connect failed: %d", rep[1])
		}
		return c, nil
	}

	// Download benchmark
	c, err := dialTarget()
	if err != nil {
		return err
	}
	var cmd [9]byte
	cmd[0] = 'D'
	binary.BigEndian.PutUint64(cmd[1:], uint64(*bytesN))
	start := time.Now()
	if _, err := c.Write(cmd[:]); err != nil {
		c.Close()
		return err
	}
	dlBytes, err := io.CopyN(io.Discard, c, *bytesN)
	c.Close()
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	dlDur := time.Since(start)
	fmt.Printf("DOWNLOAD: %d bytes in %v -> %.2f Mbps\n", dlBytes, dlDur.Round(time.Millisecond), float64(dlBytes)*8/dlDur.Seconds()/1e6)

	// Upload benchmark
	c, err = dialTarget()
	if err != nil {
		return err
	}
	start = time.Now()
	if _, err := c.Write([]byte{'U'}); err != nil {
		c.Close()
		return err
	}
	buf := make([]byte, 32*1024)
	rem := *bytesN
	for rem > 0 {
		n := min(int64(len(buf)), rem)
		w, err := c.Write(buf[:n])
		if err != nil {
			c.Close()
			return fmt.Errorf("upload: %w", err)
		}
		rem -= int64(w)
	}
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	var ack [8]byte
	if _, err := io.ReadFull(c, ack[:]); err != nil {
		c.Close()
		return fmt.Errorf("upload ack: %w", err)
	}
	c.Close()
	ulDur := time.Since(start)
	ulBytes := int64(binary.BigEndian.Uint64(ack[:]))
	fmt.Printf("UPLOAD:   %d bytes in %v -> %.2f Mbps\n", ulBytes, ulDur.Round(time.Millisecond), float64(ulBytes)*8/ulDur.Seconds()/1e6)
	return nil
}

func runProxy(ctx context.Context, args []string) error {
	var path string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--config" {
			path = args[i+1]
		}
	}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil || len(b) > 65536 {
			return fmt.Errorf("private config unavailable")
		}
		ctx = callapp.WithConfig(ctx, b)
	}
	fmt.Println("PROXY_MODE_READY")
	streak := 0
	for ctx.Err() == nil {
		started := time.Now()
		err := callapp.Run(ctx, args)
		if time.Since(started) > 15*time.Second {
			streak = 0
		}
		var delay time.Duration
		if err != nil && ctx.Err() == nil {
			fmt.Println("CALL_ERROR", err)
			streak++
			delay = reconnectDelay(streak, err)
		} else {
			streak = 0
			delay = 3 * time.Second
		}
		if ctx.Err() == nil {
			if delay >= 10*time.Second {
				fmt.Printf("CALL_BACKOFF %s\n", delay.Round(time.Second))
			} else {
				fmt.Println("CALL_RECONNECTING")
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}

func reconnectDelay(streak int, err error) time.Duration {
	if err == nil {
		return 3 * time.Second
	}
	msg := err.Error()
	fastRetryable := strings.Contains(msg, "authenticated call handshake failed") ||
		strings.Contains(msg, "own call status 488") ||
		strings.Contains(msg, "own call status 486")
	if !fastRetryable {
		return 3 * time.Second
	}
	switch {
	case streak <= 4:
		return 300 * time.Millisecond
	case streak <= 6:
		return 15 * time.Second
	default:
		return 60 * time.Second
	}
}

//go:build android

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/xjasonlyu/tun2socks/v2/engine"
	"golang.org/x/sys/unix"
	"net"
	"os"
	"strconv"
	"time"
	"yartc/internal/callapp"
)

func runVPN(ctx context.Context, name string, args []string) error {
	var path string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--config" {
			path = args[i+1]
		}
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 65536 {
		return fmt.Errorf("private config unavailable")
	}
	ctx = callapp.WithConfig(ctx, b)
	c, e := net.DialUnix("unix", nil, &net.UnixAddr{Name: "\x00" + name, Net: "unix"})
	if e != nil {
		return e
	}
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	one := make([]byte, 1)
	oob := make([]byte, unix.CmsgSpace(4))
	_, n, _, _, e := c.ReadMsgUnix(one, oob)
	c.Close()
	if e != nil {
		return e
	}
	messages, e := unix.ParseSocketControlMessage(oob[:n])
	if e != nil {
		return e
	}
	fd := -1
	for _, m := range messages {
		rights, err := unix.ParseUnixRights(&m)
		if err != nil {
			continue
		}
		for _, r := range rights {
			if fd < 0 {
				fd = r
			} else {
				unix.Close(r)
			}
		}
	}
	if fd < 0 {
		return fmt.Errorf("TUN descriptor unavailable")
	}
	defer unix.Close(fd)
	listenAddr := "127.0.0.1:1088"
	var cfgMeta struct {
		Listen string `json:"listen"`
	}
	if json.Unmarshal(b, &cfgMeta) == nil && cfgMeta.Listen != "" {
		listenAddr = cfgMeta.Listen
	}
	engine.Insert(&engine.Key{Device: "fd://" + strconv.Itoa(fd), Proxy: "socks5://" + listenAddr, MTU: 1400, LogLevel: "silent", UDPTimeout: 45 * time.Second})
	engine.Start()
	defer engine.Stop()
	fmt.Println("VPN_TUN_READY")
	streak := 0
	for ctx.Err() == nil {
		started := time.Now()
		e = callapp.Run(ctx, args)
		if time.Since(started) > 15*time.Second {
			streak = 0
		}
		var delay time.Duration
		if e != nil && ctx.Err() == nil {
			fmt.Println("CALL_ERROR", e)
			streak++
			delay = reconnectDelay(streak, e)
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

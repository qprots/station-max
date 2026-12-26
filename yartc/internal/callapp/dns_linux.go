//go:build linux && !android

package callapp

import (
	"context"
	"net"
	"os"
	"strings"
	"time"
)

func init() {
	servers := parseDNSServers(os.Getenv("ALICE_DNS_SERVERS"))
	if len(servers) == 0 {
		if _, err := os.Stat("/etc/resolv.conf"); err == nil {
			return
		}
		if !isAndroidRuntime() {
			return
		}
		servers = []string{"77.88.8.8", "1.1.1.1"}
	}
	endpoints := make([]string, 0, len(servers))
	for _, s := range servers {
		endpoints = append(endpoints, net.JoinHostPort(s, "53"))
	}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var lastErr error
			dialer := &net.Dialer{Timeout: 4 * time.Second}
			for _, ep := range endpoints {
				conn, err := dialer.DialContext(ctx, network, ep)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}

func parseDNSServers(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(part)
		if addr == "" {
			continue
		}
		if net.ParseIP(strings.SplitN(addr, "%", 2)[0]) != nil {
			out = append(out, addr)
		}
	}
	return out
}

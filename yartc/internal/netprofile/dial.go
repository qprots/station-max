// Package netprofile uses Android-resolved addresses without changing TLS hostnames.
package netprofile

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"sync"
	"time"
)

var once sync.Once
var addresses map[string][]string

func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	once.Do(func() {
		b := os.Getenv("ALICE_HOST_ADDRESSES")
		if len(b) < 8192 {
			_ = json.Unmarshal([]byte(b), &addresses)
		}
	})
	host, port, err := net.SplitHostPort(address)
	if err == nil && (host == "alicesbc.tel.yandex.net" || host == "uniproxy.alice.yandex.net") {
		for _, ip := range addresses[host] {
			parsed := net.ParseIP(ip)
			if parsed == nil || (network == "tcp4" && parsed.To4() == nil) {
				continue
			}
			attempt, cancel := context.WithTimeout(ctx, 4*time.Second)
			conn, e := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(attempt, network, net.JoinHostPort(ip, port))
			cancel()
			if e == nil {
				return conn, nil
			}
		}
	}
	return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, address)
}

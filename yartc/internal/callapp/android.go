//go:build android

package callapp

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/wlynxg/anet"
)

// use DNS from ConnectivityManager; Android has no resolv.conf
func init() {
	if sdk, err := strconv.Atoi(os.Getenv("ALICE_ANDROID_SDK")); err == nil && sdk >= 30 {
		anet.SetAndroidVersion(11)
	}
	for _, address := range strings.Split(os.Getenv("ALICE_DNS_SERVERS"), ",") {
		if net.ParseIP(strings.SplitN(address, "%", 2)[0]) == nil {
			continue
		}
		endpoint := net.JoinHostPort(address, "53")
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, endpoint)
		}}
		break
	}
}

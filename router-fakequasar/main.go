package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

//go:embed ca-certificates.crt
var caBundle []byte

const maxDeviceID = "X117HW10060M9E"

var (
	syncFile   string
	modeFile   string
	tokenFile  string
	serviceIP  = "10.15.11.3"
	upstreamIP = "213.180.193.230"
	logger     = log.New(os.Stdout, "", log.LstdFlags)
	// live DNS cache: host -> {ips, expires}
	dnsMu    sync.Mutex
	dnsCache = map[string]dnsEntry{}
)

type dnsEntry struct {
	ips     []string
	expires time.Time
}

var extResolver = &net.Resolver{
	PreferGo: true,
	Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		d := net.Dialer{Timeout: 3 * time.Second}
		var lastErr error
		for _, srv := range []string{"77.88.8.8:53", "1.1.1.1:53", "8.8.8.8:53"} {
			c, err := d.DialContext(ctx, "udp", srv)
			if err == nil {
				return c, nil
			}
			lastErr = err
		}
		return nil, lastErr
	},
}

func resolveHost(ctx context.Context, host string) []string {
	host = strings.ToLower(host)
	dnsMu.Lock()
	if e, ok := dnsCache[host]; ok && time.Now().Before(e.expires) && len(e.ips) > 0 {
		dnsMu.Unlock()
		return e.ips
	}
	dnsMu.Unlock()
	ctx2, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	addrs, err := extResolver.LookupIPAddr(ctx2, host)
	var ips []string
	if err == nil {
		for _, a := range addrs {
			if a.IP.To4() != nil {
				ips = append(ips, a.IP.String())
			}
		}
	}
	if len(ips) == 0 {
		if host == "quasar.yandex.net" || host == "quasar.yandex.ru" || host == "scbh.yandex.net" {
			ips = []string{upstreamIP}
		} else {
			// system fallback (may use router resolver; only for non-overridden hosts)
			if a, e := net.LookupHost(host); e == nil {
				for _, ip := range a {
					if net.ParseIP(ip).To4() != nil {
						ips = append(ips, ip)
					}
				}
			}
		}
	}
	if len(ips) > 0 {
		dnsMu.Lock()
		dnsCache[host] = dnsEntry{ips: ips, expires: time.Now().Add(5 * time.Minute)}
		dnsMu.Unlock()
	}
	return ips
}

func dialUpstream(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	if ip := net.ParseIP(host); ip != nil {
		return d.DialContext(ctx, network, addr)
	}
	ips := resolveHost(ctx, host)
	if len(ips) == 0 {
		ips = []string{upstreamIP}
	}
	var lastErr error
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func rootPool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AppendCertsFromPEM(caBundle)
	return p
}

func cleanHost(h string) string {
	h = strings.TrimSpace(h)
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	switch h {
	case "quasar.yandex.net", "quasar.yandex.ru", "scbh.yandex.net":
		return h
	}
	return "quasar.yandex.net"
}

func isMaxRequest(r *http.Request) bool {
	q := r.URL.Query()
	if q.Get("platform") == "yandexstation_2" {
		return true
	}
	if strings.Contains(q.Get("device_id"), maxDeviceID) {
		return true
	}
	if strings.Contains(strings.ToLower(r.UserAgent()), "yandexstation_2") {
		return true
	}
	if strings.Contains(r.URL.Path, maxDeviceID) {
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func currentSyncMode() string {
	b, err := os.ReadFile(modeFile)
	if err != nil {
		return "bridge"
	}
	m := strings.TrimSpace(strings.ToLower(string(b)))
	if m == "yandex" {
		return "yandex"
	}
	return "bridge"
}

func loadSync() ([]byte, error) {
	b, err := os.ReadFile(syncFile)
	if err != nil {
		return nil, err
	}
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	if currentSyncMode() == "yandex" {
		b = bytes.ReplaceAll(b, []byte("ws://127.0.0.1:8443/uni.ws"), []byte("wss://uniproxy.alice.yandex.net/uni.ws"))
	}
	return b, nil
}

func makeProxy(targetHost string, transport *http.Transport) *httputil.ReverseProxy {
	target := &url.URL{Scheme: "https", Host: targetHost}
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.URL.Scheme = "https"
		req.URL.Host = targetHost
		req.Host = targetHost
		req.Header.Set("X-Forwarded-Host", req.Host)
	}
	rp.Transport = transport
	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.Printf("PROXY ERROR host=%s path=%s err=%v", targetHost, r.URL.Path, err)
		http.Error(w, "upstream error", http.StatusBadGateway)
	}
	rp.ErrorLog = log.New(io.Discard, "", 0)
	return rp
}

func otaBlockedPath(p string) bool {
	lp := strings.ToLower(p)
	return strings.Contains(lp, "/yandexstation_2/ota/") || strings.HasPrefix(lp, "/ota/")
}


func iptablesPath() string {
	ipt := "/opt/sbin/iptables"
	if _, err := os.Stat(ipt); err != nil {
		return "iptables"
	}
	return ipt
}

func cleanupLegacyFirewall() {
	ipt := iptablesPath()
	oldIP := "10.15.11.2"
	rules := [][]string{
		{"-t", "mangle", "-D", "INPUT", "-d", oldIP, "-p", "tcp", "--dport", "443", "-j", "ACCEPT"},
		{"-D", "INPUT", "-d", oldIP, "-p", "tcp", "--dport", "443", "-j", "ACCEPT"},
	}
	for _, port := range []string{"443", "80"} {
		rules = append(rules, []string{"-t", "nat", "-D", "PREROUTING", "-i", "br0", "!", "-s", "10.15.11.81/32", "-d", oldIP + "/32", "-p", "tcp", "--dport", port, "-j", "DNAT", "--to-destination", "213.180.193.230:" + port})
	}
	for _, rule := range rules {
		for i := 0; i < 16; i++ {
			if exec.Command(ipt, rule...).Run() != nil {
				break
			}
		}
	}
}

func ensureFirewall() {
	ipt := iptablesPath()
	check := func(table string, args ...string) bool {
		base := []string{}
		if table != "" {
			base = append(base, "-t", table)
		}
		base = append(base, "-C", "INPUT", "-d", serviceIP, "-p", "tcp", "--dport", "443", "-j", "ACCEPT")
		return exec.Command(ipt, base...).Run() == nil
	}
	add := func(table string) {
		args := []string{}
		if table != "" {
			args = append(args, "-t", table)
		}
		args = append(args, "-I", "INPUT", "1", "-d", serviceIP, "-p", "tcp", "--dport", "443", "-j", "ACCEPT")
		if err := exec.Command(ipt, args...).Run(); err != nil {
			logger.Printf("firewall rule error (%s): %v", table, err)
		} else {
			logger.Printf("firewall bypass added (%s)", table)
		}
	}
	if !check("mangle") {
		add("mangle")
	}
	if !check("") {
		add("")
	}
	// Non-Max LAN clients must reach real Yandex even though DNS points
	// quasar.yandex.net/.ru to our router service IP.
	for _, port := range []string{"443", "80"} {
		cargs := []string{"-t", "nat", "-C", "PREROUTING", "-i", "br0", "!", "-s", "10.15.11.81/32", "-d", serviceIP + "/32", "-p", "tcp", "--dport", port, "-j", "DNAT", "--to-destination", "213.180.193.230:" + port}
		if exec.Command(ipt, cargs...).Run() == nil {
			continue
		}
		iargs := []string{"-t", "nat", "-I", "PREROUTING", "1", "-i", "br0", "!", "-s", "10.15.11.81/32", "-d", serviceIP + "/32", "-p", "tcp", "--dport", port, "-j", "DNAT", "--to-destination", "213.180.193.230:" + port}
		if err := exec.Command(ipt, iargs...).Run(); err != nil {
			logger.Printf("nat bypass error (port %s): %v", port, err)
		} else {
			logger.Printf("nat bypass added (port %s)", port)
		}
	}
}

func firewallKeeper() {
	ensureFirewall()
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for range t.C {
		ensureFirewall()
	}
}

func main() {
	listen := flag.String("listen", "10.15.11.3:443", "TLS listen address")
	httpListen := flag.String("http", "10.15.11.3:80", "HTTP listen address")
	certPath := flag.String("cert", "/opt/etc/fakequasar/fullchain.pem", "certificate chain")
	keyPath := flag.String("key", "/opt/etc/fakequasar/quasar-all.key", "private key")
	syncPath := flag.String("sync", "/opt/etc/fakequasar/sync.json", "sync json file")
	modePath := flag.String("mode-file", "/opt/etc/fakequasar/mode", "sync mode file (bridge|yandex)")
	tokenPath := flag.String("token-file", "/opt/etc/fakequasar/mode_token", "admin token file")
	up := flag.String("upstream", "", "ignored compatibility flag")
	flag.Parse()
	_ = up
	if host, _, err := net.SplitHostPort(*listen); err == nil {
		if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
			serviceIP = host
		}
	}
	cleanupLegacyFirewall()
	syncFile = *syncPath
	modeFile = *modePath
	tokenFile = *tokenPath

	cert, err := tls.LoadX509KeyPair(*certPath, *keyPath)
	if err != nil {
		logger.Fatalf("load keypair: %v", err)
	}
	pool := rootPool()
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialUpstream,
		ForceAttemptHTTP2:     false,
		TLSClientConfig:       &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
	}
	proxies := map[string]*httputil.ReverseProxy{
		"quasar.yandex.net": makeProxy("quasar.yandex.net", transport),
		"quasar.yandex.ru":  makeProxy("quasar.yandex.ru", transport),
		"scbh.yandex.net":   makeProxy("scbh.yandex.net", transport),
	}

	handler := func(useTLS bool) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := cleanHost(r.Host)
			path := r.URL.Path
			lp := strings.ToLower(path)

			if path == "/__fakequasar/health" {
				writeJSON(w, 200, []byte(`{"status":"ok","service":"fakequasar"}`))
				return
			}
			if path == "/__fakequasar/mode" {
				if r.Method == http.MethodGet {
					writeJSON(w, 200, []byte(`{"mode":"`+currentSyncMode()+`"}`))
					return
				}
				if r.Method != http.MethodPost {
					http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
					return
				}
				tokRaw, _ := os.ReadFile(tokenFile)
				want := strings.TrimSpace(string(tokRaw))
				if want == "" || r.Header.Get("X-Panel-Token") != want {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				var req struct {
					Mode string `json:"mode"`
				}
				if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req) != nil || (req.Mode != "bridge" && req.Mode != "yandex") {
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				if err := os.WriteFile(modeFile, []byte(req.Mode+"\n"), 0644); err != nil {
					http.Error(w, "write mode: "+err.Error(), http.StatusInternalServerError)
					return
				}
				logger.Printf("sync mode set to %s", req.Mode)
				writeJSON(w, 200, []byte(`{"ok":true,"mode":"`+req.Mode+`"}`))
				return
			}
			if !useTLS {
				if strings.HasSuffix(lp, "/generate_204") || lp == "/generate_204" {
					w.WriteHeader(204)
					return
				}
				if otaBlockedPath(path) {
					http.Error(w, "ota blocked", http.StatusForbidden)
					return
				}
				http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusMovedPermanently)
				return
			}

			if lp == "/generate_204" {
				w.WriteHeader(204)
				return
			}

			if strings.Contains(lp, "get_sync_info") {
				if isMaxRequest(r) {
					b, err := loadSync()
					if err != nil {
						logger.Printf("SYNC load error: %v", err)
						http.Error(w, "sync error", 500)
						return
					}
					logger.Printf("SYNC max -> local template (%d bytes) platform=%s dev=%s", len(b), r.URL.Query().Get("platform"), r.URL.Query().Get("device_id"))
					writeJSON(w, 200, b)
					return
				}
				proxies[host].ServeHTTP(w, r)
				return
			}

			if otaBlockedPath(path) {
				logger.Printf("OTA path blocked: %s", path)
				http.Error(w, "ota blocked", http.StatusForbidden)
				return
			}

			if strings.Contains(lp, "check_updates") || strings.Contains(lp, "allow_update") {
				if isMaxRequest(r) {
					logger.Printf("OTA check blocked: %s", path)
					if strings.Contains(lp, "allow_update") {
						writeJSON(w, 200, []byte(`{"allow":false}`))
					} else {
						writeJSON(w, 200, []byte(`{"hasUpdate":false}`))
					}
					return
				}
				proxies[host].ServeHTTP(w, r)
				return
			}
			if strings.Contains(lp, "confirm_update") && isMaxRequest(r) {
				writeJSON(w, 200, []byte(`false`))
				return
			}
			if strings.Contains(lp, "tv/api/v4/updates") && isMaxRequest(r) {
				logger.Printf("OTA v4 updates blocked")
				writeJSON(w, 200, []byte(`{"status":"ok","updates":[]}`))
				return
			}

			proxies[host].ServeHTTP(w, r)
		})
	}

	httpSrv := &http.Server{Addr: *httpListen, Handler: handler(false), ReadHeaderTimeout: 10 * time.Second}
	cipherIDs := []uint16{}
	for _, c := range tls.CipherSuites() {
		cipherIDs = append(cipherIDs, c.ID)
	}
	for _, c := range tls.InsecureCipherSuites() {
		cipherIDs = append(cipherIDs, c.ID)
	}
	tlsSrv := &http.Server{
		Addr:              *listen,
		Handler:           handler(true),
		ReadHeaderTimeout: 15 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS10,
			CipherSuites: cipherIDs,
			Certificates: []tls.Certificate{cert},
		},
	}
	go func() {
		logger.Printf("HTTP listening on %s", *httpListen)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Printf("http server: %v", err)
		}
	}()
	go firewallKeeper()
	logger.Printf("HTTPS listening on %s (sync=%s)", *listen, syncFile)
	if err := tlsSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		logger.Fatalf("https server: %v", err)
	}
}

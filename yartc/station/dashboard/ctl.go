package dashboard

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"yartc/internal/proxy"
)

const ctlSocketName = "ctl.sock"

func (s *Server) serveControl(ctx context.Context) error {
	sockPath := filepath.Join(s.dir, ctlSocketName)
	_ = os.Remove(sockPath)
	l, err := net.Listen("unix", sockPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(sockPath, 0600); err != nil {
		l.Close()
		os.Remove(sockPath)
		return err
	}
	srv := &http.Server{
		Handler:           http.HandlerFunc(s.handleControl),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
		_ = os.Remove(sockPath)
	}()
	err = srv.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ctl/status":
		if r.Method != http.MethodGet {
			break
		}
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		s.mu.Lock()
		cfg := s.cfg
		phase := s.phase
		s.mu.Unlock()
		hasPass := cfg.Outbound.Password != ""
		cfg.Outbound.Password = ""
		s.json(w, 200, map[string]any{
			"label":              cfg.Label,
			"enabled":            cfg.Enabled,
			"phase":              phase,
			"listen":             cfg.Listen,
			"outbound":           cfg.Outbound,
			"proxy_password_set": hasPass,
			"heap_bytes":         mem.HeapAlloc,
			"uptime_seconds":     int(time.Since(s.started).Seconds()),
			"fingerprint":        s.pin,
		})
		return

	case "/ctl/settings":
		if r.Method != http.MethodPost {
			break
		}
		var req struct {
			Enabled      *bool             `json:"enabled,omitempty"`
			Label        *string           `json:"label,omitempty"`
			Outbound     *proxy.ExitConfig `json:"outbound,omitempty"`
			KeepPassword bool              `json:"keep_password,omitempty"`
		}
		if !s.body(w, r, &req) {
			s.json(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		s.mu.Lock()
		old := s.cfg
		next := s.cfg
		if req.Enabled != nil {
			next.Enabled = *req.Enabled
		}
		if req.Label != nil {
			lbl := strings.TrimSpace(*req.Label)
			if lbl == "" || len(lbl) > 80 {
				s.mu.Unlock()
				s.json(w, 400, map[string]string{"error": "invalid label"})
				return
			}
			next.Label = lbl
		}
		if req.Outbound != nil {
			ob := *req.Outbound
			if req.KeepPassword && ob.Password == "" && ob.Mode == old.Outbound.Mode && ob.Address == old.Outbound.Address {
				ob.Password = old.Outbound.Password
			}
			if err := ob.Validate(); err != nil {
				s.mu.Unlock()
				s.json(w, 400, map[string]string{"error": err.Error()})
				return
			}
			next.Outbound = ob
		}
		s.cfg = next
		err := atomicJSON(filepath.Join(s.dir, "dashboard.json"), s.cfg)
		if err != nil {
			s.cfg = old
		}
		s.mu.Unlock()
		if err != nil {
			s.json(w, 500, map[string]string{"error": "failed to save config"})
			return
		}
		s.notify()
		s.json(w, 200, map[string]bool{"ok": true})
		return

	case "/ctl/pair":
		if r.Method != http.MethodPost {
			break
		}
		var req struct {
			Host string `json:"host,omitempty"`
		}
		_ = s.body(w, r, &req)
		host := strings.TrimSpace(req.Host)
		if host == "" {
			host = s.defaultPairHost()
		}
		code := strings.ToUpper(hex.EncodeToString(mustRandom(6)))
		s.mu.Lock()
		s.pair = code
		s.pairUntil = time.Now().Add(2 * time.Minute)
		s.mu.Unlock()
		link := "yartc://pair?url=" + url.QueryEscape("https://"+host) + "&pin=" + s.pin + "&code=" + code
		s.json(w, 200, map[string]any{
			"code":            code,
			"uri":             link,
			"fingerprint":     s.pin,
			"expires_seconds": 120,
		})
		return

	case "/ctl/cloud":
		if r.Method != http.MethodPost {
			break
		}
		var req struct {
			Cloud json.RawMessage `json:"cloud"`
		}
		if !s.body(w, r, &req) || len(req.Cloud) == 0 {
			s.json(w, 400, map[string]string{"error": "invalid cloud.json"})
			return
		}
		if err := s.saveCloud(req.Cloud); err != nil {
			s.json(w, 500, map[string]string{"error": "failed to save cloud.json"})
			return
		}
		s.json(w, 200, map[string]bool{"ok": true})
		return

	case "/ctl/password":
		if r.Method != http.MethodPost {
			break
		}
		var req struct {
			Password string `json:"password"`
		}
		if !s.body(w, r, &req) || len(req.Password) < 12 || len(req.Password) > 128 {
			s.json(w, 400, map[string]string{"error": "password must be 12..128 characters"})
			return
		}
		if err := s.setPassword(req.Password); err != nil {
			s.json(w, 500, map[string]string{"error": "failed to save password"})
			return
		}
		s.json(w, 200, map[string]bool{"ok": true})
		return
	}
	s.json(w, 404, map[string]string{"error": "not found"})
}

func (s *Server) defaultPairHost() string {
	s.mu.Lock()
	listen := s.cfg.Listen
	s.mu.Unlock()
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		port = "8789"
	}
	ip := detectLocalIP()
	if ip == "" {
		ip = "127.0.0.1"
	}
	return net.JoinHostPort(ip, port)
}

func detectLocalIP() string {
	conn, err := net.DialTimeout("udp4", "192.0.2.1:9", time.Second)
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP != nil && !addr.IP.IsLoopback() {
			return addr.IP.String()
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil && !ipnet.IP.IsLoopback() {
				return ipnet.IP.To4().String()
			}
		}
	}
	return ""
}

// ControlRequest calls the running daemon over its private Unix control socket.
func ControlRequest(dir, method, path string, payload any) (map[string]any, error) {
	sockPath := filepath.Join(dir, ctlSocketName)
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sockPath)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}

	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://unix"+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 131072))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if msg, ok := out["error"].(string); ok && msg != "" {
			return nil, errors.New(msg)
		}
		return nil, fmt.Errorf("control HTTP %d", resp.StatusCode)
	}
	return out, nil
}

// OfflineConfigUpdate mutates dashboard.json directly when the station daemon is stopped.
func OfflineConfigUpdate(dir string, fn func(*Config) error) error {
	path := filepath.Join(dir, "dashboard.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return errors.New("station not initialized; run setup first")
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return errors.New("invalid station configuration")
	}
	if err := fn(&cfg); err != nil {
		return err
	}
	return atomicJSON(path, cfg)
}

// OfflineStatus reads static config state when the station daemon is stopped.
func OfflineStatus(dir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, "dashboard.json"))
	if err != nil {
		return Config{}, errors.New("station not initialized")
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, errors.New("invalid station configuration")
	}
	return cfg, nil
}

// OfflineSetCloud saves cloud.json into phone_profile in dashboard.json when stopped.
func OfflineSetCloud(dir string, cloud json.RawMessage) error {
	return OfflineConfigUpdate(dir, func(cfg *Config) error {
		var profile map[string]any
		if len(cfg.PhoneProfile) > 0 {
			_ = json.Unmarshal(cfg.PhoneProfile, &profile)
		}
		if profile == nil {
			profile = make(map[string]any)
		}
		profile["cloud"] = cloud
		raw, err := json.Marshal(profile)
		if err != nil {
			return err
		}
		cfg.PhoneProfile = raw
		return nil
	})
}

// OfflineSetPassword updates the admin API password hash when the daemon is stopped.
func OfflineSetPassword(dir, password string) error {
	if len(password) < 12 || len(password) > 128 {
		return errors.New("password must be 12..128 characters")
	}
	if err := OfflineConfigUpdate(dir, func(cfg *Config) error {
		cfg.Salt = random(24)
		cfg.PasswordHash = hashPassword(password, cfg.Salt)
		return nil
	}); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, "admin-password.txt"))
	return nil
}

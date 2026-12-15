package dashboard

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"golang.org/x/crypto/pbkdf2"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"yartc/internal/callapp"
	"yartc/internal/proxy"
	"yartc/internal/yandex"
)

type Config struct {
	Listen       string           `json:"listen"`
	Label        string           `json:"label"`
	Salt         string           `json:"salt"`
	PasswordHash string           `json:"password_hash"`
	Enabled      bool             `json:"enabled"`
	Outbound     proxy.ExitConfig `json:"outbound"`
	OwnerLogin   string           `json:"owner_login"`
	PhoneProfile json.RawMessage  `json:"phone_profile"`
	OAuthClient  json.RawMessage  `json:"oauth_client,omitempty"`
}
type Server struct {
	dir           string
	mu            sync.Mutex
	cfg           Config
	pin           string
	started       time.Time
	session, csrf string
	expires       time.Time
	pair          string
	pairUntil     time.Time
	attempts      map[string][]time.Time
	loginLock     sync.Mutex
	cancel        context.CancelFunc
	changed       chan struct{}
	phase         string
}

func random(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func hashPassword(password, salt string) string {
	return base64.StdEncoding.EncodeToString(pbkdf2.Key([]byte(password), []byte(salt), 200000, 32, sha256.New))
}

func (s *Server) saveCloud(cloud json.RawMessage) error {
	s.mu.Lock()
	old := s.cfg
	var profile map[string]any
	if len(s.cfg.PhoneProfile) > 0 {
		_ = json.Unmarshal(s.cfg.PhoneProfile, &profile)
	}
	if profile == nil {
		profile = make(map[string]any)
	}
	profile["cloud"] = cloud
	raw, err := json.Marshal(profile)
	if err == nil {
		s.cfg.PhoneProfile = raw
		err = atomicJSON(filepath.Join(s.dir, "dashboard.json"), s.cfg)
		if err != nil {
			s.cfg = old
		}
	}
	s.mu.Unlock()
	return err
}

func (s *Server) setPassword(password string) error {
	s.loginLock.Lock()
	defer s.loginLock.Unlock()
	s.mu.Lock()
	s.cfg.Salt = random(24)
	s.cfg.PasswordHash = hashPassword(password, s.cfg.Salt)
	err := atomicJSON(filepath.Join(s.dir, "dashboard.json"), s.cfg)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.dir, "admin-password.txt"))
	return nil
}

func Setup(dir string, c Config) (string, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	if _, e := os.Stat(filepath.Join(dir, "dashboard.json")); e == nil {
		return "", errors.New("station already initialized")
	}
	pass := random(18)
	c.Salt = random(24)
	c.PasswordHash = base64.StdEncoding.EncodeToString(pbkdf2.Key([]byte(pass), []byte(c.Salt), 200000, 32, sha256.New))
	if c.Listen == "" {
		c.Listen = "0.0.0.0:8789"
	}
	if c.Label == "" {
		c.Label = "Мини 3"
	}
	if e := c.Outbound.Validate(); e != nil {
		return "", e
	}
	if e := createCertificate(dir); e != nil {
		return "", e
	}
	if e := atomicJSON(filepath.Join(dir, "dashboard.json"), c); e != nil {
		return "", e
	}
	if e := os.WriteFile(filepath.Join(dir, "admin-password.txt"), []byte(pass+"\n"), 0600); e != nil {
		return "", e
	}
	return pass, nil
}
func createCertificate(dir string) error {
	priv, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	pub := &priv.PublicKey
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if e != nil {
		return e
	}
	now := time.Now()
	template := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "YARTC Station"}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(5, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"yartc-station.local", "localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	cert, e := x509.CreateCertificate(rand.Reader, &template, &template, pub, priv)
	if e != nil {
		return e
	}
	key, e := x509.MarshalPKCS8PrivateKey(priv)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(dir, "tls.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}), 0600); e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, "tls.key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600)
}
func New(dir string) (*Server, error) {
	b, e := os.ReadFile(filepath.Join(dir, "dashboard.json"))
	if e != nil || len(b) > 131072 {
		return nil, errors.New("station configuration unavailable")
	}
	s := &Server{dir: dir, started: time.Now(), attempts: make(map[string][]time.Time), changed: make(chan struct{}, 1), phase: "idle"}
	if json.Unmarshal(b, &s.cfg) != nil || s.cfg.Outbound.Validate() != nil {
		return nil, errors.New("invalid station configuration")
	}
	block, _ := pem.Decode(mustRead(filepath.Join(dir, "tls.crt")))
	if block == nil {
		return nil, errors.New("invalid certificate")
	}
	sum := sha256.Sum256(block.Bytes)
	s.pin = hex.EncodeToString(sum[:])
	return s, nil
}
func mustRead(path string) []byte       { b, _ := os.ReadFile(path); return b }
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.handle) }
func (s *Server) Serve(ctx context.Context) error {
	go s.worker(ctx)
	go func() {
		if err := s.serveControl(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "control socket:", err)
		}
	}()
	s.notify()
	s.mu.Lock()
	listen := s.cfg.Listen
	s.mu.Unlock()
	server := &http.Server{Addr: listen, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	err := server.ListenAndServeTLS(filepath.Join(s.dir, "tls.crt"), filepath.Join(s.dir, "tls.key"))
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func (s *Server) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
func (s *Server) worker(ctx context.Context) {
	var done chan struct{}
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			if s.cancel != nil {
				s.cancel()
			}
			s.mu.Unlock()
			if done != nil {
				<-done
			}
			return
		case <-s.changed:
			s.mu.Lock()
			if s.cancel != nil {
				s.cancel()
			}
			s.mu.Unlock()
			if done != nil {
				<-done
				done = nil
			}
			s.mu.Lock()
			cfg := s.cfg
			s.mu.Unlock()
			flag := filepath.Join(s.dir, "receiver.enabled")
			if !cfg.Enabled {
				os.Remove(flag)
				s.mu.Lock()
				s.phase = "disabled"
				s.mu.Unlock()
				continue
			}
			if e := os.WriteFile(flag, []byte("enabled"), 0600); e != nil {
				continue
			}
			b, e := os.ReadFile(filepath.Join(s.dir, "exit.json"))
			if e != nil {
				continue
			}
			var call map[string]any
			if json.Unmarshal(b, &call) != nil {
				continue
			}
			call["outbound"] = cfg.Outbound
			active := filepath.Join(s.dir, "active-exit.json")
			if atomicJSON(active, call) != nil {
				continue
			}
			child, cancel := context.WithCancel(ctx)
			s.mu.Lock()
			s.cancel = cancel
			s.mu.Unlock()
			done = make(chan struct{})
			go func() {
				defer close(done)
				lastError := ""
				delay := retryDelay
				for child.Err() == nil {
					report := callapp.WithReporter(child, func(line string) {
						s.mu.Lock()
						defer s.mu.Unlock()
						switch line {
						case "EXIT_READY":
							s.phase = "waiting"
						case "OWN_PROXY_CALL_ACCEPTED":
							s.phase = "calling"
						case "CALL_TRANSPORT_AUTHENTICATED":
							s.phase = "connected"
						case "CALL_CLOSED":
							s.phase = "waiting"
						}
					})
					err := callapp.Run(report, []string{"--role", "exit", "--config", active, "--seconds", "86400"})
					if child.Err() != nil {
						return
					}
					// Retries repeat every few seconds: log only a new reason.
					if err != nil && err.Error() != lastError {
						lastError = err.Error()
						fmt.Println("EXIT_ERROR", lastError)
					}
					delay = nextDelay(delay, err)
					s.mu.Lock()
					s.phase = "reconnecting"
					s.mu.Unlock()
					select {
					case <-child.Done():
						return
					case <-time.After(delay):
					}
				}
			}()
		}
	}
}

const (
	retryDelay    = 3 * time.Second
	rejectedDelay = 30 * time.Second
	maxDelay      = 15 * time.Minute
)

// nextDelay backs off while the call server rejects the sign-in: hammering it
// cannot help and may get the address blocked. Other failures retry quickly.
func nextDelay(previous time.Duration, err error) time.Duration {
	if err != nil && strings.Contains(err.Error(), "authenticated call handshake failed") {
		return 200 * time.Millisecond
	}
	if err == nil || !strings.Contains(err.Error(), "SIP registration status 4") {
		return retryDelay
	}
	return min(max(previous*2, rejectedDelay), maxDelay)
}
func (s *Server) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func (s *Server) body(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") && d.Decode(v) == nil
}
func (s *Server) authenticated(r *http.Request) bool {
	c, e := r.Cookie("alice_session")
	s.mu.Lock()
	defer s.mu.Unlock()
	return e == nil && s.session != "" && time.Now().Before(s.expires) && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.session)) == 1
}
func (s *Server) mutationAllowed(r *http.Request) bool {
	s.mu.Lock()
	csrf := s.csrf
	s.mu.Unlock()
	origin := r.Header.Get("Origin")
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf)) == 1 && csrf != "" && (origin == "" || origin == "https://"+r.Host)
}
func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch r.URL.Path {
	case "/api/login":
		s.login(w, r)
		return
	case "/api/claim":
		s.claim(w, r)
		return
	}
	if !s.authenticated(r) {
		s.json(w, 401, map[string]string{"error": "Войдите в панель"})
		return
	}
	if r.Method != "GET" && !s.mutationAllowed(r) {
		s.json(w, 403, map[string]string{"error": "Повторите вход"})
		return
	}
	switch r.URL.Path {
	case "/api/status":
		if r.Method != "GET" {
			break
		}
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		s.mu.Lock()
		cfg := s.cfg
		phase, csrf := s.phase, s.csrf
		s.mu.Unlock()
		cfg.PasswordHash = ""
		cfg.Salt = ""
		cfg.PhoneProfile = nil
		cfg.OAuthClient = nil
		cfg.OwnerLogin = ""
		hasPass := cfg.Outbound.Password != ""
		cfg.Outbound.Password = ""
		s.json(w, 200, map[string]any{"label": cfg.Label, "enabled": cfg.Enabled, "phase": phase, "outbound": cfg.Outbound, "proxy_password_set": hasPass, "heap_bytes": mem.HeapAlloc, "uptime_seconds": int(time.Since(s.started).Seconds()), "fingerprint": s.pin, "csrf": csrf})
		return
	case "/api/settings":
		if r.Method != "POST" {
			break
		}
		var request struct {
			Enabled      bool             `json:"enabled"`
			Label        string           `json:"label"`
			Outbound     proxy.ExitConfig `json:"outbound"`
			KeepPassword bool             `json:"keep_password"`
		}
		if !s.body(w, r, &request) || request.Outbound.Validate() != nil || len(request.Label) > 80 {
			s.json(w, 400, map[string]string{"error": "Проверьте настройки прокси"})
			return
		}
		s.mu.Lock()
		old := s.cfg
		if request.KeepPassword && request.Outbound.Mode == old.Outbound.Mode && request.Outbound.Address == old.Outbound.Address {
			request.Outbound.Password = old.Outbound.Password
		}
		s.cfg.Enabled = request.Enabled
		s.cfg.Label = request.Label
		s.cfg.Outbound = request.Outbound
		e := atomicJSON(filepath.Join(s.dir, "dashboard.json"), s.cfg)
		if e != nil {
			s.cfg = old
		}
		s.mu.Unlock()
		if e != nil {
			s.json(w, 500, map[string]string{"error": "Не удалось сохранить"})
			return
		}
		s.notify()
		s.json(w, 200, map[string]bool{"ok": true})
		return
	case "/api/pair":
		if r.Method != "POST" {
			break
		}
		code := strings.ToUpper(hex.EncodeToString(mustRandom(6)))
		s.mu.Lock()
		s.pair = code
		s.pairUntil = time.Now().Add(2 * time.Minute)
		s.mu.Unlock()
		link := "yartc://pair?url=https%3A%2F%2F" + r.Host + "&pin=" + s.pin + "&code=" + code
		s.json(w, 200, map[string]any{"code": code, "uri": link, "expires_seconds": 120})
		return
	case "/api/password":
		if r.Method != "POST" {
			break
		}
		var v struct {
			Password string `json:"password"`
		}
		if !s.body(w, r, &v) || len(v.Password) < 12 || len(v.Password) > 128 {
			s.json(w, 400, map[string]string{"error": "Нужно от 12 до 128 символов"})
			return
		}
		if err := s.setPassword(v.Password); err != nil {
			s.json(w, 500, map[string]string{"error": "Ошибка сохранения"})
			return
		}
		s.json(w, 200, map[string]bool{"ok": true})
		return
	case "/api/cloud":
		if r.Method != "POST" {
			break
		}
		var req struct {
			Cloud json.RawMessage `json:"cloud"`
		}
		if !s.body(w, r, &req) || len(req.Cloud) == 0 {
			s.json(w, 400, map[string]string{"error": "Некорректный cloud.json"})
			return
		}
		if err := s.saveCloud(req.Cloud); err != nil {
			s.json(w, 500, map[string]string{"error": "Не удалось сохранить cloud.json"})
			return
		}
		s.json(w, 200, map[string]bool{"ok": true})
		return
	case "/api/logout":
		s.mu.Lock()
		s.session = ""
		s.csrf = ""
		s.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "alice_session", Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		s.json(w, 200, map[string]bool{"ok": true})
		return
	}
	s.json(w, 404, map[string]string{"error": "Не найдено"})
}
func mustRandom(n int) []byte {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return b
}
func (s *Server) rate(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	now := time.Now()
	if len(s.attempts) > 128 {
		for k, v := range s.attempts {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Minute {
				delete(s.attempts, k)
			}
		}
		if len(s.attempts) > 128 {
			return false
		}
	}
	var recent []time.Time
	for _, v := range s.attempts[host] {
		if now.Sub(v) < time.Minute {
			recent = append(recent, v)
		}
	}
	if len(recent) >= 8 {
		return false
	}
	s.attempts[host] = append(recent, now)
	return true
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || !s.rate(r) {
		s.json(w, 429, map[string]string{"error": "Подождите минуту"})
		return
	}
	var v struct {
		Password string `json:"password"`
	}
	if !s.body(w, r, &v) || len(v.Password) > 128 {
		s.json(w, 400, map[string]string{"error": "Нужен пароль"})
		return
	}
	s.loginLock.Lock()
	defer s.loginLock.Unlock()
	s.mu.Lock()
	salt, expected := s.cfg.Salt, s.cfg.PasswordHash
	s.mu.Unlock()
	got := base64.StdEncoding.EncodeToString(pbkdf2.Key([]byte(v.Password), []byte(salt), 200000, 32, sha256.New))
	if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		s.json(w, 401, map[string]string{"error": "Неверный пароль"})
		return
	}
	s.mu.Lock()
	s.session = random(32)
	s.csrf = random(24)
	s.expires = time.Now().Add(8 * time.Hour)
	token, csrf := s.session, s.csrf
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "alice_session", Value: token, Path: "/", MaxAge: 28800, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	s.json(w, 200, map[string]string{"csrf": csrf})
}
func (s *Server) claim(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || !s.rate(r) {
		s.json(w, 429, map[string]string{"error": "Подождите минуту"})
		return
	}
	var v struct {
		Code    string `json:"code"`
		Token   string `json:"token"`
		Prepare bool   `json:"prepare"`
	}
	if !s.body(w, r, &v) {
		s.json(w, 400, map[string]string{"error": "Неверный код"})
		return
	}
	s.mu.Lock()
	validCode := s.pair != "" && time.Now().Before(s.pairUntil) && subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.ReplaceAll(v.Code, " ", ""))), []byte(s.pair)) == 1
	s.mu.Unlock()
	if !validCode {
		s.json(w, 403, map[string]string{"error": "Код истёк или неверен"})
		return
	}
	if !v.Prepare {
		check, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		account, e := yandex.RegisterATS(check, v.Token)
		s.mu.Lock()
		expected := s.cfg.OwnerLogin
		s.mu.Unlock()
		if e != nil || account.ATSLogin != expected {
			s.json(w, 403, map[string]string{"error": "Войдите аккаунтом владельца колонки"})
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pair == "" || time.Now().After(s.pairUntil) || subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.ReplaceAll(v.Code, " ", ""))), []byte(s.pair)) != 1 {
		s.json(w, 403, map[string]string{"error": "Код истёк или неверен"})
		return
	}
	if v.Prepare {
		s.json(w, 200, map[string]any{"oauth_client": s.cfg.OAuthClient, "label": s.cfg.Label})
		return
	}
	var profile map[string]any
	if json.Unmarshal(s.cfg.PhoneProfile, &profile) != nil {
		s.json(w, 500, map[string]string{"error": "Профиль подключения не подготовлен"})
		return
	}
	delete(profile, "sip")
	delete(profile, "ca_file")
	delete(profile, "replay_file")
	profile["station_label"] = s.cfg.Label
	profile["station_pin"] = s.pin
	s.pair = ""
	s.pairUntil = time.Time{}
	s.json(w, 200, profile)
}

// RenewCertificate replaces the local certificate; restart the service afterwards.
func RenewCertificate(dir string) error { return createCertificate(dir) }

// Command yartc-prepare signs in to a Yandex account through the same
// QR/magic-link flow as the Android app, registers an Alice ATS account and
// writes the two private station files: dashboard-setup.json and exit.json.
//
// The helper never prints or logs account tokens. It only writes them to the
// output files with mode 0600.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mdp/qrterminal/v3"
	"golang.org/x/term"
	"google.golang.org/protobuf/encoding/protowire"
	"yartc/internal/callsip"
	"yartc/internal/cloudsdk"
	"yartc/internal/proxy"
	"yartc/internal/yandex"
)

const (
	passportHost = "https://passport.yandex.ru"
	submitURL    = passportHost + "/pwl-yandex/api/passport/auth/password/submit"
	magicURL     = passportHost + "/pwl-yandex/api/passport/auth/magic/code"
	statusURL    = passportHost + "/pwl-yandex/api/passport/auth/magic/code/status"
	sessionURL   = passportHost + "/pwl-yandex/api/passport/sessions/get_session"
	tokenURL     = "https://mobileproxy.passport.yandex.net/1/bundle/oauth/token_by_sessionid"

	// The passport mobile proxy expects the same public Alice client that the
	// Android application uses. The final app token is exchanged separately.
	builtinClientID     = "c0ebe342af7d48fbbbfcf2d2eedb8f9e"
	builtinClientSecret = "ad0a908f0aa341a182a37ecd75bc319e"

	formType  = "application/x-www-form-urlencoded"
	userAgent = "Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36"
	maxResponse = 1 << 20
)

var (
	csrfPattern     = regexp.MustCompile(`__CSRF__ = "([^"]+)"`)
	tokenPattern    = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)
	identityPattern = regexp.MustCompile(`^[A-Za-z0-9_.+\-]{1,128}$`)
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ОШИБКА:", err)
		os.Exit(1)
	}
}

type options struct {
	out        string
	label      string
	listen     string
	enable     bool
	cloudPath  string
	oauthPath  string
	tokenPath  string
	tokenKind  string
	timeout    time.Duration
	noQR       bool
	terminalID string
	keyPath    string
	force      bool
	skipSIP    bool
	skipDevice bool
	quiet      bool
	requireSIP bool
}

func run() error {
	var o options
	flag.StringVar(&o.out, "out", "private", "каталог для dashboard-setup.json и exit.json")
	flag.StringVar(&o.label, "label", "Мини 3", "название колонки в панели")
	flag.StringVar(&o.listen, "listen", "0.0.0.0:8789", "адрес HTTPS-панели")
	flag.BoolVar(&o.enable, "enable", true, "включить приёмник после установки")
	flag.StringVar(&o.cloudPath, "cloud", "", "файл с cloud-профилем (exit.json, dashboard-setup.json или сам объект)")
	flag.StringVar(&o.oauthPath, "oauth-client", "", "oauth_client: файл client_id/client_secret, dashboard.json или quark.cfg; по умолчанию встроенный")
	flag.StringVar(&o.tokenPath, "xtoken-file", "", "файл с готовым x-token/access token (пропустить QR-вход)")
	flag.StringVar(&o.tokenKind, "token-kind", "auto", "тип токена в -xtoken-file: auto, x-token или access-token")
	flag.DurationVar(&o.timeout, "timeout", 5*time.Minute, "сколько ждать подтверждения входа")
	flag.BoolVar(&o.noQR, "no-qr", false, "не рисовать QR-код, только показать ссылку")
	flag.StringVar(&o.terminalID, "terminal-id", "", "фиксированный terminal_id для exit.json")
	flag.StringVar(&o.keyPath, "pairing-key-file", "", "файл с pairing_key (base64, ровно 32 байта)")
	flag.BoolVar(&o.force, "force", false, "перезаписать существующие файлы")
	flag.BoolVar(&o.skipSIP, "skip-sip", false, "не проверять SIP-регистрацию")
	flag.BoolVar(&o.skipDevice, "skip-devices", false, "не запрашивать список колонок")
	flag.BoolVar(&o.quiet, "quiet", false, "не выводить сведения об oauth-клиенте и cloud-профиле")
	flag.BoolVar(&o.requireSIP, "require-sip", false, "остановиться, если сервер звонков отклонил вход")
	flag.Parse()

	if o.timeout <= 0 || o.timeout > 30*time.Minute {
		return errors.New("таймаут должен быть больше нуля и не больше 30 минут")
	}
	if o.tokenKind != "auto" && o.tokenKind != "x-token" && o.tokenKind != "access-token" {
		return errors.New("token-kind должен быть auto, x-token или access-token")
	}
	if o.listen == "" || len(o.listen) > 128 || strings.ContainsAny(o.listen, "\r\n") {
		return errors.New("неверный адрес панели")
	}
	if len(o.label) > 80 || strings.ContainsAny(o.label, "\r\n") {
		return errors.New("неверное название колонки")
	}

	if err := os.MkdirAll(o.out, 0700); err != nil {
		return fmt.Errorf("не удалось создать каталог %s: %w", o.out, err)
	}
	dashPath := filepath.Join(o.out, "dashboard-setup.json")
	exitPath := filepath.Join(o.out, "exit.json")
	if !o.force {
		for _, path := range []string{dashPath, exitPath} {
			if _, err := os.Stat(path); err == nil {
				return fmt.Errorf("файл %s уже существует; используйте -force для перезаписи", path)
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}

	creds, err := loadOAuthClient(o.oauthPath)
	if err != nil {
		return err
	}
	if o.oauthPath == "" && !o.quiet {
		fmt.Println("ПРЕДУПРЕЖДЕНИЕ: -oauth-client не указан; встроенный паспортный клиент может не подходить для ATS/SIP (передайте client_id/client_secret клиента колонки).")
	}

	var cloud json.RawMessage
	if o.cloudPath != "" {
		raw, err := readPrivate(o.cloudPath, 1<<20)
		if err != nil {
			return fmt.Errorf("cloud: %w", err)
		}
		cloud, err = extractCloud(raw)
		if err != nil {
			return err
		}
		if !o.quiet {
			printCloudSummary(cloud)
		}
	} else {
		raw, err := cloudsdk.DefaultTemplateJSON()
		if err != nil {
			return fmt.Errorf("cloud template: %w", err)
		}
		cloud = json.RawMessage(raw)
		fmt.Println("Использую встроенный обезличенный cloud-шаблон.")
		if !o.quiet {
			printCloudSummary(cloud)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	accessToken, err := obtainAccessToken(ctx, o, creds)
	if err != nil {
		return err
	}
	if !validToken(accessToken) {
		return errors.New("получен некорректный access token")
	}

	account, err := yandex.RegisterATS(ctx, accessToken)
	if err != nil {
		return fmt.Errorf("регистрация ATS: %w", err)
	}
	login := account.ATSLogin
	if !identityPattern.MatchString(login) {
		return errors.New("ATS вернул некорректный логин")
	}
	fmt.Println("ATS-логин:", login)

	if !o.skipDevice {
		checkDevices(ctx, accessToken)
	}
	if !o.skipSIP {
		if code := checkSIP(ctx, accessToken, login); o.requireSIP && code == 401 {
			return fmt.Errorf("сервер звонков Яндекса отклонил вход (код %d): не подходит OAuth-клиент, нужен oauth-client.json клиента колонки", code)
		}
	}

	key, err := loadPairingKey(o.keyPath)
	if err != nil {
		return err
	}
	pairingKey := base64.StdEncoding.EncodeToString(key)

	terminal := o.terminalID
	if terminal == "" {
		terminal = randomHex(16)
	}
	if !identityPattern.MatchString(terminal) {
		return errors.New("terminal_id должен состоять из A-Z, a-z, 0-9, _ . + - и быть не длиннее 128 символов")
	}

	oauthJSON, err := json.Marshal(creds)
	if err != nil {
		return err
	}

	dashboard := dashboardSetup{
		Listen:      o.listen,
		Label:       o.label,
		Enabled:     o.enable,
		Outbound:    proxy.ExitConfig{Mode: "direct"},
		OwnerLogin:  login,
		OAuthClient: json.RawMessage(oauthJSON),
		PhoneProfile: phoneProfile{
			PairingKey: pairingKey,
			Cloud:      cloud,
		},
	}
	exit := exitConfig{
		SIP: callsip.Credentials{
			Login:      login,
			Token:      accessToken,
			TerminalID: terminal,
		},
		PairingKey: pairingKey,
		Cloud:      cloud,
	}

	dashboardData, err := json.MarshalIndent(dashboard, "", "  ")
	if err != nil {
		return err
	}
	exitData, err := json.MarshalIndent(exit, "", "  ")
	if err != nil {
		return err
	}
	dashboardData = append(dashboardData, '\n')
	exitData = append(exitData, '\n')

	if err := writePrivate(dashPath, dashboardData); err != nil {
		return fmt.Errorf("не удалось записать %s: %w", dashPath, err)
	}
	if err := writePrivate(exitPath, exitData); err != nil {
		_ = os.Remove(dashPath)
		return fmt.Errorf("не удалось записать %s: %w", exitPath, err)
	}

	printDone(dashPath, exitPath, cloud != nil, o.quiet)
	return nil
}

// ---------------------------------------------------------------------------
// Output schemas

type dashboardSetup struct {
	Listen       string           `json:"listen"`
	Label        string           `json:"label"`
	Enabled      bool             `json:"enabled"`
	Outbound     proxy.ExitConfig `json:"outbound"`
	OwnerLogin   string           `json:"owner_login"`
	OAuthClient  json.RawMessage  `json:"oauth_client"`
	PhoneProfile phoneProfile     `json:"phone_profile"`
}

type phoneProfile struct {
	PairingKey string          `json:"pairing_key"`
	Cloud      json.RawMessage `json:"cloud,omitempty"`
}

type exitConfig struct {
	SIP        callsip.Credentials `json:"sip"`
	PairingKey string              `json:"pairing_key"`
	Cloud      json.RawMessage     `json:"cloud,omitempty"`
}

// cloudProfile mirrors yandex.CloudConfig without depending on the build tag
// that excludes the cloud code from the compact station binary.
type cloudProfile struct {
	Headers map[string]string `json:"headers"`
	Sync    []byte            `json:"sync"`
	Request []byte            `json:"request"`
}

// ---------------------------------------------------------------------------
// Login

func obtainAccessToken(ctx context.Context, o options, creds yandex.AppCredentials) (string, error) {
	if o.tokenPath == "" {
		xToken, err := interactiveLogin(ctx, o.timeout, o.noQR)
		if err != nil {
			return "", err
		}
		token, err := yandex.ExchangeAppToken(ctx, xToken, creds)
		if err != nil {
			return "", fmt.Errorf("не удалось обменять x-token на access token: %w", err)
		}
		return token.AccessToken, nil
	}

	raw, err := readPrivate(o.tokenPath, 1<<20)
	if err != nil {
		return "", fmt.Errorf("токен: %w", err)
	}
	token, isAccess, err := parseTokenFile(raw, o.tokenKind)
	if err != nil {
		return "", err
	}
	if isAccess {
		fmt.Println("Использую готовый access token из файла.")
		return token, nil
	}
	fmt.Println("Использую x-token из файла, обмениваю на access token.")
	appToken, err := yandex.ExchangeAppToken(ctx, token, creds)
	if err != nil {
		return "", fmt.Errorf("не удалось обменять x-token на access token: %w", err)
	}
	return appToken.AccessToken, nil
}

func interactiveLogin(ctx context.Context, timeout time.Duration, noQR bool) (string, error) {
	jar, err := newRecordingJar()
	if err != nil {
		return "", err
	}
	api := &loginAPI{
		client: &http.Client{
			Jar:           jar,
			Timeout:       25 * time.Second,
			CheckRedirect: sameHostRedirect,
		},
	}

	page, err := api.do(ctx, http.MethodGet, passportHost+"/pwl-yandex", nil, "", nil)
	if err != nil {
		return "", fmt.Errorf("не удалось открыть страницу входа: %w", err)
	}
	match := csrfPattern.FindSubmatch(page)
	if len(match) != 2 {
		return "", errors.New("Яндекс изменил страницу входа: CSRF-токен не найден")
	}
	headers := map[string]string{
		"X-CSRF-Token": string(match[1]),
		"Referer":      passportHost + "/pwl-yandex",
	}

	submitBody := []byte(`{"retpath":"https://passport.yandex.ru/"}`)
	submitResponse, err := api.do(ctx, http.MethodPost, submitURL, submitBody, "application/json", headers)
	if err != nil {
		return "", fmt.Errorf("не удалось начать вход: %w", err)
	}
	trackID := jsonFieldString(submitResponse, "track_id")
	if trackID == "" {
		return "", errors.New("Яндекс не вернул track_id")
	}

	form := url.Values{
		"location_id":    {"0"},
		"magic_track_id": {trackID},
		"track_id":       {""},
	}
	magicResponse, err := api.do(ctx, http.MethodPost, magicURL, []byte(form.Encode()), formType, headers)
	if err != nil {
		return "", fmt.Errorf("не удалось получить ссылку входа: %w", err)
	}
	link := jsonFieldString(magicResponse, "link")
	if link == "" {
		return "", errors.New("Яндекс не вернул ссылку входа")
	}
	printLoginLink(link, noQR)

	deadline := time.Now().Add(timeout)
	lastState := ""
	sessionTrack := ""
	networkErrors := 0
	for {
		if time.Now().After(deadline) {
			return "", errors.New("истекло время ожидания входа; запустите помощник заново")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}

		// The status endpoint expects the body returned by password/submit,
		// which carries track_id. Sending the request body instead makes
		// Yandex answer without a state and the login never completes.
		statusResponse, err := api.do(ctx, http.MethodPost, statusURL, submitResponse, "application/json", headers)
		if err != nil {
			networkErrors++
			if networkErrors >= 5 {
				return "", fmt.Errorf("не удалось проверить состояние входа: %w", err)
			}
			continue
		}
		networkErrors = 0
		state := jsonFieldString(statusResponse, "state")
		if state != lastState {
			fmt.Println("Состояние входа:", state)
			lastState = state
		}
		if state == "otp_auth_finished" {
			sessionTrack = firstNonEmpty(
				jsonFieldString(statusResponse, "trackId"),
				jsonFieldString(statusResponse, "track_id"),
			)
			if sessionTrack == "" {
				return "", errors.New("Яндекс подтвердил вход, но не вернул trackId")
			}
			break
		}
		lower := strings.ToLower(state)
		if strings.Contains(lower, "error") || strings.Contains(lower, "fail") || strings.Contains(lower, "denied") {
			return "", fmt.Errorf("вход отклонён: %s", state)
		}
	}

	form = url.Values{"track_id": {sessionTrack}}
	if _, err := api.do(ctx, http.MethodPost, sessionURL, []byte(form.Encode()), formType, headers); err != nil {
		return "", fmt.Errorf("не удалось получить сессию: %w", err)
	}
	cookies := jar.Header()
	if cookies == "" {
		return "", errors.New("Яндекс не выдал cookies сессии")
	}

	proxyClient := &http.Client{Timeout: 25 * time.Second, CheckRedirect: noRedirect}
	form = url.Values{
		"client_id":     {builtinClientID},
		"client_secret": {builtinClientSecret},
	}
	proxyResponse, err := doRequest(ctx, proxyClient, http.MethodPost, tokenURL, []byte(form.Encode()), formType, map[string]string{
		"Ya-Client-Host":   "passport.yandex.ru",
		"Ya-Client-Cookie": cookies,
	})
	if err != nil {
		return "", fmt.Errorf("не удалось получить x-token: %w", err)
	}
	xToken := firstNonEmpty(
		jsonFieldString(proxyResponse, "access_token"),
		jsonFieldString(proxyResponse, "x_token"),
	)
	if xToken == "" {
		return "", errors.New("Яндекс не вернул x-token")
	}
	fmt.Println("Вход подтверждён.")
	return xToken, nil
}

type loginAPI struct {
	client *http.Client
}

func (l *loginAPI) do(ctx context.Context, method, endpoint string, body []byte, contentType string, headers map[string]string) ([]byte, error) {
	return doRequest(ctx, l.client, method, endpoint, body, contentType, headers)
}

func doRequest(ctx context.Context, client *http.Client, method, endpoint string, body []byte, contentType string, headers map[string]string) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, errors.New("не удалось подготовить запрос")
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept-Language", "ru,en;q=0.9")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("сетевая ошибка: %s", safeError(err))
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return nil, errors.New("не удалось прочитать ответ Яндекса")
	}
	if len(data) > maxResponse {
		return nil, errors.New("ответ Яндекса слишком большой")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := apiError(data)
		if message == "" {
			message = "HTTP " + strconv.Itoa(response.StatusCode)
		}
		return nil, fmt.Errorf("Яндекс ответил: %s", message)
	}
	return data, nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// sameHostRedirect mirrors the Android client: passport.yandex.ru may redirect
// within its own host, but never to another host.
func sameHostRedirect(request *http.Request, via []*http.Request) error {
	if len(via) >= 4 {
		return errors.New("слишком много перенаправлений")
	}
	if len(via) == 0 || request.URL.Host != via[0].URL.Host {
		return http.ErrUseLastResponse
	}
	return nil
}

func safeError(err error) string {
	line := strings.SplitN(err.Error(), "\n", 2)[0]
	if len(line) > 160 {
		line = line[:160]
	}
	return line
}

func apiError(data []byte) string {
	var object map[string]any
	if json.Unmarshal(data, &object) != nil {
		return ""
	}
	for _, key := range []string{"error_description", "error", "message", "description"} {
		if value, ok := object[key].(string); ok && value != "" {
			return truncate(value, 160)
		}
	}
	if list, ok := object["errors"].([]any); ok && len(list) > 0 {
		if value, ok := list[0].(string); ok {
			return truncate(value, 160)
		}
		if entry, ok := list[0].(map[string]any); ok {
			if value, ok := entry["message"].(string); ok {
				return truncate(value, 160)
			}
		}
	}
	return ""
}

func truncate(value string, limit int) string {
	if len(value) > limit {
		return value[:limit]
	}
	return value
}

func jsonFieldString(data []byte, key string) string {
	var object map[string]json.RawMessage
	if json.Unmarshal(data, &object) != nil {
		return ""
	}
	raw, ok := object[key]
	if !ok {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func validToken(token string) bool {
	return len(token) >= 20 && !strings.ContainsAny(token, " \r\n\t")
}

// ---------------------------------------------------------------------------
// Cookies

type recordingJar struct {
	jar    *cookiejar.Jar
	mu     sync.Mutex
	values map[string]string
}

func newRecordingJar() (*recordingJar, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &recordingJar{jar: jar, values: make(map[string]string)}, nil
}

func (r *recordingJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	r.jar.SetCookies(u, cookies)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cookie := range cookies {
		domain := cookie.Domain
		if domain == "" {
			domain = u.Hostname()
		}
		domain = strings.TrimPrefix(strings.ToLower(domain), ".")
		if domain != "yandex.ru" && !strings.HasSuffix(domain, ".yandex.ru") {
			continue
		}
		expired := cookie.MaxAge < 0 || (!cookie.Expires.IsZero() && cookie.Expires.Before(time.Now()))
		if expired {
			delete(r.values, cookie.Name)
			continue
		}
		r.values[cookie.Name] = cookie.Value
	}
}

func (r *recordingJar) Cookies(u *url.URL) []*http.Cookie { return r.jar.Cookies(u) }

func (r *recordingJar) Header() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.values))
	for name := range r.values {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+r.values[name])
	}
	return strings.Join(parts, "; ")
}

// ---------------------------------------------------------------------------
// QR output

func printLoginLink(link string, noQR bool) {
	fmt.Println()
	fmt.Println("Откройте ссылку на телефоне или отсканируйте QR-код камерой:")
	fmt.Println()
	fmt.Println(link)
	if !noQR && term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Println()
		qrterminal.GenerateWithConfig(link, qrterminal.Config{
			Level:      qrterminal.L,
			Writer:     os.Stdout,
			HalfBlocks: true,
			QuietZone:  2,
		})
	}
	fmt.Println()
	fmt.Println("После подтверждения вход продолжится автоматически.")
	fmt.Println()
}

// ---------------------------------------------------------------------------
// Input files

func loadOAuthClient(path string) (yandex.AppCredentials, error) {
	if path == "" {
		return yandex.AppCredentials{ClientID: builtinClientID, ClientSecret: builtinClientSecret}, nil
	}
	// quark.cfg is tens of kilobytes, so the limit is generous.
	raw, err := readPrivate(path, 1<<20)
	if err != nil {
		return yandex.AppCredentials{}, fmt.Errorf("oauth-client: %w", err)
	}
	// Accept, in order: a flat {client_id, client_secret}; a wrapper with an
	// "oauth_client" object (a station dashboard.json); and the Yandex quasar
	// config quark.cfg, whose authd.authToken* client is the one ATS/SIP needs.
	var flat yandex.AppCredentials
	if json.Unmarshal(raw, &flat) == nil && flat.ClientID != "" && flat.ClientSecret != "" {
		return validClient(flat)
	}
	var doc struct {
		OAuthClient *yandex.AppCredentials `json:"oauth_client"`
		Authd       *struct {
			ClientID     string `json:"authTokenClientId"`
			ClientSecret string `json:"authTokenClientSecret"`
		} `json:"authd"`
	}
	if json.Unmarshal(raw, &doc) == nil {
		if c := doc.OAuthClient; c != nil && c.ClientID != "" {
			return validClient(*c)
		}
		if a := doc.Authd; a != nil && a.ClientID != "" {
			return validClient(yandex.AppCredentials{ClientID: a.ClientID, ClientSecret: a.ClientSecret})
		}
	}
	return yandex.AppCredentials{}, errors.New("oauth-client: ожидается {\"client_id\":\"...\",\"client_secret\":\"...\"}, dashboard.json или quark.cfg")
}

// validClient rejects anything that is not a 32-character client id and secret.
func validClient(c yandex.AppCredentials) (yandex.AppCredentials, error) {
	if !tokenPattern.MatchString(c.ClientID) || !tokenPattern.MatchString(c.ClientSecret) {
		return yandex.AppCredentials{}, errors.New("oauth-client: client_id/client_secret должны быть по 32 буквы или цифры")
	}
	return c, nil
}

func parseTokenFile(raw []byte, kind string) (string, bool, error) {
	text := strings.TrimSpace(string(raw))
	var quoted string
	if json.Unmarshal(raw, &quoted) == nil && quoted != "" {
		text = strings.TrimSpace(quoted)
	}

	var file struct {
		XToken      string `json:"x_token"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(raw, &file) == nil {
		switch kind {
		case "access-token":
			if file.AccessToken != "" {
				return checkedToken(file.AccessToken, true)
			}
			if file.XToken != "" {
				return checkedToken(file.XToken, false)
			}
		case "x-token":
			if file.XToken != "" {
				return checkedToken(file.XToken, false)
			}
			if file.AccessToken != "" {
				return checkedToken(file.AccessToken, true)
			}
		default:
			if file.AccessToken != "" {
				return checkedToken(file.AccessToken, true)
			}
			if file.XToken != "" {
				return checkedToken(file.XToken, false)
			}
		}
	}

	if text == "" {
		return "", false, errors.New("токен: файл пуст")
	}
	if strings.ContainsAny(text, " \r\n\t") {
		return "", false, errors.New("токен: содержит пробелы или переводы строк")
	}
	switch kind {
	case "access-token":
		return text, true, nil
	case "x-token":
		return text, false, nil
	default:
		return text, strings.HasPrefix(text, "y0_"), nil
	}
}

func checkedToken(token string, access bool) (string, bool, error) {
	if !validToken(token) {
		return "", false, errors.New("токен: некорректный формат")
	}
	return token, access, nil
}

func extractCloud(raw []byte) (json.RawMessage, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return nil, errors.New("cloud: ожидается JSON-объект")
	}
	if _, ok := top["sync"]; ok {
		return validateCloud(raw)
	}
	if cloud, ok := top["cloud"]; ok {
		return validateCloud(cloud)
	}
	if profile, ok := top["phone_profile"]; ok {
		var nested map[string]json.RawMessage
		if json.Unmarshal(profile, &nested) == nil {
			if cloud, ok := nested["cloud"]; ok {
				return validateCloud(cloud)
			}
		}
	}
	return nil, errors.New("cloud: в файле нет поля cloud, sync или phone_profile.cloud")
}

func validateCloud(raw []byte) (json.RawMessage, error) {
	var profile cloudProfile
	if json.Unmarshal(raw, &profile) != nil {
		return nil, errors.New("cloud: не удалось разобрать профиль")
	}
	if len(profile.Headers) == 0 {
		return nil, errors.New("cloud: отсутствует headers")
	}
	hasUPRX := false
	for name, value := range profile.Headers {
		if strings.ContainsAny(name, "\r\n") || strings.ContainsAny(value, "\r\n") {
			return nil, errors.New("cloud: перевод строки в headers")
		}
		if strings.HasPrefix(strings.ToUpper(name), "X-UPRX-") && value != "" {
			hasUPRX = true
		}
	}
	if !hasUPRX {
		return nil, errors.New("cloud: нет ни одного заголовка X-UPRX-*")
	}
	sync := bytes.TrimPrefix(profile.Sync, []byte("AAPI"))
	request := bytes.TrimPrefix(profile.Request, []byte("AAPI"))
	if len(sync) == 0 || len(sync) > 131072 {
		return nil, errors.New("cloud: неверный размер sync")
	}
	if len(request) == 0 || len(request) > 131072 {
		return nil, errors.New("cloud: неверный размер request")
	}
	if err := checkProfile(sync); err != nil {
		return nil, fmt.Errorf("cloud sync: %w", err)
	}
	if err := checkProfile(request); err != nil {
		return nil, fmt.Errorf("cloud request: %w", err)
	}
	return json.RawMessage(raw), nil
}

func checkProfile(data []byte) error {
	event, err := bytesField(data, 1)
	if err != nil {
		return err
	}
	header, err := bytesField(event, 1)
	if err != nil {
		return err
	}
	if len(header) == 0 {
		return errors.New("пустой заголовок события")
	}
	return nil
}

// bytesField returns the value of the first bytes field with the given number.
// Other fields are skipped, so the check does not depend on serialization order.
func bytesField(data []byte, number protowire.Number) ([]byte, error) {
	for len(data) > 0 {
		field, wire, consumed := protowire.ConsumeTag(data)
		if consumed < 0 {
			return nil, errors.New("неверный protobuf")
		}
		size := protowire.ConsumeFieldValue(field, wire, data[consumed:])
		if size < 0 {
			return nil, errors.New("неверное поле protobuf")
		}
		if field == number {
			if wire != protowire.BytesType {
				return nil, fmt.Errorf("поле %d имеет неверный тип", number)
			}
			value, valueSize := protowire.ConsumeBytes(data[consumed:])
			if valueSize < 0 {
				return nil, fmt.Errorf("неверное поле %d", number)
			}
			return value, nil
		}
		data = data[consumed+size:]
	}
	return nil, fmt.Errorf("в профиле нет поля %d", number)
}

func printCloudSummary(cloud json.RawMessage) {
	var profile cloudProfile
	if json.Unmarshal(cloud, &profile) != nil {
		return
	}
	fmt.Printf("Cloud-профиль: %d заголовков, sync %d Б, request %d Б\n",
		len(profile.Headers),
		len(bytes.TrimPrefix(profile.Sync, []byte("AAPI"))),
		len(bytes.TrimPrefix(profile.Request, []byte("AAPI"))),
	)
}

func printMissingCloudWarning() {
	fmt.Println()
	fmt.Println("ВНИМАНИЕ: cloud-профиль не указан (-cloud).")
	fmt.Println("Станция зарегистрируется и сможет принимать SIP-звонки,")
	fmt.Println("но сопряжение телефона и исходящие звонки работать не будут.")
	fmt.Println()
	fmt.Println("Cloud-профиль можно взять из ранее сохранённого exit.json,")
	fmt.Println("из dashboard-setup.json (phone_profile.cloud) или у автора проекта.")
	fmt.Println()
}

func loadPairingKey(path string) ([]byte, error) {
	if path == "" {
		key := make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, key); err != nil {
			return nil, fmt.Errorf("не удалось создать pairing_key: %w", err)
		}
		return key, nil
	}
	raw, err := readPrivate(path, 16384)
	if err != nil {
		return nil, fmt.Errorf("pairing-key: %w", err)
	}
	text := strings.TrimSpace(string(raw))
	var object struct {
		PairingKey string `json:"pairing_key"`
	}
	if json.Unmarshal(raw, &object) == nil && object.PairingKey != "" {
		text = strings.TrimSpace(object.PairingKey)
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(text)
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("pairing-key: ожидается base64 ровно от 32 байт")
	}
	return key, nil
}

func readPrivate(path string, limit int64) ([]byte, error) {
	var reader io.Reader
	if path == "-" {
		reader = os.Stdin
	} else {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		reader = file
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("файл слишком большой")
	}
	return data, nil
}

func writePrivate(path string, data []byte) error {
	tmp := path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err = file.Write(data); err != nil {
		file.Close()
		os.Remove(tmp)
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		os.Remove(tmp)
		return err
	}
	if err = file.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		// Windows cannot always replace an existing file atomically.
		_ = os.Remove(path)
		if err = os.Rename(tmp, path); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	_ = os.Chmod(path, 0600)
	return nil
}

// ---------------------------------------------------------------------------
// Validation helpers

func checkDevices(ctx context.Context, token string) {
	available, err := yandex.GetAvailable(ctx, token)
	if err != nil {
		fmt.Println("ПРЕДУПРЕЖДЕНИЕ: список колонок недоступен:", err)
		return
	}
	fmt.Printf("Доступно колонок: %d\n", len(available.Items))
	for _, device := range available.Items {
		name := strings.TrimSpace(device.Name)
		if name == "" {
			name = device.ID
		}
		fmt.Println("  -", truncate(name, 80))
	}
}

// checkSIP reports the registration code, or 0 if the server was not reached.
func checkSIP(ctx context.Context, token, login string) int {
	probe, err := yandex.ProbeSIP(ctx, token, login)
	if err != nil {
		if probe.Registration == 401 || probe.Registration == 403 {
			fmt.Printf("ПРЕДУПРЕЖДЕНИЕ: SIP отклонил токен (код %d).\n", probe.Registration)
			return probe.Registration
		}
		fmt.Println("ПРЕДУПРЕЖДЕНИЕ: SIP-проверка не удалась:", err)
		fmt.Println("Это может быть ограничение сети на этом компьютере; станция проверит соединение сама.")
		return probe.Registration
	}
	if probe.Registration == 200 {
		fmt.Println("SIP-регистрация: OK (TLS проверен).")
		return probe.Registration
	}
	if probe.Registration == 403 {
		// The server sends 403 to a refused address before it looks at the token.
		fmt.Println("ПРЕДУПРЕЖДЕНИЕ: сервер звонков отклоняет внешний IP этой сети (403), токен он не проверял.")
		return probe.Registration
	}
	fmt.Printf("ПРЕДУПРЕЖДЕНИЕ: SIP вернул код %d.\n", probe.Registration)
	return probe.Registration
}

func randomHex(bytesCount int) string {
	raw := make([]byte, bytesCount)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		panic(err)
	}
	const digits = "0123456789abcdef"
	out := make([]byte, len(raw)*2)
	for index, value := range raw {
		out[index*2] = digits[value>>4]
		out[index*2+1] = digits[value&15]
	}
	return string(out)
}

func printDone(dashboardPath, exitPath string, hasCloud, quiet bool) {
	fmt.Println()
	fmt.Println("Готово. Записаны файлы:")
	fmt.Println("  ", dashboardPath)
	fmt.Println("  ", exitPath)
	// The installer does the copy, setup and enable itself, so under -quiet the
	// manual instructions and panel details would only confuse.
	if !quiet {
		fmt.Println()
		fmt.Println("Установка на колонку (как root):")
		fmt.Printf("  scp %q %q root@<адрес-колонки>:/private/\n", dashboardPath, exitPath)
		fmt.Println("  /data/yam/bin/yartc-station setup /private/dashboard-setup.json /private/exit.json")
		fmt.Println("  /data/yam/bin/yartc-station enable")
		fmt.Println()
		fmt.Println("Пароль панели: /data/yam/var/local.yartc-station/admin-password.txt")
		fmt.Println("Панель: https://<адрес-колонки>:8789/")
	}
	if !hasCloud {
		fmt.Println()
		fmt.Println("ВНИМАНИЕ: без cloud-профиля сопряжение телефона и звонки не заработают.")
	}
}

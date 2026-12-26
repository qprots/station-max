//go:build !station_only

package yandex

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protowire"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"yartc/internal/callsip"
	"yartc/internal/netprofile"
)

type CloudConfig struct {
	Headers map[string]string `json:"headers"`
	Sync    []byte            `json:"sync"`
	Request []byte            `json:"request"`
	Speaker string            `json:"speaker,omitempty"`
	UID     string            `json:"uid,omitempty"`
}

var (
	puidMu    sync.Mutex
	puidCache = map[[32]byte]string{}
)

func isDigits(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func resolvePUID(ctx context.Context, token, configured string) string {
	if configured = strings.TrimSpace(configured); isDigits(configured) {
		return configured
	}
	sum := sha256.Sum256([]byte(token))
	puidMu.Lock()
	if cached, ok := puidCache[sum]; ok {
		puidMu.Unlock()
		return cached
	}
	puidMu.Unlock()
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://login.yandex.ru/info?format=json", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "OAuth "+token)
	transport := &http.Transport{Proxy: nil, DialContext: netprofile.DialContext, TLSHandshakeTimeout: 4 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32768))
	if err != nil {
		return ""
	}
	var info struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(body, &info) != nil || !isDigits(info.ID) {
		return ""
	}
	puidMu.Lock()
	puidCache[sum] = info.ID
	puidMu.Unlock()
	return info.ID
}

func callPhrase(speaker string) string {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, speaker))
	if r := []rune(s); len(r) > 128 {
		s = string(r[:128])
	}
	if s == "" {
		return "Позвони на мою колонку"
	}
	return "Позвони на колонку " + s
}

func uuid() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func wireValues(b []byte, field protowire.Number) ([][]byte, error) {
	var values [][]byte
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, errors.New("invalid protocol tag")
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			return nil, errors.New("invalid protocol field")
		}
		if n == field {
			if t != protowire.BytesType {
				return nil, errors.New("unexpected protocol type")
			}
			v, size := protowire.ConsumeBytes(b)
			if size < 0 {
				return nil, errors.New("invalid protocol length")
			}
			values = append(values, v)
		}
		b = b[k:]
	}
	return values, nil
}
func wireBytes(b []byte, field protowire.Number) ([]byte, error) {
	v, e := wireValues(b, field)
	if e != nil || len(v) != 1 {
		return nil, errors.New("required protocol field missing or repeated")
	}
	return v[0], nil
}
func fieldBytes(n protowire.Number, b []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
}

// preserve unknown wire fields when replacing a field
func rewrite(b []byte, field protowire.Number, value []byte) ([]byte, error) {
	out := make([]byte, 0, len(b)+len(value)+8)
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, errors.New("invalid profile tag")
		}
		k := protowire.ConsumeFieldValue(n, t, b[z:])
		if k < 0 || z+k > len(b) {
			return nil, errors.New("invalid profile length")
		}
		if n != field {
			out = append(out, b[:z+k]...)
		}
		b = b[z+k:]
	}
	if value != nil {
		out = append(out, fieldBytes(field, value)...)
	}
	return out, nil
}
func patch(b []byte, path []protowire.Number, fn func([]byte) ([]byte, error)) ([]byte, error) {
	if len(path) == 0 {
		return fn(b)
	}
	child, e := wireBytes(b, path[0])
	if e != nil {
		return nil, e
	}
	child, e = patch(child, path[1:], fn)
	if e != nil {
		return nil, e
	}
	return rewrite(b, path[0], child)
}
func patchOptional(b []byte, path []protowire.Number, fn func([]byte) ([]byte, error)) ([]byte, error) {
	if len(path) == 0 {
		return fn(b)
	}
	v, e := wireValues(b, path[0])
	if e != nil || len(v) != 1 {
		return b, nil
	}
	child, e := patchOptional(v[0], path[1:], fn)
	if e != nil {
		return nil, e
	}
	return rewrite(b, path[0], child)
}
func rewriteAuthBlock(token, puid string) func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(token))
		if e != nil {
			return nil, e
		}
		if puid != "" {
			return rewrite(b, 2, []byte(puid))
		}
		return rewrite(b, 2, nil)
	}
}
func wireVarint(b []byte, field protowire.Number) (uint64, bool) {
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return 0, false
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			return 0, false
		}
		if n == field && t == protowire.VarintType {
			v, sz := protowire.ConsumeVarint(b)
			return v, sz > 0
		}
		b = b[k:]
	}
	return 0, false
}
func rewriteRepeatedField(b []byte, field protowire.Number, fn func([]byte) ([]byte, error)) ([]byte, error) {
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, errors.New("invalid profile tag")
		}
		k := protowire.ConsumeFieldValue(n, t, b[z:])
		if k < 0 || z+k > len(b) {
			return nil, errors.New("invalid profile length")
		}
		if n == field && t == protowire.BytesType {
			v, sz := protowire.ConsumeBytes(b[z:])
			if sz < 0 {
				return nil, errors.New("invalid profile bytes")
			}
			nv, err := fn(v)
			if err != nil {
				return nil, err
			}
			if nv != nil {
				out = append(out, fieldBytes(field, nv)...)
			}
		} else {
			out = append(out, b[:z+k]...)
		}
		b = b[z+k:]
	}
	return out, nil
}
func patchPhoneCallsCapability(env []byte, accountID string) ([]byte, error) {
	if accountID == "" {
		return env, nil
	}
	return rewriteRepeatedField(env, 3, func(ep []byte) ([]byte, error) {
		return rewriteRepeatedField(ep, 5, func(capMsg []byte) ([]byte, error) {
			capType, ok := wireVarint(capMsg, 2)
			if !ok || capType != 33 {
				return capMsg, nil
			}
			return patchOptional(capMsg, []protowire.Number{1, 3, 5}, func(acc []byte) ([]byte, error) {
				if v, err := wireValues(acc, 5); err == nil && len(v) == 1 {
					return rewrite(acc, 5, []byte(accountID))
				}
				return acc, nil
			})
		})
	})
}
func prepareProfiles(cfg CloudConfig, token, puid, login, requestID, syncID, textID string) ([]byte, []byte, error) {
	sync := bytes.TrimPrefix(cfg.Sync, []byte("AAPI"))
	request := bytes.TrimPrefix(cfg.Request, []byte("AAPI"))
	if len(sync) == 0 || len(request) == 0 || len(sync) > 131072 || len(request) > 131072 {
		return nil, nil, errors.New("invalid cloud profile size")
	}
	header := func(id string) func([]byte) ([]byte, error) {
		return func(b []byte) ([]byte, error) {
			b, e := rewrite(b, 1, []byte(id))
			if e != nil {
				return nil, e
			}
			return rewrite(b, 8, []byte(uuid()))
		}
	}
	var e error
	sync, e = patch(sync, []protowire.Number{1, 1}, header(syncID))
	if e != nil {
		return nil, nil, e
	}
	sync, e = patch(sync, []protowire.Number{1, 5}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(token))
		if e != nil {
			return nil, e
		}
		return patchOptional(b, []protowire.Number{8}, rewriteAuthBlock(token, puid))
	})
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 1}, header(textID))
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 2, 1}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(requestID))
		if e != nil {
			return nil, e
		}
		return rewrite(b, 2, nil)
	})
	if e != nil {
		return nil, nil, e
	}
	event := append(protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 2), fieldBytes(5, []byte(callPhrase(cfg.Speaker)))...)
	request, e = patch(request, []protowire.Number{1, 2, 3}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, event)
		if e != nil {
			return nil, e
		}
		b, e = patchOptional(b, []protowire.Number{5}, func(opts []byte) ([]byte, error) {
			if v, err := wireValues(opts, 1); err == nil && len(v) == 1 {
				opts, err = rewrite(opts, 1, []byte(token))
				if err != nil {
					return nil, err
				}
			}
			return patchOptional(opts, []protowire.Number{28}, rewriteAuthBlock(token, puid))
		})
		if e != nil {
			return nil, e
		}
		capID := puid
		if capID == "" {
			capID = login
		}
		return patchOptional(b, []protowire.Number{19}, func(env []byte) ([]byte, error) {
			return patchPhoneCallsCapability(env, capID)
		})
	})
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 2, 2}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 8, []byte(time.Now().UTC().Format(time.RFC3339)))
		if e != nil {
			return nil, e
		}
		return rewrite(b, 9, []byte("UTC"))
	})
	return sync, request, e
}
func CreateOwnCall(ctx context.Context, cfg CloudConfig, token, login, requestID string) (callsip.Route, error) {
	var zero callsip.Route
	if token == "" || strings.ContainsAny(token, " \r\n\t") || !sipLogin.MatchString(login) || len(requestID) != 36 {
		return zero, errors.New("invalid cloud session")
	}
	debugCloud := strings.EqualFold(os.Getenv("YARTC_DEBUG_SDP"), "1") || strings.EqualFold(os.Getenv("YARTC_DEBUG_SDP"), "true")
	puid := resolvePUID(ctx, token, cfg.UID)
	if debugCloud {
		fmt.Printf("CLOUD_DEBUG puid_present=%v speaker=%q\n", puid != "", cfg.Speaker)
	}
	syncID, textID := uuid(), uuid()
	sync, request, e := prepareProfiles(cfg, token, puid, login, requestID, syncID, textID)
	if e != nil {
		return zero, e
	}
	headers := http.Header{}
	for k, v := range cfg.Headers {
		if (strings.HasPrefix(strings.ToUpper(k), "X-UPRX-") || k == "Accept") && !strings.ContainsAny(v, "\r\n") && len(v) < 16384 {
			headers.Set(k, v)
		}
	}
	headers.Del("X-UPRX-AUTH-TOKEN")
	headers.Set("X-UPRX-OAUTH-TOKEN", token)
	if puid != "" {
		headers.Set("X-UPRX-UID", puid)
	} else {
		headers.Set("X-UPRX-UID", login)
	}
	headers.Set("X-UPRX-SSID", uuid())
	headers.Set("X-UPRX-RETRY-COUNT", "0")
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	transport := &http.Transport{Proxy: nil, DialContext: netprofile.DialContext, TLSHandshakeTimeout: 10 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	conn, _, e := websocket.Dial(ctx, "wss://uniproxy.alice.yandex.net/uni.ws", &websocket.DialOptions{HTTPClient: client, HTTPHeader: headers})
	if e != nil {
		return zero, fmt.Errorf("Yandex cloud TLS/WebSocket failed: %w", e)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(512 * 1024)
	write := func(b []byte) error { return conn.Write(ctx, websocket.MessageBinary, append([]byte("AAPI"), b...)) }
	if e := write(sync); e != nil {
		return zero, fmt.Errorf("cloud sync send failed: %w", e)
	}
	sent := false
	lastText := ""
	readCtx := ctx
	var cancelGrace context.CancelFunc
	defer func() {
		if cancelGrace != nil {
			cancelGrace()
		}
	}()
	for i := 0; i < 32; i++ {
		_, b, e := conn.Read(readCtx)
		if e != nil {
			if lastText != "" {
				if strings.TrimSpace(cfg.Speaker) == "" {
					return zero, fmt.Errorf("cloud call requires speaker (%s): specify speaker name if account has multiple speakers", lastText)
				}
				return zero, fmt.Errorf("cloud call rejected: %s", lastText)
			}
			return zero, fmt.Errorf("cloud response unavailable (sent=%v frames=%d): %w", sent, i, e)
		}
		event, e := wireBytes(bytes.TrimPrefix(b, []byte("AAPI")), 1)
		if e != nil {
			if debugCloud {
				fmt.Printf("CLOUD_DEBUG frame=%d non_event bytes=%d\n", i, len(b))
			}
			continue
		}
		if debugCloud {
			fmt.Printf("CLOUD_DEBUG frame=%d fields=%s\n", i, describeFields(event))
		}
		if v, _ := wireValues(event, 17); len(v) > 0 {
			return zero, errors.New("cloud session expired")
		}
		if v, _ := wireValues(event, 9); len(v) > 0 {
			return zero, errors.New("cloud request rejected")
		}
		header, _ := wireBytes(event, 1)
		ref, _ := wireBytes(header, 2)
		if v, _ := wireValues(event, 24); !sent && len(v) > 0 && string(ref) == syncID {
			if e := write(request); e != nil {
				return zero, fmt.Errorf("call send failed: %w", e)
			}
			sent = true
			continue
		}
		if !sent || string(ref) != textID {
			continue
		}
		answer, e := wireBytes(event, 2)
		if e != nil {
			continue
		}
		if debugCloud {
			fmt.Printf("CLOUD_DEBUG answer=%s\n", describeProto(answer, 0, 512))
		}
		response, e := wireBytes(answer, 3)
		if e != nil {
			continue
		}
		if text := extractResponseText(response); text != "" {
			lastText = text
		}
		directives, e := wireValues(response, 2)
		if e != nil {
			return zero, e
		}
		foundCall := false
		for _, directive := range directives {
			name, _ := wireBytes(directive, 2)
			if debugCloud {
				fmt.Printf("CLOUD_DEBUG directive=%q fields=%s detail=%s\n", string(name), describeFields(directive), describeProto(directive, 0, 256))
			}
			if string(name) != "phone_calls_make_call" {
				continue
			}
			foundCall = true
			payload, e := wireBytes(directive, 15)
			if e != nil {
				return zero, e
			}
			route, e := decodeRoute(payload)
			if e != nil {
				return zero, e
			}
			if route.CallID != requestID {
				return zero, errors.New("cloud changed paired call ID")
			}
			return route, nil
		}
		if !foundCall && lastText != "" && cancelGrace == nil {
			// Alice replied with a text prompt instead of a call directive; wait briefly for any follow-up frame, then report it.
			readCtx, cancelGrace = context.WithTimeout(ctx, 2500*time.Millisecond)
		}
	}
	if lastText != "" {
		if strings.TrimSpace(cfg.Speaker) == "" {
			return zero, fmt.Errorf("cloud call requires speaker (%s): specify speaker name if account has multiple speakers", lastText)
		}
		return zero, fmt.Errorf("cloud call rejected: %s", lastText)
	}
	if strings.TrimSpace(cfg.Speaker) == "" {
		return zero, errors.New("cloud response limit exceeded (specify speaker name if account has multiple speakers)")
	}
	return zero, errors.New("cloud response limit exceeded")
}
func decodeRoute(b []byte) (callsip.Route, error) {
	var r callsip.Route
	provider, e := wireBytes(b, 3)
	if e != nil {
		return r, e
	}
	ats, e := wireBytes(provider, 4)
	if e != nil {
		return r, e
	}
	login, e := wireBytes(ats, 1)
	if e != nil {
		return r, e
	}
	id, e := wireBytes(ats, 2)
	if e != nil {
		return r, e
	}
	domain, e := wireBytes(ats, 3)
	if e != nil {
		return r, e
	}
	r = callsip.Route{Login: string(login), CallID: string(id), Domain: string(domain)}
	if !sipLogin.MatchString(r.Login) || r.Domain != callsip.Realm || len(r.CallID) > 128 || strings.ContainsAny(r.CallID, "\r\n") {
		return callsip.Route{}, errors.New("unexpected own call route")
	}
	return r, nil
}

func extractResponseText(response []byte) string {
	cards, err := wireValues(response, 1)
	if err != nil {
		return ""
	}
	var out []string
	for _, card := range cards {
		text, err := wireBytes(card, 2)
		if err != nil || len(text) == 0 || !isPrintableUTF8(text) {
			continue
		}
		s := strings.TrimSpace(string(text))
		if len([]rune(s)) > 200 {
			s = string([]rune(s)[:200]) + "..."
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}

func describeFields(b []byte) string {
	var parts []string
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			break
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			break
		}
		parts = append(parts, fmt.Sprintf("%d(%d)", n, t))
		b = b[k:]
	}
	return strings.Join(parts, ",")
}

func describeProto(b []byte, depth, maxBytes int) string {
	if depth > 4 || len(b) == 0 {
		return ""
	}
	var parts []string
	total := 0
	for len(b) > 0 && len(parts) < 16 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return ""
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			return ""
		}
		switch t {
		case protowire.VarintType:
			v, _ := protowire.ConsumeVarint(b)
			parts = append(parts, fmt.Sprintf("%d=%d", n, v))
		case protowire.BytesType:
			v, _ := protowire.ConsumeBytes(b)
			if sub := describeProto(v, depth+1, maxBytes/2); sub != "" && looksLikeMessage(v) {
				parts = append(parts, fmt.Sprintf("%d:{%s}", n, sub))
			} else if isPrintableUTF8(v) {
				s := string(v)
				if len(s) > 160 {
					s = s[:160] + "..."
				}
				parts = append(parts, fmt.Sprintf("%d=%q", n, s))
			} else {
				parts = append(parts, fmt.Sprintf("%d=<%dB>", n, len(v)))
			}
		default:
			parts = append(parts, fmt.Sprintf("%d(t%d)", n, t))
		}
		total += len(parts[len(parts)-1])
		if total > maxBytes {
			break
		}
		b = b[k:]
	}
	if len(b) > 0 && len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ")
}

func looksLikeMessage(b []byte) bool {
	if len(b) < 2 || isPrintableUTF8(b) {
		return false
	}
	fields := 0
	cur := b
	for len(cur) > 0 {
		n, t, z := protowire.ConsumeTag(cur)
		if z < 0 || n <= 0 || n > 5000 {
			return false
		}
		cur = cur[z:]
		k := protowire.ConsumeFieldValue(n, t, cur)
		if k < 0 || k > len(cur) {
			return false
		}
		cur = cur[k:]
		fields++
	}
	return fields > 0
}

func isPrintableUTF8(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, r := range string(b) {
		if r == '\uFFFD' || (r < 32 && r != '\n' && r != '\t') || r == 127 {
			return false
		}
	}
	return true
}

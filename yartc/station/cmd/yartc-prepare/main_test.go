package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"yartc/internal/callsip"
	"yartc/internal/proxy"
)

func sampleProfile() []byte {
	header := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte("header"))
	event := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), header)
	return protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), event)
}

func sampleCloudJSON(t *testing.T) []byte {
	t.Helper()
	cloud := map[string]any{
		"headers": map[string]string{"X-UPRX-Test": "1"},
		"sync":    base64.StdEncoding.EncodeToString(sampleProfile()),
		"request": base64.StdEncoding.EncodeToString(sampleProfile()),
	}
	raw, err := json.Marshal(cloud)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestExtractCloudSources(t *testing.T) {
	cloud := sampleCloudJSON(t)
	cases := map[string][]byte{
		"direct":          cloud,
		"exit":            mustJSON(t, map[string]any{"sip": map[string]string{"login": "x"}, "cloud": json.RawMessage(cloud)}),
		"dashboard-setup": mustJSON(t, map[string]any{"phone_profile": map[string]any{"pairing_key": "x", "cloud": json.RawMessage(cloud)}}),
		"phone-profile":   mustJSON(t, map[string]any{"pairing_key": "x", "cloud": json.RawMessage(cloud)}),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := extractCloud(raw)
			if err != nil {
				t.Fatalf("extractCloud: %v", err)
			}
			var profile map[string]any
			if err := json.Unmarshal(got, &profile); err != nil {
				t.Fatalf("result is not JSON: %v", err)
			}
			if _, ok := profile["sync"]; !ok {
				t.Fatal("result lacks sync")
			}
		})
	}
}

func TestExtractCloudRejects(t *testing.T) {
	cases := map[string][]byte{
		"empty":         []byte(`{}`),
		"no headers":    mustJSON(t, map[string]any{"sync": base64.StdEncoding.EncodeToString(sampleProfile()), "request": base64.StdEncoding.EncodeToString(sampleProfile())}),
		"no uprx":       mustJSON(t, map[string]any{"headers": map[string]string{"Accept": "*/*"}, "sync": base64.StdEncoding.EncodeToString(sampleProfile()), "request": base64.StdEncoding.EncodeToString(sampleProfile())}),
		"empty sync":    mustJSON(t, map[string]any{"headers": map[string]string{"X-UPRX-Test": "1"}, "sync": "", "request": base64.StdEncoding.EncodeToString(sampleProfile())}),
		"garbage sync":  mustJSON(t, map[string]any{"headers": map[string]string{"X-UPRX-Test": "1"}, "sync": base64.StdEncoding.EncodeToString([]byte("garbage")), "request": base64.StdEncoding.EncodeToString(sampleProfile())}),
		"not an object": []byte(`[]`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := extractCloud(raw); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestParseTokenFile(t *testing.T) {
	access := "y0_" + strings.Repeat("a", 40)
	xToken := strings.Repeat("b", 60)

	t.Run("json access", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(`{"access_token":"`+access+`"}`), "auto")
		if err != nil || token != access || !isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("json x-token", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(`{"x_token":"`+xToken+`"}`), "auto")
		if err != nil || token != xToken || isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("raw access", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(access+"\n"), "auto")
		if err != nil || token != access || !isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("raw x-token", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(xToken), "auto")
		if err != nil || token != xToken || isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("quoted", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(`"`+xToken+`"`), "auto")
		if err != nil || token != xToken || isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("forced kind", func(t *testing.T) {
		token, isAccess, err := parseTokenFile([]byte(xToken), "access-token")
		if err != nil || token != xToken || !isAccess {
			t.Fatalf("got %q %v %v", token, isAccess, err)
		}
	})
	t.Run("empty", func(t *testing.T) {
		if _, _, err := parseTokenFile(nil, "auto"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestLoadPairingKey(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	encoded := base64.StdEncoding.EncodeToString(key)
	dir := t.TempDir()

	rawPath := filepath.Join(dir, "raw.txt")
	if err := os.WriteFile(rawPath, []byte(encoded+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := loadPairingKey(rawPath)
	if err != nil || string(got) != string(key) {
		t.Fatalf("raw: %v %v", got, err)
	}

	jsonPath := filepath.Join(dir, "key.json")
	if err := os.WriteFile(jsonPath, []byte(`{"pairing_key":"`+encoded+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = loadPairingKey(jsonPath)
	if err != nil || string(got) != string(key) {
		t.Fatalf("json: %v %v", got, err)
	}

	badPath := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(badPath, []byte(base64.StdEncoding.EncodeToString(key[:16])), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPairingKey(badPath); err == nil {
		t.Fatal("expected short key error")
	}
}

func TestLoadOAuthClient(t *testing.T) {
	creds := "0123456789abcdef0123456789abcdef"
	dir := t.TempDir()

	direct := filepath.Join(dir, "direct.json")
	if err := os.WriteFile(direct, []byte(`{"client_id":"`+creds+`","client_secret":"`+creds+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := loadOAuthClient(direct)
	if err != nil || got.ClientID != creds || got.ClientSecret != creds {
		t.Fatalf("direct: %v %v", got, err)
	}

	nested := filepath.Join(dir, "nested.json")
	if err := os.WriteFile(nested, []byte(`{"oauth_client":{"client_id":"`+creds+`","client_secret":"`+creds+`"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = loadOAuthClient(nested)
	if err != nil || got.ClientID != creds || got.ClientSecret != creds {
		t.Fatalf("nested: %v %v", got, err)
	}

	// A Yandex quasar quark.cfg: the client lives under authd.authToken*.
	other := "fedcba9876543210fedcba9876543210"
	quark := filepath.Join(dir, "quark.cfg")
	body := `{"aliced":{"port":9875},"authd":{"xTokenClientId":"` + other +
		`","xTokenClientSecret":"` + other +
		`","authTokenClientId":"` + creds +
		`","authTokenClientSecret":"` + creds + `","port":9878},"wifid":{"port":9877}}`
	if err := os.WriteFile(quark, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = loadOAuthClient(quark)
	if err != nil || got.ClientID != creds || got.ClientSecret != creds {
		t.Fatalf("quark: %v %v", got, err)
	}

	if _, err := loadOAuthClient(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected missing file error")
	}
}

// TestLoadOAuthClientFromRealQuark checks a real quark.cfg, when one is given
// in YARTC_QUARK. It never prints the credential.
func TestLoadOAuthClientFromRealQuark(t *testing.T) {
	path := os.Getenv("YARTC_QUARK")
	if path == "" {
		t.Skip("no quark.cfg provided")
	}
	got, err := loadOAuthClient(path)
	if err != nil {
		t.Fatal(err)
	}
	if !tokenPattern.MatchString(got.ClientID) || !tokenPattern.MatchString(got.ClientSecret) {
		t.Fatal("quark.cfg did not yield a 32-character client")
	}
	if got.ClientID == builtinClientID {
		t.Fatal("quark.cfg returned the passport client; the ATS client was expected")
	}
}

func TestCheckProfileFieldOrder(t *testing.T) {
	header := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte("header"))
	event := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), header)
	message := protowire.AppendBytes(protowire.AppendTag(nil, 9, protowire.BytesType), []byte("extra"))
	message = append(message, protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), event)...)
	if err := checkProfile(message); err != nil {
		t.Fatalf("checkProfile: %v", err)
	}
	if err := checkProfile(protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte("not-an-event"))); err == nil {
		t.Fatal("expected missing header error")
	}
}

func TestOutputSchema(t *testing.T) {
	cloud := sampleCloudJSON(t)
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))

	dashboard := dashboardSetup{
		Listen:      "0.0.0.0:8789",
		Label:       "Мини 3",
		Enabled:     true,
		Outbound:    proxy.ExitConfig{Mode: "direct"},
		OwnerLogin:  "owner",
		OAuthClient: json.RawMessage(`{"client_id":"0123456789abcdef0123456789abcdef","client_secret":"0123456789abcdef0123456789abcdef"}`),
		PhoneProfile: phoneProfile{
			PairingKey: key,
			Cloud:      cloud,
		},
	}
	raw, err := json.Marshal(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"listen", "label", "enabled", "outbound", "owner_login", "oauth_client", "phone_profile"} {
		if _, ok := top[field]; !ok {
			t.Errorf("dashboard-setup lacks %q", field)
		}
	}
	for _, forbidden := range []string{"salt", "password_hash"} {
		if _, ok := top[forbidden]; ok {
			t.Errorf("dashboard-setup must not contain %q", forbidden)
		}
	}
	var profile map[string]json.RawMessage
	if err := json.Unmarshal(top["phone_profile"], &profile); err != nil {
		t.Fatal(err)
	}
	if _, ok := profile["pairing_key"]; !ok {
		t.Error("phone_profile lacks pairing_key")
	}
	if _, ok := profile["cloud"]; !ok {
		t.Error("phone_profile lacks cloud")
	}

	exit := exitConfig{
		SIP:        callsip.Credentials{Login: "owner", Token: "token", TerminalID: "terminal"},
		PairingKey: key,
		Cloud:      cloud,
	}
	raw, err = json.Marshal(exit)
	if err != nil {
		t.Fatal(err)
	}
	top = nil
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"sip", "pairing_key", "cloud"} {
		if _, ok := top[field]; !ok {
			t.Errorf("exit lacks %q", field)
		}
	}
	var sip map[string]json.RawMessage
	if err := json.Unmarshal(top["sip"], &sip); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"login", "token", "terminal_id"} {
		if _, ok := sip[field]; !ok {
			t.Errorf("sip lacks %q", field)
		}
	}
}

func TestWritePrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.json")
	if err := writePrivate(path, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "hello" {
		t.Fatalf("read: %q %v", got, err)
	}
	if err := writePrivate(path, []byte("world")); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	got, _ = os.ReadFile(path)
	if string(got) != "world" {
		t.Fatalf("got %q", got)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

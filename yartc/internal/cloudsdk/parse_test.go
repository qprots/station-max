package cloudsdk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func pbBytes(field protowire.Number, v []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, field, protowire.BytesType), v)
}

func sampleSync() []byte {
	header := append(pbBytes(1, []byte("sync-id")), pbBytes(8, []byte("uuid-1"))...)
	auth := pbBytes(1, []byte("token-placeholder"))
	inner := append(pbBytes(1, header), pbBytes(5, auth)...)
	return append([]byte("AAPI"), pbBytes(1, inner)...)
}

func sampleRequest() []byte {
	header := append(pbBytes(1, []byte("req-id")), pbBytes(8, []byte("uuid-2"))...)
	meta := pbBytes(1, []byte("call-id"))
	client := append(pbBytes(8, []byte("2026-01-01T00:00:00Z")), pbBytes(9, []byte("UTC"))...)
	event := pbBytes(1, []byte("payload"))
	body := append(pbBytes(1, meta), pbBytes(2, client)...)
	body = append(body, pbBytes(3, event)...)
	inner := append(pbBytes(1, header), pbBytes(2, body)...)
	return append([]byte("AAPI"), pbBytes(1, inner)...)
}

func TestParseJSONVariants(t *testing.T) {
	base := CloudConfig{
		Headers: map[string]string{
			"X-UPRX-APP": "alice",
			"Accept":     "application/octet-stream",
			"X-Ignored":  "drop-me",
		},
		Sync:    sampleSync(),
		Request: sampleRequest(),
	}

	rawDirect, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	rawSession, err := json.Marshal(map[string]any{"pairing_key": "abc", "cloud": base})
	if err != nil {
		t.Fatal(err)
	}
	rawDashboard, err := json.Marshal(map[string]any{
		"label":         "Mini 3",
		"phone_profile": map[string]any{"cloud": base},
	})
	if err != nil {
		t.Fatal(err)
	}

	for name, input := range map[string][]byte{
		"direct":    rawDirect,
		"session":   rawSession,
		"dashboard": rawDashboard,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ParseJSON(input)
			if err != nil {
				t.Fatalf("ParseJSON(%s) failed: %v", name, err)
			}
			if got.Headers["X-UPRX-APP"] != "alice" || got.Headers["Accept"] != "application/octet-stream" {
				t.Fatalf("unexpected headers: %#v", got.Headers)
			}
			if _, ok := got.Headers["X-Ignored"]; ok {
				t.Fatalf("expected non-UPRX header to be stripped: %#v", got.Headers)
			}
			if err := Validate(got); err != nil {
				t.Fatalf("Validate failed: %v", err)
			}
		})
	}
}

func TestParseRawCapture(t *testing.T) {
	var buf []byte
	buf = append(buf, []byte("GET /uni.ws HTTP/1.1\r\nAccept: application/octet-stream\r\nX-UPRX-DEVICE-ID: dev-123\r\n\r\n")...)
	buf = append(buf, sampleSync()...)
	buf = append(buf, []byte("\n---next---\n")...)
	buf = append(buf, sampleRequest()...)

	got, err := ParseRaw(buf)
	if err != nil {
		t.Fatalf("ParseRaw failed: %v", err)
	}
	if got.Headers["X-UPRX-DEVICE-ID"] != "dev-123" || got.Headers["Accept"] != "application/octet-stream" {
		t.Fatalf("unexpected headers: %#v", got.Headers)
	}
	if err := Validate(got); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
}

func TestValidateRejectsInvalid(t *testing.T) {
	if err := Validate(CloudConfig{Sync: []byte("AAPI\x00"), Request: sampleRequest()}); err == nil {
		t.Fatal("expected invalid sync error")
	}
	if err := Validate(CloudConfig{Sync: sampleSync(), Request: []byte("AAPI\x00")}); err == nil {
		t.Fatal("expected invalid request error")
	}
	if err := Validate(CloudConfig{
		Headers: map[string]string{"X-UPRX-BAD": "a\r\nb"},
		Sync:    sampleSync(),
		Request: sampleRequest(),
	}); err == nil {
		t.Fatal("expected invalid header error")
	}
}

func TestADBPullAndPush(t *testing.T) {
	base := CloudConfig{
		Headers: map[string]string{"X-UPRX-APP": "alice"},
		Sync:    sampleSync(),
		Request: sampleRequest(),
	}
	payload, _ := json.Marshal(base)

	var seen [][]string
	var pushed []byte
	client := &ADBClient{
		Serial: "emulator-5554",
		Run: func(_ context.Context, stdin []byte, args ...string) ([]byte, error) {
			seen = append(seen, args)
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "exec-out run-as "+AppPackage+" cat "+RemoteExport) {
				return payload, nil
			}
			if strings.Contains(joined, "cat > "+RemoteIncoming) {
				pushed = append([]byte(nil), stdin...)
				return nil, nil
			}
			if strings.Contains(joined, "am broadcast") {
				return []byte("Broadcast completed: result=-1"), nil
			}
			return nil, errors.New("not found")
		},
	}

	got, src, err := client.PullCloud(context.Background())
	if err != nil {
		t.Fatalf("PullCloud failed: %v", err)
	}
	if src != "app:"+RemoteExport {
		t.Fatalf("unexpected source: %s", src)
	}
	if err := Validate(got); err != nil {
		t.Fatalf("pulled config invalid: %v", err)
	}

	if err := client.PushCloud(context.Background(), got); err != nil {
		t.Fatalf("PushCloud failed: %v", err)
	}
	if _, err := ParseJSON(pushed); err != nil {
		t.Fatalf("pushed payload invalid: %v", err)
	}
	if len(seen) < 4 || seen[0][0] != "-s" || seen[0][1] != "emulator-5554" {
		t.Fatalf("expected serial flag in adb calls: %#v", seen)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cloud.json")
	cfg := CloudConfig{
		Headers: map[string]string{"X-UPRX-APP": "alice"},
		Sync:    sampleSync(),
		Request: sampleRequest(),
	}
	if err := Save(out, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseJSON(b)
	if err != nil {
		t.Fatalf("ParseJSON after Save failed: %v", err)
	}
	if got.Headers["X-UPRX-APP"] != "alice" {
		t.Fatalf("unexpected headers after roundtrip: %#v", got.Headers)
	}
}

package cloudsdk

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDefaultTemplateValidAndClean(t *testing.T) {
	a := DefaultTemplate()
	b := DefaultTemplate()
	if err := Validate(a); err != nil {
		t.Fatalf("DefaultTemplate invalid: %v", err)
	}
	if a.Headers["X-UPRX-DEVICE-ID"] == "" || a.Headers["X-UPRX-DEVICE-ID"] == string(placeholderDeviceID) {
		t.Fatalf("device id not randomized: %q", a.Headers["X-UPRX-DEVICE-ID"])
	}
	if a.Headers["X-UPRX-DEVICE-ID"] == b.Headers["X-UPRX-DEVICE-ID"] {
		t.Fatalf("expected unique device id per template")
	}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"y0_", "1860899875", "14a4060e", "Barnaul", string(placeholderDeviceID)} {
		if bytes.Contains(raw, []byte(forbidden)) || bytes.Contains(a.Sync, []byte(forbidden)) || bytes.Contains(a.Request, []byte(forbidden)) {
			t.Fatalf("template leaked %q", forbidden)
		}
	}
}

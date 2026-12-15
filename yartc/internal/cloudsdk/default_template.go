package cloudsdk

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
)

//go:embed default_template.json
var defaultTemplateRaw []byte

var (
	placeholderDeviceID = []byte("00000000000000000000000000000000")
	placeholderUUID     = "00000000-0000-4000-8000-000000000000"
)

func randHex16() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func randUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// DefaultTemplate returns a clean anonymized mobile Alice cloud profile
// with a fresh random virtual device ID and session ID.
func DefaultTemplate() CloudConfig {
	var cfg CloudConfig
	if err := json.Unmarshal(defaultTemplateRaw, &cfg); err != nil {
		panic("invalid embedded default cloud template: " + err.Error())
	}
	devID := randHex16()
	devBytes := []byte(devID)
	ssid := randUUID()
	headers := make(map[string]string, len(cfg.Headers))
	for k, v := range cfg.Headers {
		if v == string(placeholderDeviceID) {
			v = devID
		} else if v == placeholderUUID {
			v = ssid
		}
		headers[k] = v
	}
	cfg.Headers = headers
	// placeholderDeviceID and devBytes are both 32 ASCII bytes, preserving protobuf lengths
	cfg.Sync = bytes.ReplaceAll(cfg.Sync, placeholderDeviceID, devBytes)
	cfg.Request = bytes.ReplaceAll(cfg.Request, placeholderDeviceID, devBytes)
	return Normalize(cfg)
}

// DefaultTemplateJSON marshals DefaultTemplate() as JSON bytes.
func DefaultTemplateJSON() ([]byte, error) {
	return json.Marshal(DefaultTemplate())
}

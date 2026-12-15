package cloudsdk

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

const maxFrameBytes = 131072
const maxHeaderValue = 16384

// CloudConfig matches internal/yandex.CloudConfig JSON layout.
type CloudConfig struct {
	Headers map[string]string `json:"headers"`
	Sync    []byte            `json:"sync"`
	Request []byte            `json:"request"`
	Speaker string            `json:"speaker,omitempty"`
}

var headerLineRe = regexp.MustCompile(`(?im)^(X-UPRX-[A-Za-z0-9-]+|Accept)\s*:\s*([^\r\n]+)\r?$`)

// Validate checks headers and required AAPI protobuf wire paths used by yandex.CreateOwnCall.
func Validate(cfg CloudConfig) error {
	if !validSyncFrame(cfg.Sync) {
		return errors.New("invalid cloud sync frame")
	}
	if !validRequestFrame(cfg.Request) {
		return errors.New("invalid cloud request frame")
	}
	for k, v := range cfg.Headers {
		if strings.ContainsAny(k+v, "\r\n") || len(v) >= maxHeaderValue {
			return errors.New("invalid cloud header")
		}
	}
	return nil
}

// Normalize filters headers to those forwarded to uniproxy and ensures non-nil map.
func Normalize(cfg CloudConfig) CloudConfig {
	out := CloudConfig{
		Headers: make(map[string]string),
		Sync:    append([]byte(nil), cfg.Sync...),
		Request: append([]byte(nil), cfg.Request...),
		Speaker: strings.TrimSpace(cfg.Speaker),
	}
	for k, v := range cfg.Headers {
		if (strings.HasPrefix(strings.ToUpper(k), "X-UPRX-") || strings.EqualFold(k, "Accept")) &&
			!strings.ContainsAny(v, "\r\n") && len(v) < maxHeaderValue {
			out.Headers[k] = v
		}
	}
	return out
}

// ParseJSON extracts and validates CloudConfig from direct cloud.json,
// a phone session profile ({"cloud": ...}), or dashboard-setup.json ({"phone_profile": {"cloud": ...}}).
func ParseJSON(data []byte) (CloudConfig, error) {
	if len(data) == 0 || len(data) > 512*1024 {
		return CloudConfig{}, errors.New("invalid cloud JSON size")
	}
	var direct CloudConfig
	if json.Unmarshal(data, &direct) == nil && len(direct.Sync) > 0 && len(direct.Request) > 0 {
		if err := Validate(direct); err != nil {
			return CloudConfig{}, err
		}
		return Normalize(direct), nil
	}
	var wrapped struct {
		Cloud        json.RawMessage `json:"cloud"`
		PhoneProfile struct {
			Cloud json.RawMessage `json:"cloud"`
		} `json:"phone_profile"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return CloudConfig{}, errors.New("invalid cloud JSON")
	}
	raw := wrapped.Cloud
	if len(raw) == 0 {
		raw = wrapped.PhoneProfile.Cloud
	}
	if len(raw) == 0 {
		return CloudConfig{}, errors.New("cloud profile not found in JSON")
	}
	var cfg CloudConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return CloudConfig{}, errors.New("invalid nested cloud JSON")
	}
	if err := Validate(cfg); err != nil {
		return CloudConfig{}, err
	}
	return Normalize(cfg), nil
}

// ParseAuto tries JSON parsing first, then falls back to scanning raw AAPI binary/log captures.
func ParseAuto(data []byte) (CloudConfig, error) {
	if cfg, err := ParseJSON(data); err == nil {
		return cfg, nil
	}
	return ParseRaw(data)
}

// ParseRaw scans raw bytes (logs, caches, or captured frames) for AAPI sync/request protobufs
// and X-UPRX-* / Accept headers.
func ParseRaw(data []byte) (CloudConfig, error) {
	if len(data) == 0 {
		return CloudConfig{}, errors.New("empty capture data")
	}
	cfg := CloudConfig{Headers: make(map[string]string)}
	for _, m := range headerLineRe.FindAllSubmatch(data, -1) {
		k := strings.TrimSpace(string(m[1]))
		v := strings.TrimSpace(string(m[2]))
		if len(v) < maxHeaderValue && !strings.ContainsAny(v, "\r\n") {
			cfg.Headers[k] = v
		}
	}

	magic := []byte("AAPI")
	for offset := 0; offset < len(data); {
		idx := bytes.Index(data[offset:], magic)
		if idx < 0 {
			break
		}
		start := offset + idx
		payload := data[start+len(magic):]
		frameLen := consumeProtoMessage(payload)
		if frameLen > 0 && frameLen <= maxFrameBytes {
			frame := append([]byte("AAPI"), payload[:frameLen]...)
			if len(cfg.Sync) == 0 && validSyncFrame(frame) {
				cfg.Sync = frame
			} else if len(cfg.Request) == 0 && validRequestFrame(frame) {
				cfg.Request = frame
			}
		}
		offset = start + len(magic)
		if len(cfg.Sync) > 0 && len(cfg.Request) > 0 {
			break
		}
	}

	if err := Validate(cfg); err != nil {
		return CloudConfig{}, err
	}
	return Normalize(cfg), nil
}

// Save writes CloudConfig as formatted JSON with 0600 permissions atomically.
func Save(path string, cfg CloudConfig) error {
	if err := Validate(cfg); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(Normalize(cfg), "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func validSyncFrame(raw []byte) bool {
	b := bytes.TrimPrefix(raw, []byte("AAPI"))
	if len(b) == 0 || len(b) > maxFrameBytes {
		return false
	}
	return hasPath(b, 1, 1) && hasPath(b, 1, 5)
}

func validRequestFrame(raw []byte) bool {
	b := bytes.TrimPrefix(raw, []byte("AAPI"))
	if len(b) == 0 || len(b) > maxFrameBytes {
		return false
	}
	return hasPath(b, 1, 1) && hasPath(b, 1, 2, 1) && hasPath(b, 1, 2, 2) && hasPath(b, 1, 2, 3)
}

func hasPath(b []byte, path ...protowire.Number) bool {
	cur := b
	for _, field := range path {
		next, ok := wireSingleBytes(cur, field)
		if !ok {
			return false
		}
		cur = next
	}
	return true
}

func wireSingleBytes(b []byte, field protowire.Number) ([]byte, bool) {
	var found []byte
	count := 0
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, false
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			return nil, false
		}
		if n == field {
			if t != protowire.BytesType {
				return nil, false
			}
			v, size := protowire.ConsumeBytes(b)
			if size < 0 {
				return nil, false
			}
			found = v
			count++
		}
		b = b[k:]
	}
	return found, count == 1
}

// consumeProtoMessage extracts a single self-delimiting AAPI top-level field-1 message.
func consumeProtoMessage(b []byte) int {
	limit := len(b)
	if limit > maxFrameBytes {
		limit = maxFrameBytes
	}
	n, t, z := protowire.ConsumeTag(b[:limit])
	if z < 0 || n != 1 || t != protowire.BytesType {
		return 0
	}
	k := protowire.ConsumeFieldValue(n, t, b[z:limit])
	if k < 0 || z+k > limit {
		return 0
	}
	return z + k
}

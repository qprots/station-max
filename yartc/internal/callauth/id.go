package callauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"
)

func proof(key, prefix []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("AliceRTC-paired-call-v1\x00"))
	h.Write(prefix)
	b := h.Sum(nil)[:8]
	b[0] = (b[0] & 63) | 128
	return b
}

// NewID packs a timestamp, randomness and a 62-bit tag into a UUID for ATS.
func NewID(key []byte, now time.Time) (string, error) {
	if len(key) != 32 {
		return "", errors.New("invalid pairing key")
	}
	var b [16]byte
	binary.BigEndian.PutUint32(b[:4], uint32(now.Unix()))
	if _, e := rand.Read(b[4:8]); e != nil {
		return "", e
	}
	b[6] = (b[6] & 15) | 64
	copy(b[8:], proof(key, b[:8]))
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}
func ValidID(key []byte, id string, now time.Time) bool {
	if len(key) != 32 || len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	b, e := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if e != nil || len(b) != 16 || b[6]>>4 != 4 || b[8]>>6 != 2 {
		return false
	}
	delta := now.Unix() - int64(binary.BigEndian.Uint32(b[:4]))
	if delta < -300 || delta > 300 {
		return false
	}
	return hmac.Equal(b[8:], proof(key, b[:8]))
}

// ReplayGuard persists accepted IDs across restarts until they expire.
type ReplayGuard struct {
	Path string
	mu   sync.Mutex
}

func (g *ReplayGuard) Accept(key []byte, id string, now time.Time) bool {
	if !ValidID(key, id, now) || g.Path == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	seen := map[string]int64{}
	b, e := os.ReadFile(g.Path)
	if e == nil {
		if len(b) > 2*1024*1024 || json.Unmarshal(b, &seen) != nil {
			return false
		}
	} else if !os.IsNotExist(e) {
		return false
	}
	for k, t := range seen {
		if now.Unix()-t > 900 {
			delete(seen, k)
		}
	}
	if _, ok := seen[id]; ok || len(seen) > 4096 {
		return false
	}
	seen[id] = now.Unix()
	b, e = json.Marshal(seen)
	if e != nil {
		return false
	}
	tmp := g.Path + ".tmp"
	if os.WriteFile(tmp, b, 0600) != nil {
		return false
	}
	if os.Rename(tmp, g.Path) != nil {
		return false
	}
	return true
}

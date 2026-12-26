package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	aliceStatePath   = "/data/adb/ledd/alice_state"
	bridgeLogPath    = "/data/quasar-bridge/bridge.log"
	aliceStateIdle   = "IDLE"
	aliceStateListen = "LISTENING"
	aliceStateThink  = "CONNECTING"
	aliceStateSpeak  = "SPEAKING"
)

type aliceAnimTracker struct {
	mu     sync.Mutex
	state  string
	expiry time.Time
}

var aliceAnim = &aliceAnimTracker{state: aliceStateIdle}

func writeAliceStateFile(state string, expiry time.Time) {
	_ = os.MkdirAll(filepath.Dir(aliceStatePath), 0755)
	expMs := int64(0)
	if state != "" && state != aliceStateIdle && state != "OFFLINE" && !expiry.IsZero() {
		expMs = expiry.UnixMilli()
	}
	data := []byte(fmt.Sprintf("%s %d\n", state, expMs))
	tmp := aliceStatePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err == nil {
		_ = os.Rename(tmp, aliceStatePath)
	}
}

func (a *aliceAnimTracker) set(state string, ttl time.Duration) {
	a.mu.Lock()
	if state == aliceStateIdle || state == "" || state == "OFFLINE" {
		a.state = aliceStateIdle
		a.expiry = time.Time{}
	} else {
		a.state = state
		a.expiry = time.Now().Add(ttl)
	}
	st, exp := a.state, a.expiry
	a.mu.Unlock()
	writeAliceStateFile(st, exp)
}

func (a *aliceAnimTracker) extendIf(expected string, ttl time.Duration) {
	a.mu.Lock()
	now := time.Now()
	if a.state != expected || !now.Before(a.expiry) {
		a.mu.Unlock()
		return
	}
	// Avoid rewriting the file on every log line: extend once the pending
	// expiry drops below half of the TTL.
	if a.expiry.Sub(now) < ttl/2 {
		a.expiry = now.Add(ttl)
		st, exp := a.state, a.expiry
		a.mu.Unlock()
		writeAliceStateFile(st, exp)
		return
	}
	a.mu.Unlock()
}

func (a *aliceAnimTracker) expireIfNeeded() {
	a.mu.Lock()
	if a.state == aliceStateIdle || a.expiry.IsZero() || time.Now().Before(a.expiry) {
		a.mu.Unlock()
		return
	}
	a.state = aliceStateIdle
	a.expiry = time.Time{}
	a.mu.Unlock()
	writeAliceStateFile(aliceStateIdle, time.Time{})
}

func (a *aliceAnimTracker) current() string {
	a.expireIfNeeded()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

func processBridgeLogLine(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if strings.Contains(line, `"msg":"frame"`) {
		dirClient := strings.Contains(line, `"direction":"client"`)
		dirServer := strings.Contains(line, `"direction":"server"`)
		if dirClient && strings.Contains(line, `"event":"VoiceInput"`) {
			aliceAnim.set(aliceStateListen, 15*time.Second)
			return
		}
		if dirServer {
			if strings.Contains(line, `"event":"TtsSpeak"`) ||
				strings.Contains(line, `"event":"AliceResponse"`) ||
				strings.Contains(line, `"event":"DeferredAliceResponse"`) {
				aliceAnim.set(aliceStateSpeak, 15*time.Second)
				return
			}
			if strings.Contains(line, `"event":"opaque"`) {
				aliceAnim.extendIf(aliceStateSpeak, 10*time.Second)
				return
			}
		}
		return
	}
	switch {
	case strings.Contains(line, `"msg":"native_asr_final"`):
		aliceAnim.set(aliceStateThink, 30*time.Second)
	case strings.Contains(line, `"msg":"native_route_decision"`):
		aliceAnim.set(aliceStateThink, 30*time.Second)
	case strings.Contains(line, `"msg":"native_audio_play_seen"`):
		// Music/radio/audio playback: let station-ledd show its VU meter.
		aliceAnim.set(aliceStateIdle, 0)
	case strings.Contains(line, `"msg":"native_playback_status"`):
		if strings.Contains(line, `"finished_reported":true`) {
			aliceAnim.set(aliceStateIdle, 0)
		}
	case strings.Contains(line, `"msg":"native_audio_paced"`) ||
		strings.Contains(line, `"msg":"native_audio_passthrough"`):
		aliceAnim.extendIf(aliceStateSpeak, 15*time.Second)
	}
}

// startAliceStateWatcher tails bridge.log and mirrors Alice's voice state into
// /data/adb/ledd/alice_state for station-ledd's Charlotte chibi animations.
func startAliceStateWatcher() {
	aliceAnim.set(aliceStateIdle, 0)
	var offset int64
	var partial string
	if fi, err := os.Stat(bridgeLogPath); err == nil {
		offset = fi.Size()
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		fi, err := os.Stat(bridgeLogPath)
		if err != nil {
			aliceAnim.expireIfNeeded()
			continue
		}
		if fi.Size() < offset {
			offset = 0
			partial = ""
		}
		if fi.Size() > offset {
			f, err := os.Open(bridgeLogPath)
			if err == nil {
				if _, err := f.Seek(offset, io.SeekStart); err == nil {
					data, _ := io.ReadAll(io.LimitReader(f, 4<<20))
					offset += int64(len(data))
					chunk := partial + string(data)
					lines := strings.Split(chunk, "\n")
					if len(lines) > 0 {
						partial = lines[len(lines)-1]
						for _, line := range lines[:len(lines)-1] {
							processBridgeLogLine(line)
						}
					}
				}
				_ = f.Close()
			}
		}
		aliceAnim.expireIfNeeded()
	}
}

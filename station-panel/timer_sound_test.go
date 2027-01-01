package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setupTimerSoundTest(t *testing.T) (string, string, []byte) {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "data")
	sdk := filepath.Join(root, "sdk")
	dir := filepath.Join(sdk, "files/system/sounds/common")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	orig := bytes.Repeat([]byte("RIFF....WAVEoriginal-stock-timer-"), 8)
	if err := os.WriteFile(filepath.Join(dir, "timer.wav"), orig, 0600); err != nil {
		t.Fatal(err)
	}
	initTimerSoundPaths(data, sdk)
	timerSoundInit()
	return data, sdk, orig
}

func TestTimerSoundPresetsBuildValidWAV(t *testing.T) {
	if len(timerSoundPresets) != 5 {
		t.Fatalf("presets = %d, want 5", len(timerSoundPresets))
	}
	ids := map[string]bool{}
	for _, p := range timerSoundPresets {
		if ids[p.ID] {
			t.Fatalf("duplicate preset id %q", p.ID)
		}
		ids[p.ID] = true
		wav, ok := buildTimerPresetWAV(p.ID)
		if !ok || len(wav) < 100000 {
			t.Fatalf("preset %s: ok=%v len=%d", p.ID, ok, len(wav))
		}
		if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
			t.Fatalf("preset %s: bad WAV header", p.ID)
		}
	}
	if _, ok := buildTimerPresetWAV("nope"); ok {
		t.Fatal("unknown preset must be rejected")
	}
}

func TestTimerSoundApplyPresetStandardAndPersist(t *testing.T) {
	data, sdk, orig := setupTimerSoundTest(t)
	target := filepath.Join(sdk, "files/system/sounds/common/timer.wav")

	if st := timerSoundStatusLocked(); st.Active != "standard" || !st.BackupReady || st.ActiveLabel != "Штатная мелодия" {
		t.Fatalf("initial status = %#v", st)
	}
	backup, err := os.ReadFile(filepath.Join(data, "timer_sound_standard.wav"))
	if err != nil || !bytes.Equal(backup, orig) {
		t.Fatalf("backup mismatch err=%v", err)
	}

	timerSoundMu.Lock()
	err = timerSoundApplyLocked("preset:chime")
	st := timerSoundStatusLocked()
	timerSoundMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != "preset:chime" || st.ActiveLabel != "Колокольчики" {
		t.Fatalf("status after preset = %#v", st)
	}
	installed, _ := os.ReadFile(target)
	wantWAV, _ := buildTimerPresetWAV("chime")
	if !bytes.Equal(installed, wantWAV) {
		t.Fatal("installed preset does not match generated WAV")
	}
	if fi, err := os.Stat(target); err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("target mode = %v err=%v", fi.Mode().Perm(), err)
	}

	// Simulate panel restart: metadata selects preset and target is restored.
	if err := os.WriteFile(target, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	initTimerSoundPaths(data, sdk)
	timerSoundInit()
	installed, _ = os.ReadFile(target)
	if !bytes.Equal(installed, wantWAV) {
		t.Fatal("preset was not reapplied on init")
	}

	timerSoundMu.Lock()
	err = timerSoundApplyLocked("standard")
	st = timerSoundStatusLocked()
	timerSoundMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != "standard" || st.ActiveLabel != "Штатная мелодия" {
		t.Fatalf("status after standard = %#v", st)
	}
	installed, _ = os.ReadFile(target)
	if !bytes.Equal(installed, orig) {
		t.Fatal("standard did not restore original bytes")
	}
}

func TestTimerSoundUploadAndPreview(t *testing.T) {
	_, sdk, orig := setupTimerSoundTest(t)
	target := filepath.Join(sdk, "files/system/sounds/common/timer.wav")

	mp3 := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bytes.Repeat([]byte{0x55}, 300)...)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "my melody.mp3")
	_, _ = fw.Write(mp3)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/timer-sound/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	apiTimerSoundUpload(rr, req)
	if rr.Code != 200 {
		t.Fatalf("upload status=%d body=%s", rr.Code, rr.Body.String())
	}
	var st timerSoundStatusResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Active != "custom" || st.Custom == nil || st.Custom.Name != "my melody.mp3" || st.Custom.Kind != "mp3" {
		t.Fatalf("upload status = %#v", st)
	}
	installed, _ := os.ReadFile(target)
	if !bytes.Equal(installed, mp3) {
		t.Fatal("custom bytes not installed")
	}

	// preview custom returns uploaded bytes
	rr = httptest.NewRecorder()
	apiTimerSoundPreview(rr, httptest.NewRequest(http.MethodGet, "/api/timer-sound/preview?id=custom", nil))
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "audio/mpeg" || !bytes.Equal(rr.Body.Bytes(), mp3) {
		t.Fatalf("custom preview code=%d ct=%q len=%d", rr.Code, rr.Header().Get("Content-Type"), rr.Body.Len())
	}
	// preview standard returns stock backup
	rr = httptest.NewRecorder()
	apiTimerSoundPreview(rr, httptest.NewRequest(http.MethodGet, "/api/timer-sound/preview?id=standard", nil))
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "audio/wav" || !bytes.Equal(rr.Body.Bytes(), orig) {
		t.Fatalf("standard preview code=%d ct=%q len=%d", rr.Code, rr.Header().Get("Content-Type"), rr.Body.Len())
	}
	// invalid upload is rejected
	var bad bytes.Buffer
	mw = multipart.NewWriter(&bad)
	fw, _ = mw.CreateFormFile("file", "bad.txt")
	_, _ = io.WriteString(fw, "not audio at all")
	_ = mw.Close()
	req = httptest.NewRequest(http.MethodPost, "/api/timer-sound/upload", &bad)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr = httptest.NewRecorder()
	apiTimerSoundUpload(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid upload status=%d", rr.Code)
	}
}

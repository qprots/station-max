package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	timerSoundMaxUpload  = 10 << 20 // 10 MiB
	timerSoundSampleRate = 44100
)

type timerSoundPreset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type timerSoundCustomInfo struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Size    int    `json:"size"`
	Updated int64  `json:"updated,omitempty"`
}

type timerSoundMeta struct {
	Active        string `json:"active"`
	CustomName    string `json:"customName,omitempty"`
	CustomKind    string `json:"customKind,omitempty"`
	CustomSize    int    `json:"customSize,omitempty"`
	CustomUpdated int64  `json:"customUpdated,omitempty"`
}

type timerSoundStatusResponse struct {
	OK          bool                  `json:"ok"`
	Active      string                `json:"active"`
	ActiveLabel string                `json:"activeLabel"`
	Presets     []timerSoundPreset    `json:"presets"`
	Custom      *timerSoundCustomInfo `json:"custom,omitempty"`
	BackupReady bool                  `json:"backupReady"`
	MaxUploadMB int                   `json:"maxUploadMB"`
}

type timerSoundActionRequest struct {
	Action string `json:"action"`
	ID     string `json:"id"`
}

var timerSoundPresets = []timerSoundPreset{
	{ID: "dawn", Name: "Рассвет"},
	{ID: "chime", Name: "Колокольчики"},
	{ID: "digital", Name: "Цифровой сигнал"},
	{ID: "pulse", Name: "Энергичный пульс"},
	{ID: "cosmos", Name: "Космос"},
}

var (
	timerSoundMu      sync.Mutex
	timerSoundReady   bool
	timerSoundDataDir = "/data/station-panel"
	timerSoundSDKDir  = "/data/data/com.yandex.io.sdk"
	timerSoundState   timerSoundMeta
)

func initTimerSoundPaths(dataDir, sdkDir string) {
	timerSoundMu.Lock()
	defer timerSoundMu.Unlock()
	timerSoundDataDir = dataDir
	timerSoundSDKDir = sdkDir
	timerSoundReady = false
}

func timerSoundTargetPath() string {
	return filepath.Join(timerSoundSDKDir, "files/system/sounds/common/timer.wav")
}

func timerSoundBackupPath() string {
	return filepath.Join(timerSoundDataDir, "timer_sound_standard.wav")
}

func timerSoundCustomPath() string {
	return filepath.Join(timerSoundDataDir, "timer_sound_custom.bin")
}

func timerSoundMetaPath() string {
	return filepath.Join(timerSoundDataDir, "timer_sound.json")
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

func normalizeStoredActive(active string) string {
	active = strings.TrimSpace(active)
	if active == "standard" || active == "custom" {
		return active
	}
	if strings.HasPrefix(active, "preset:") {
		id := strings.TrimPrefix(active, "preset:")
		for _, p := range timerSoundPresets {
			if p.ID == id {
				return active
			}
		}
	}
	return "standard"
}

func timerSoundActiveLabel(active string, customName string) string {
	if active == "standard" {
		return "Штатная мелодия"
	}
	if active == "custom" {
		if customName != "" {
			return "Свой файл: " + customName
		}
		return "Свой файл"
	}
	if strings.HasPrefix(active, "preset:") {
		id := strings.TrimPrefix(active, "preset:")
		for _, p := range timerSoundPresets {
			if p.ID == id {
				return p.Name
			}
		}
	}
	return "Штатная мелодия"
}

func timerSoundLoadMetaLocked() timerSoundMeta {
	meta := timerSoundMeta{Active: "standard"}
	b, err := os.ReadFile(timerSoundMetaPath())
	if err != nil {
		return meta
	}
	if json.Unmarshal(b, &meta) != nil {
		meta = timerSoundMeta{Active: "standard"}
	}
	meta.Active = normalizeStoredActive(meta.Active)
	return meta
}

func timerSoundSaveMetaLocked(meta timerSoundMeta) error {
	if err := os.MkdirAll(timerSoundDataDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := timerSoundMetaPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0600)
	return os.Rename(tmp, timerSoundMetaPath())
}

func timerSoundEnsureBackupLocked() error {
	if fileExists(timerSoundBackupPath()) {
		return nil
	}
	data, err := os.ReadFile(timerSoundTargetPath())
	if err != nil {
		return fmt.Errorf("не удалось прочитать штатный timer.wav: %w", err)
	}
	if len(data) < 128 {
		return errors.New("штатный timer.wav пуст или слишком мал")
	}
	if err := os.MkdirAll(timerSoundDataDir, 0700); err != nil {
		return err
	}
	tmp := timerSoundBackupPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0600)
	return os.Rename(tmp, timerSoundBackupPath())
}

// writeTimerSoundTargetLocked atomically replaces the stock timer.wav while
// preserving its owner/group/mode, so com.yandex.io.sdk (u0_a16, 0600) can
// still open it on the next timer ring.
func writeTimerSoundTargetLocked(data []byte) error {
	target := timerSoundTargetPath()
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	uid, gid := -1, -1
	mode := os.FileMode(0600)
	if fi, err := os.Stat(target); err == nil {
		mode = fi.Mode().Perm()
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(st.Uid), int(st.Gid)
		}
	} else if fi, err := os.Stat(filepath.Dir(target)); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(st.Uid), int(st.Gid)
		}
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".timer-sound-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	if os.Geteuid() == 0 && uid >= 0 {
		if err := os.Chown(tmp, uid, gid); err != nil {
			return fmt.Errorf("не удалось выставить владельца timer.wav: %w", err)
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func timerSoundInitLocked() {
	if timerSoundReady {
		return
	}
	if err := os.MkdirAll(timerSoundDataDir, 0700); err != nil {
		log.Printf("timer sound: mkdir %s: %v", timerSoundDataDir, err)
	}
	if err := timerSoundEnsureBackupLocked(); err != nil {
		log.Printf("timer sound: backup failed: %v", err)
	}
	timerSoundState = timerSoundLoadMetaLocked()
	timerSoundReady = true
	if timerSoundState.Active != "standard" {
		if err := timerSoundReapplyLocked(timerSoundState.Active); err != nil {
			log.Printf("timer sound: reapply %s failed: %v", timerSoundState.Active, err)
		}
	}
}

func timerSoundInit() {
	timerSoundMu.Lock()
	defer timerSoundMu.Unlock()
	timerSoundInitLocked()
}

func timerSoundReapplyLocked(active string) error {
	switch {
	case active == "standard":
		data, err := os.ReadFile(timerSoundBackupPath())
		if err != nil {
			return fmt.Errorf("штатный звук не найден: %w", err)
		}
		return writeTimerSoundTargetLocked(data)
	case active == "custom":
		data, err := os.ReadFile(timerSoundCustomPath())
		if err != nil {
			return fmt.Errorf("загруженный звук не найден: %w", err)
		}
		return writeTimerSoundTargetLocked(data)
	case strings.HasPrefix(active, "preset:"):
		id := strings.TrimPrefix(active, "preset:")
		data, ok := buildTimerPresetWAV(id)
		if !ok {
			return fmt.Errorf("неизвестная мелодия: %s", id)
		}
		return writeTimerSoundTargetLocked(data)
	default:
		return errors.New("неизвестный активный звук")
	}
}

func timerSoundStatusLocked() timerSoundStatusResponse {
	presets := append([]timerSoundPreset(nil), timerSoundPresets...)
	st := timerSoundStatusResponse{
		OK:          true,
		Active:      timerSoundState.Active,
		ActiveLabel: timerSoundActiveLabel(timerSoundState.Active, timerSoundState.CustomName),
		Presets:     presets,
		BackupReady: fileExists(timerSoundBackupPath()),
		MaxUploadMB: timerSoundMaxUpload >> 20,
	}
	if fileExists(timerSoundCustomPath()) && timerSoundState.CustomName != "" {
		st.Custom = &timerSoundCustomInfo{
			Name:    timerSoundState.CustomName,
			Kind:    timerSoundState.CustomKind,
			Size:    timerSoundState.CustomSize,
			Updated: timerSoundState.CustomUpdated,
		}
	}
	return st
}

func timerSoundApplyLocked(active string) error {
	timerSoundInitLocked()
	if err := timerSoundReapplyLocked(active); err != nil {
		return err
	}
	newState := timerSoundState
	newState.Active = active
	if err := timerSoundSaveMetaLocked(newState); err != nil {
		return err
	}
	timerSoundState = newState
	return nil
}

func apiTimerSound(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		timerSoundMu.Lock()
		timerSoundInitLocked()
		st := timerSoundStatusLocked()
		timerSoundMu.Unlock()
		jsonOK(w, st)
	case http.MethodPost:
		var req timerSoundActionRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		action := strings.ToLower(strings.TrimSpace(req.Action))
		var active string
		switch action {
		case "standard", "custom":
			active = action
		case "preset":
			id := strings.TrimSpace(req.ID)
			found := false
			for _, p := range timerSoundPresets {
				if p.ID == id {
					found = true
					break
				}
			}
			if !found {
				jsonErr(w, http.StatusBadRequest, "неизвестная мелодия")
				return
			}
			active = "preset:" + id
		default:
			jsonErr(w, http.StatusBadRequest, "неизвестное действие")
			return
		}
		timerSoundMu.Lock()
		err := timerSoundApplyLocked(active)
		var st timerSoundStatusResponse
		if err == nil {
			st = timerSoundStatusLocked()
		}
		timerSoundMu.Unlock()
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(w, st)
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

func sanitizeTimerSoundFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '"' || r == '<' || r == '>' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "melody"
	}
	runes := []rune(name)
	if len(runes) > 120 {
		name = string(runes[:120])
	}
	return name
}

// timerAudioKind validates the uploaded bytes by content (not just filename).
// decodebin in the stock app detects the container from data, while the file
// itself is always installed as timer.wav.
func timerAudioKind(data []byte) (kind, mime string, ok bool) {
	if len(data) < 128 {
		return "", "", false
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return "wav", "audio/wav", true
	}
	if len(data) >= 4 && string(data[0:4]) == "OggS" {
		return "ogg", "audio/ogg", true
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return "m4a", "audio/mp4", true
	}
	if len(data) >= 3 && string(data[0:3]) == "ID3" {
		return "mp3", "audio/mpeg", true
	}
	if data[0] == 0xFF && data[1]&0xE0 == 0xE0 {
		return "mp3", "audio/mpeg", true
	}
	return "", "", false
}

func apiTimerSoundUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, timerSoundMaxUpload+1<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		jsonErr(w, http.StatusBadRequest, "не удалось прочитать файл (максимум 10 МБ)")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		jsonErr(w, http.StatusBadRequest, "файл не выбран")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, timerSoundMaxUpload+1))
	if err != nil {
		jsonErr(w, http.StatusBadRequest, "ошибка чтения файла")
		return
	}
	if len(data) == 0 {
		jsonErr(w, http.StatusBadRequest, "файл пуст")
		return
	}
	if len(data) > timerSoundMaxUpload {
		jsonErr(w, http.StatusRequestEntityTooLarge, "файл больше 10 МБ")
		return
	}
	kind, _, ok := timerAudioKind(data)
	if !ok {
		jsonErr(w, http.StatusBadRequest, "формат не поддерживается: загрузите WAV, MP3, OGG/OPUS или M4A")
		return
	}
	name := sanitizeTimerSoundFilename(hdr.Filename)
	timerSoundMu.Lock()
	defer timerSoundMu.Unlock()
	timerSoundInitLocked()
	if err := os.MkdirAll(timerSoundDataDir, 0700); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmp := timerSoundCustomPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.Chmod(tmp, 0600)
	if err := os.Rename(tmp, timerSoundCustomPath()); err != nil {
		_ = os.Remove(tmp)
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := writeTimerSoundTargetLocked(data); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	newState := timerSoundState
	newState.Active = "custom"
	newState.CustomName = name
	newState.CustomKind = kind
	newState.CustomSize = len(data)
	newState.CustomUpdated = time.Now().Unix()
	if err := timerSoundSaveMetaLocked(newState); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	timerSoundState = newState
	jsonOK(w, timerSoundStatusLocked())
}

func apiTimerSoundPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	timerSoundMu.Lock()
	timerSoundInitLocked()
	if id == "" {
		id = timerSoundState.Active
	}
	var data []byte
	mime := "audio/wav"
	var err error
	switch {
	case id == "standard":
		data, err = os.ReadFile(timerSoundBackupPath())
		if err != nil {
			err = errors.New("штатная мелодия ещё не сохранена")
		}
	case id == "custom":
		data, err = os.ReadFile(timerSoundCustomPath())
		if err != nil {
			err = errors.New("свой файл ещё не загружен")
		} else {
			_, mime, _ = timerAudioKind(data)
			if timerSoundState.CustomKind == "mp3" {
				mime = "audio/mpeg"
			} else if timerSoundState.CustomKind == "ogg" {
				mime = "audio/ogg"
			} else if timerSoundState.CustomKind == "m4a" {
				mime = "audio/mp4"
			}
		}
	case strings.HasPrefix(id, "preset:"):
		presetID := strings.TrimPrefix(id, "preset:")
		var ok bool
		data, ok = buildTimerPresetWAV(presetID)
		if !ok {
			err = errors.New("неизвестная мелодия")
		}
	default:
		err = errors.New("неизвестная мелодия")
	}
	timerSoundMu.Unlock()
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	if len(data) == 0 {
		jsonErr(w, http.StatusNotFound, "файл не найден")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// ---------- built-in melody synthesis ----------

func midiHz(m int) float64 {
	return 440.0 * math.Pow(2.0, float64(m-69)/12.0)
}

type timerTone struct {
	start float64
	dur   float64
	midi  int
	amp   float64
	kind  int // 0=marimba/bell soft, 1=bell, 2=digital beep, 3=pad
}

func addTimerTone(out []float64, sr int, t timerTone) {
	freq := midiHz(t.midi)
	i0 := int(t.start * float64(sr))
	i1 := int((t.start + t.dur) * float64(sr))
	if i0 < 0 {
		i0 = 0
	}
	if i1 > len(out) {
		i1 = len(out)
	}
	for i := i0; i < i1; i++ {
		tt := float64(i-i0) / float64(sr)
		var env, wave float64
		switch t.kind {
		case 1: // bell with inharmonic partials
			ratios := []float64{1, 2.0, 2.76, 3.4, 5.4}
			amps := []float64{1, 0.42, 0.28, 0.18, 0.10}
			for k := range ratios {
				wave += amps[k] * math.Sin(2*math.Pi*freq*ratios[k]*tt) * math.Exp(-tt*(2.2+float64(k)*1.25)/t.dur)
			}
			env = math.Min(tt/0.004, 1)
			if rem := t.dur - tt; rem < 0.03 {
				env *= math.Max(rem/0.03, 0)
			}
		case 2: // digital beep
			wave = math.Tanh(4.0*math.Sin(2*math.Pi*freq*tt)) + 0.25*math.Sin(2*math.Pi*2*freq*tt)
			env = math.Min(tt/0.003, 1)
			if rem := t.dur - tt; rem < 0.02 {
				env *= math.Max(rem/0.02, 0)
			}
		case 3: // airy pad
			wave = math.Sin(2*math.Pi*freq*tt) + 0.55*math.Sin(2*math.Pi*freq*1.005*tt+0.4) + 0.25*math.Sin(2*math.Pi*freq*0.5*tt)
			attack := math.Min(tt/0.45, 1)
			release := math.Min((t.dur-tt)/0.55, 1)
			env = attack * math.Max(release, 0)
		default: // marimba-ish soft attack
			wave = math.Sin(2*math.Pi*freq*tt) + 0.32*math.Sin(2*math.Pi*2*freq*tt)*math.Exp(-tt*7/t.dur) +
				0.12*math.Sin(2*math.Pi*4*freq*tt)*math.Exp(-tt*12/t.dur)
			env = math.Min(tt/0.006, 1) * math.Exp(-tt*3.4/t.dur)
			if rem := t.dur - tt; rem < 0.025 {
				env *= math.Max(rem/0.025, 0)
			}
		}
		out[i] += wave * env * t.amp
	}
}

func normalizeTimerSamples(out []float64) {
	peak := 0.0
	for _, v := range out {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak > 0.85 {
		scale := 0.85 / peak
		for i := range out {
			out[i] *= scale
		}
	}
	// Avoid clicks at the file edges and when the app loops the sound.
	fade := timerSoundSampleRate * 12 / 1000
	if fade > 0 && len(out) > fade*2 {
		for i := 0; i < fade; i++ {
			g := float64(i) / float64(fade)
			out[i] *= g
			out[len(out)-1-i] *= g
		}
	}
}

func encodeTimerWAV(samples []float64) []byte {
	n := len(samples)
	buf := make([]byte, 44+2*n)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+2*n))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], timerSoundSampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], timerSoundSampleRate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(2*n))
	for i, s := range samples {
		if s > 0.999 {
			s = 0.999
		} else if s < -0.999 {
			s = -0.999
		}
		v := int16(math.Round(s * 32767.0))
		binary.LittleEndian.PutUint16(buf[44+2*i:], uint16(v))
	}
	return buf
}

func timerPresetTones(id string) (float64, []timerTone, bool) {
	switch id {
	case "dawn":
		dur := 6.2
		tones := []timerTone{
			{0.00, 1.4, 72, 0.34, 0}, {0.22, 1.4, 76, 0.30, 0}, {0.44, 1.5, 79, 0.31, 0}, {0.66, 2.1, 84, 0.35, 0},
			{1.60, 1.4, 79, 0.27, 0}, {1.82, 1.4, 76, 0.26, 0}, {2.04, 2.2, 72, 0.31, 0},
			{2.90, 1.4, 74, 0.27, 0}, {3.12, 1.4, 77, 0.27, 0}, {3.34, 1.5, 81, 0.29, 0}, {3.56, 2.1, 86, 0.33, 0},
			{4.42, 1.5, 84, 0.29, 0}, {4.66, 1.5, 79, 0.27, 0}, {4.90, 1.7, 76, 0.27, 0}, {5.14, 1.0, 72, 0.3, 0},
		}
		return dur, tones, true
	case "chime":
		dur := 5.8
		tones := []timerTone{
			{0.00, 1.9, 72, 0.30, 1}, {0.32, 1.9, 76, 0.28, 1}, {0.64, 2.0, 79, 0.30, 1}, {0.96, 2.3, 84, 0.34, 1},
			{1.65, 1.6, 88, 0.25, 1}, {1.95, 2.2, 84, 0.29, 1},
			{2.85, 1.8, 74, 0.28, 1}, {3.17, 1.8, 77, 0.28, 1}, {3.49, 1.9, 81, 0.30, 1}, {3.81, 2.2, 86, 0.33, 1},
			{4.65, 1.5, 84, 0.26, 1}, {4.95, 1.5, 79, 0.24, 1},
		}
		return dur, tones, true
	case "digital":
		dur := 4.2
		var tones []timerTone
		pattern := []int{81, 84, 81, 88, 86, 84, 81, 84}
		for rep := 0; rep < 2; rep++ {
			base := float64(rep) * 1.9
			for i, m := range pattern {
				tones = append(tones, timerTone{base + float64(i)*0.21, 0.15, m, 0.46, 2})
			}
		}
		return dur, tones, true
	case "pulse":
		dur := 6.1
		var tones []timerTone
		bass := []int{45, 45, 48, 48, 50, 50, 48, 43}
		for i, m := range bass {
			tones = append(tones, timerTone{float64(i) * 0.72, 0.65, m, 0.28, 0})
		}
		melody := []int{69, 72, 76, 72, 74, 76, 79, 76, 72, 76, 79, 84, 79, 76, 74, 72}
		for i, m := range melody {
			tones = append(tones, timerTone{float64(i) * 0.36, 0.55, m, 0.27, 0})
		}
		return dur, tones, true
	case "cosmos":
		dur := 6.6
		tones := []timerTone{
			{0.0, 4.2, 48, 0.20, 3}, {0.0, 4.2, 55, 0.16, 3}, {0.0, 4.2, 60, 0.14, 3},
			{2.3, 4.2, 50, 0.18, 3}, {2.3, 4.2, 57, 0.15, 3}, {2.3, 4.2, 62, 0.13, 3},
			{0.75, 1.8, 84, 0.25, 1}, {1.55, 1.8, 88, 0.24, 1}, {2.35, 2.0, 91, 0.25, 1},
			{3.25, 2.0, 86, 0.23, 1}, {4.15, 2.0, 84, 0.23, 1}, {5.05, 1.4, 79, 0.21, 1},
		}
		return dur, tones, true
	}
	return 0, nil, false
}

func buildTimerPresetWAV(id string) ([]byte, bool) {
	dur, tones, ok := timerPresetTones(id)
	if !ok {
		return nil, false
	}
	n := int(dur * timerSoundSampleRate)
	out := make([]float64, n)
	for _, t := range tones {
		addTimerTone(out, timerSoundSampleRate, t)
	}
	normalizeTimerSamples(out)
	return encodeTimerWAV(out), true
}

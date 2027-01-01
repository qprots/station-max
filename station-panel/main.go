package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed index.html
var indexHTML []byte

var (
	listenAddr = flag.String("listen", "0.0.0.0:8080", "listen address")
	dataDir    = flag.String("data-dir", "/data/station-panel", "panel data dir")
	quasarDir  = flag.String("quasar-dir", "/data/quasar-bridge", "quasar bridge data dir")
	sdkDir     = flag.String("sdk-dir", "/data/data/com.yandex.io.sdk", "yandex io sdk data dir")
)

const fakequasarIP = "10.15.11.3"

type panelConfig struct {
	Password    string `json:"password"`
	RouterToken string `json:"router_token,omitempty"`
}

var (
	panelMu  sync.RWMutex
	panelCfg panelConfig
	sessMu   sync.Mutex
	sessions = map[string]time.Time{}
)

func shPath() string {
	if _, err := os.Stat("/system/bin/sh"); err == nil {
		return "/system/bin/sh"
	}
	return "/bin/sh"
}

func runCmd(timeout time.Duration, cmd string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, shPath(), "-c", cmd)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func fileString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\r\n")
}

func jsonOK(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": msg})
}

func loadPanelConfig() {
	panelCfg = panelConfig{Password: "alisa"}
	b, err := os.ReadFile(filepath.Join(*dataDir, "config.json"))
	if err == nil {
		_ = json.Unmarshal(b, &panelCfg)
	}
	if panelCfg.Password == "" {
		panelCfg.Password = "alisa"
	}
}

func savePanelConfigLocked() error {
	b, _ := json.MarshalIndent(panelCfg, "", "  ")
	return os.WriteFile(filepath.Join(*dataDir, "config.json"), b, 0600)
}

func newSession() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sessionsPath() string {
	return filepath.Join(*dataDir, "sessions.json")
}

func loadSessions() {
	b, err := os.ReadFile(sessionsPath())
	if err != nil {
		return
	}
	m := map[string]time.Time{}
	if json.Unmarshal(b, &m) != nil {
		return
	}
	now := time.Now()
	sessMu.Lock()
	sessions = map[string]time.Time{}
	for tok, exp := range m {
		if tok != "" && now.Before(exp) {
			sessions[tok] = exp
		}
	}
	sessMu.Unlock()
}

func saveSessionsLocked() {
	b, _ := json.MarshalIndent(sessions, "", "  ")
	_ = os.MkdirAll(*dataDir, 0700)
	_ = os.WriteFile(sessionsPath(), b, 0600)
}

func hasValidSession(r *http.Request) bool {
	c, err := r.Cookie("panel_session")
	if err != nil || c.Value == "" {
		return false
	}
	sessMu.Lock()
	defer sessMu.Unlock()
	exp, ok := sessions[c.Value]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(sessions, c.Value)
		saveSessionsLocked()
		return false
	}
	return true
}

func authorized(r *http.Request) bool {
	if u, p, ok := r.BasicAuth(); ok {
		panelMu.RLock()
		pass := panelCfg.Password
		panelMu.RUnlock()
		if u == "admin" && p == pass {
			return true
		}
	}
	return hasValidSession(r)
}

func authWrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				jsonErr(w, http.StatusUnauthorized, "unauthorized")
			} else {
				w.Header().Set("WWW-Authenticate", `Basic realm="Station Max Panel"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
			}
			return
		}
		next(w, r)
	}
}

func apiSession(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]interface{}{"authenticated": authorized(r)})
}

func apiLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req struct {
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		jsonErr(w, http.StatusBadRequest, "bad request")
		return
	}
	panelMu.RLock()
	pass := panelCfg.Password
	panelMu.RUnlock()
	if req.Password != pass {
		jsonErr(w, http.StatusUnauthorized, "invalid password")
		return
	}
	ttl := 24 * time.Hour
	maxAge := 0 // session cookie: cleared when browser closes
	if req.Remember {
		ttl = 180 * 24 * time.Hour
		maxAge = int(ttl.Seconds())
	}
	tok := newSession()
	sessMu.Lock()
	sessions[tok] = time.Now().Add(ttl)
	saveSessionsLocked()
	sessMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "panel_session", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
	jsonOK(w, map[string]interface{}{"ok": true, "remember": req.Remember})
}

func apiLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("panel_session"); err == nil {
		sessMu.Lock()
		delete(sessions, c.Value)
		saveSessionsLocked()
		sessMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "panel_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	jsonOK(w, map[string]interface{}{"ok": true})
}

func backupFile(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	dir := filepath.Join(*dataDir, "backups", time.Now().Format("20060102-150405"))
	_ = os.MkdirAll(dir, 0755)
	_ = os.WriteFile(filepath.Join(dir, filepath.Base(path)), b, 0600)
}

func atomicWrite(path string, data []byte, mode os.FileMode, uid, gid int) error {
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if uid >= 0 && gid >= 0 {
		_ = os.Chown(tmp, uid, gid)
	}
	_ = os.Chmod(tmp, mode)
	return os.Rename(tmp, path)
}

// ---------- status ----------

type memInfo struct{ Total, Available int64 }

func readMem() memInfo {
	var m memInfo
	b, _ := os.ReadFile("/proc/meminfo")
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseInt(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			m.Total = v
		case "MemAvailable:":
			m.Available = v
		}
	}
	return m
}

func portOpen(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 350*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func bridgeHealth() map[string]interface{} {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get("http://127.0.0.1:8443/healthz")
	if err != nil {
		return map[string]interface{}{"ok": false, "error": err.Error()}
	}
	defer resp.Body.Close()
	var d map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return map[string]interface{}{"ok": false, "error": err.Error()}
	}
	d["ok"] = true
	return d
}

func apiStatus(w http.ResponseWriter, r *http.Request) {
	upRaw := fileString("/proc/uptime")
	upSec := 0.0
	if f := strings.Fields(upRaw); len(f) > 0 {
		upSec, _ = strconv.ParseFloat(f[0], 64)
	}
	var st syscall.Statfs_t
	_ = syscall.Statfs("/data", &st)
	dataFree := float64(st.Bavail) * float64(st.Bsize) / (1024 * 1024 * 1024)
	dataTotal := float64(st.Blocks) * float64(st.Bsize) / (1024 * 1024 * 1024)
	mem := readMem()
	sel := fileString("/sys/fs/selinux/enforce")
	ip, _ := runCmd(2*time.Second, "ip -4 addr show 2>/dev/null | grep 'inet ' | grep -v '127.0.0.1' | awk '{print $2}' | cut -d/ -f1 | head -1")
	// OTA is blocked by fakequasar (DNS interception of quasar.yandex.net -> 10.15.11.3
	// plus check_updates/allow_update/ota path blocking), not by a UID rule: updaterapp
	// UID 10034 is also used for yaosstore installs.
	otaDNS := false
	if ips, err := net.LookupHost("quasar.yandex.net"); err == nil {
		for _, ip := range ips {
			if ip == fakequasarIP {
				otaDNS = true
			}
		}
	}
	_, _ = os.Stat("/odm/.ota_blocked")
	otaMarker := false
	if _, err := os.Stat("/odm/.ota_blocked"); err == nil {
		otaMarker = true
	}
	ledSt := currentLedState()
	bridgePID, _ := runCmd(1*time.Second, "pidof quasar-bridge 2>/dev/null | awk '{print $1}'")
	sdkPID, _ := runCmd(1*time.Second, "pidof com.yandex.io.sdk 2>/dev/null | awk '{print $1}'")
	res := map[string]interface{}{
		"build":            fileString("/system/build.prop"),
		"uptime_sec":       upSec,
		"mem_total_mb":     mem.Total / 1024,
		"mem_avail_mb":     mem.Available / 1024,
		"data_free_gb":     dataFree,
		"data_total_gb":    dataTotal,
		"selinux":          sel,
		"ip":               strings.TrimSpace(ip),
		"hostname":         strings.TrimSpace(fileString("/proc/sys/kernel/hostname")),
		"bridge_pid":       strings.TrimSpace(bridgePID),
		"sdk_pid":          strings.TrimSpace(sdkPID),
		"bridge":           bridgeHealth(),
		"led_brightness":   ledSt.Brightness,
		"led_auto":         ledSt.Auto,
		"led_lux":          ledSt.Lux,
		"ledd_running":     leddAlive(),
		"led_display_mode": displayMode(),
		"alice_anim_state": aliceAnim.current(),
		"ota_blocked":      otaMarker,
		"ota_rule":         otaDNS,
		"hdmi_audio_on":    hdmiPropEnabled(),
		"hdmi_connected":   hdmiConnected(),
		"ports": map[string]bool{
			"8443": portOpen(8443),
			"4545": portOpen(4545),
			"5555": portOpen(5555),
			"2222": portOpen(2222),
			"8080": portOpen(8080),
		},
	}
	b, _ := runCmd(2*time.Second, "getprop ro.build.display.id 2>/dev/null")
	res["build"] = strings.TrimSpace(b)
	dev, _ := runCmd(1*time.Second, "getprop ro.product.device 2>/dev/null")
	res["device"] = strings.TrimSpace(dev)
	jsonOK(w, res)
}

// ---------- apps ----------

func bridgeConfigMap() map[string]interface{} {
	b, err := os.ReadFile(filepath.Join(*quasarDir, "config.json"))
	if err != nil {
		return nil
	}
	var m map[string]interface{}
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

func stVal(cfg map[string]interface{}, key, def string) string {
	if cfg == nil {
		return def
	}
	if st, ok := cfg["smarttube"].(map[string]interface{}); ok {
		if v, ok := st[key].(string); ok && v != "" {
			return v
		}
	}
	return def
}

func knownApps() []map[string]interface{} {
	cfg := bridgeConfigMap()
	defs := []struct {
		ID, Name, Pkg, Activity string
	}{
		{"smarttube", "SmartTube", stVal(cfg, "package", "org.smarttube.beta"), stVal(cfg, "package", "org.smarttube.beta") + "/com.liskovsoft.smartyoutubetv2.tv.ui.main.SplashActivity"},
		{"zona", "Zona TV", stVal(cfg, "zona_package", "mobi.zona"), stVal(cfg, "zona_activity", "mobi.zona/ru.zona.app.android.MainActivity")},
		{"lazy", "LazyMedia Deluxe", stVal(cfg, "lazy_package", "com.lazycatsoftware.lmd"), stVal(cfg, "lazy_activity", "com.lazycatsoftware.lmd/com.lazycatsoftware.lazymediadeluxe.ActivityStart")},
		{"lampa", "LAMPA", stVal(cfg, "lampa_package", "top.rootu.lampa"), stVal(cfg, "lampa_activity", "top.rootu.lampa/.MainActivity")},
	}
	inst, _ := runCmd(3*time.Second, "pm list packages 2>/dev/null")
	out := make([]map[string]interface{}, 0, len(defs))
	for _, d := range defs {
		installed := strings.Contains(inst, "package:"+d.Pkg+"\n") || strings.Contains(inst, "package:"+d.Pkg+"\r\n") || strings.HasSuffix(inst, "package:"+d.Pkg)
		ver := ""
		if installed {
			v, _ := runCmd(3*time.Second, fmt.Sprintf("dumpsys package %s 2>/dev/null | grep -m1 versionName= | cut -d= -f2", d.Pkg))
			ver = strings.TrimSpace(v)
		}
		out = append(out, map[string]interface{}{"id": d.ID, "name": d.Name, "package": d.Pkg, "activity": d.Activity, "installed": installed, "version": ver})
	}
	return out
}

func apiApps(w http.ResponseWriter, r *http.Request) {
	known := knownApps()
	installedSet := map[string]bool{}
	for _, a := range known {
		if a["installed"].(bool) {
			if p, ok := a["package"].(string); ok {
				installedSet[p] = true
			}
		}
	}
	out, _ := runCmd(3*time.Second, "pm list packages -3 2>/dev/null")
	others := []string{}
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "package:"))
		if p != "" && !installedSet[p] {
			others = append(others, p)
		}
	}
	jsonOK(w, map[string]interface{}{"known": known, "others": others})
}

var pkgRe = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)+$`)

func resolveLaunchActivity(pkg string) string {
	// Some phone/tablet APKs (e.g. TorrServe Silo) only declare LAUNCHER, not LEANBACK_LAUNCHER,
	// so they are hidden from the TV launcher but can still be started by explicit component.
	for _, cat := range []string{"android.intent.category.LEANBACK_LAUNCHER", "android.intent.category.LAUNCHER"} {
		res, _ := runCmd(4*time.Second, fmt.Sprintf("cmd package resolve-activity --brief -c %s %s 2>/dev/null | tail -1", cat, pkg))
		res = strings.TrimSpace(res)
		if strings.Contains(res, "/") && !strings.Contains(res, " ") {
			return res
		}
	}
	return ""
}

func launchApp(app string) (string, error) {
	cfg := bridgeConfigMap()
	var activity, pkg string
	switch app {
	case "home":
		return runCmd(5*time.Second, "input keyevent 3")
	case "settings":
		return runCmd(5*time.Second, "am start -a android.settings.SETTINGS")
	case "smarttube":
		pkg = stVal(cfg, "package", "org.smarttube.beta")
		activity = pkg + "/com.liskovsoft.smartyoutubetv2.tv.ui.main.SplashActivity"
	case "zona":
		pkg = stVal(cfg, "zona_package", "mobi.zona")
		activity = stVal(cfg, "zona_activity", "mobi.zona/ru.zona.app.android.MainActivity")
	case "lazy":
		pkg = stVal(cfg, "lazy_package", "com.lazycatsoftware.lmd")
		activity = stVal(cfg, "lazy_activity", "com.lazycatsoftware.lmd/com.lazycatsoftware.lazymediadeluxe.ActivityStart")
	case "lampa":
		pkg = stVal(cfg, "lampa_package", "top.rootu.lampa")
		activity = stVal(cfg, "lampa_activity", "top.rootu.lampa/.MainActivity")
	default:
		pkg = app
		if !pkgRe.MatchString(pkg) {
			return "", errors.New("invalid package name")
		}
		activity = resolveLaunchActivity(pkg)
		if activity == "" {
			return "", errors.New("no launchable activity for " + pkg)
		}
	}
	if activity == "" || !strings.Contains(activity, "/") {
		return "", errors.New("activity not configured for " + app)
	}
	out, err := runCmd(8*time.Second, fmt.Sprintf("input keyevent 224; am start -n %s", activity))
	if err != nil {
		return out, err
	}
	return out, nil
}

func apiApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		App    string `json:"app"`
		Action string `json:"action"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.App == "" {
		jsonErr(w, 400, "bad request")
		return
	}
	if req.Action == "" {
		req.Action = "launch"
	}
	if req.Action == "stop" {
		if !pkgRe.MatchString(req.App) {
			jsonErr(w, 400, "invalid package name")
			return
		}
		out, err := runCmd(5*time.Second, "am force-stop "+req.App)
		if err != nil {
			jsonErr(w, 500, out+": "+err.Error())
			return
		}
		jsonOK(w, map[string]interface{}{"ok": true, "output": out})
		return
	}
	if req.Action == "uninstall" {
		req.App = strings.TrimPrefix(req.App, "package:")
		if !pkgRe.MatchString(req.App) {
			jsonErr(w, 400, "invalid package name")
			return
		}
		_, _ = runCmd(4*time.Second, "am force-stop "+req.App)
		out, err := runCmd(20*time.Second, "pm uninstall "+req.App+" 2>&1")
		// pm uninstall can print Success and then linger until timeout on this firmware.
		if !strings.Contains(out, "Success") {
			msg := strings.TrimSpace(out)
			if err != nil {
				msg += ": " + err.Error()
			}
			jsonErr(w, 500, "uninstall failed: "+msg)
			return
		}
		jsonOK(w, map[string]interface{}{"ok": true, "output": out})
		return
	}
	out, err := launchApp(req.App)
	if err != nil {
		jsonErr(w, 500, strings.TrimSpace(out+": "+err.Error()))
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true, "output": out})
}

// ---------- remote ----------

var keyMap = map[string]int{
	"up": 19, "down": 20, "left": 21, "right": 22, "ok": 23, "center": 23,
	"back": 4, "home": 3, "menu": 82, "search": 84, "info": 165,
	"play_pause": 85, "play": 126, "pause": 127, "stop": 86, "next": 87, "prev": 88,
	"ff": 90, "rew": 89, "vol_up": 24, "vol_down": 25, "mute": 164,
	"power": 26, "wakeup": 224, "sleep": 223, "del": 67, "tab": 61, "escape": 111,
}

func apiKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Action string `json:"action"`
		Code   int    `json:"code"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	code, ok := keyMap[req.Action]
	if !ok && req.Code > 0 {
		code, ok = req.Code, true
	}
	if !ok {
		jsonErr(w, 400, "unknown action")
		return
	}
	out, err := runCmd(5*time.Second, fmt.Sprintf("input keyevent %d", code))
	if err != nil {
		jsonErr(w, 500, strings.TrimSpace(out+": "+err.Error()))
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true})
}

// ---------- config / prompts / llm ----------

func apiConfig(w http.ResponseWriter, r *http.Request) {
	bridgeRaw, _ := os.ReadFile(filepath.Join(*quasarDir, "config.json"))
	llmRaw, _ := os.ReadFile(filepath.Join(*quasarDir, "llm.json"))
	runtime, _ := os.ReadFile(filepath.Join(*quasarDir, "runtime.env"))
	pod, _ := os.ReadFile(filepath.Join(*quasarDir, "prompts", "podskazhi.txt"))
	slysh, _ := os.ReadFile(filepath.Join(*quasarDir, "prompts", "slysh.txt"))
	var bridge interface{}
	if len(bridgeRaw) > 0 {
		_ = json.Unmarshal(bridgeRaw, &bridge)
	}
	var llm interface{}
	if len(llmRaw) > 0 {
		_ = json.Unmarshal(llmRaw, &llm)
	}
	jsonOK(w, map[string]interface{}{
		"bridge":      bridge,
		"llm":         llm,
		"runtime_env": string(runtime),
		"prompts":     map[string]string{"podskazhi": string(pod), "slysh": string(slysh)},
	})
}

func readBodyLimit(r *http.Request, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r.Body, limit))
}

func apiConfigSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Kind string `json:"kind"`
		Data string `json:"data"`
	}
	body, err := readBodyLimit(r, 3<<20)
	if err != nil || json.Unmarshal(body, &req) != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	switch req.Kind {
	case "bridge":
		if !json.Valid([]byte(req.Data)) {
			jsonErr(w, 400, "invalid JSON")
			return
		}
		var v interface{}
		if json.Unmarshal([]byte(req.Data), &v) != nil {
			jsonErr(w, 400, "invalid JSON")
			return
		}
		p := filepath.Join(*quasarDir, "config.json")
		backupFile(p)
		if err := atomicWrite(p, []byte(req.Data), 0644, 0, 0); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	case "llm":
		if !json.Valid([]byte(req.Data)) {
			jsonErr(w, 400, "invalid JSON")
			return
		}
		p := filepath.Join(*quasarDir, "llm.json")
		backupFile(p)
		if err := atomicWrite(p, []byte(req.Data), 0600, 0, 0); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	case "runtime":
		p := filepath.Join(*quasarDir, "runtime.env")
		backupFile(p)
		if err := atomicWrite(p, []byte(req.Data), 0600, 0, 0); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	default:
		jsonErr(w, 400, "unknown config kind")
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true, "restart_required": true})
}

func apiPromptsSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if req.Name != "podskazhi" && req.Name != "slysh" {
		jsonErr(w, 400, "unknown prompt")
		return
	}
	p := filepath.Join(*quasarDir, "prompts", req.Name+".txt")
	backupFile(p)
	if err := atomicWrite(p, []byte(req.Text), 0644, 0, 0); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true})
}

func apiLLMTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Mode      string `json:"mode"`
		BaseURL   string `json:"base_url"`
		APIKey    string `json:"api_key"`
		Model     string `json:"model"`
		API       string `json:"api"`
		MaxTokens int    `json:"max_tokens"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if req.BaseURL == "" {
		jsonErr(w, 400, "base_url is empty")
		return
	}
	if req.API == "" {
		req.API = "chat_completions"
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 64
	}
	url := strings.TrimRight(req.BaseURL, "/")
	var payload map[string]interface{}
	isResponses := req.API == "responses"
	if isResponses {
		if !strings.HasSuffix(url, "/responses") {
			url += "/responses"
		}
		payload = map[string]interface{}{
			"model":             req.Model,
			"max_output_tokens": req.MaxTokens,
			"input":             "Ответь одним коротким словом: тест связи.",
		}
	} else {
		if !strings.HasSuffix(url, "/chat/completions") {
			url += "/chat/completions"
		}
		payload = map[string]interface{}{
			"model":      req.Model,
			"max_tokens": req.MaxTokens,
			"messages": []map[string]string{
				{"role": "user", "content": "Ответь одним коротким словом: тест связи."},
			},
		}
	}
	pb, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(pb))
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "station-panel/1.0")
	if host := strings.ToLower(httpReq.URL.Hostname()); host == "opencode.ai" || strings.HasSuffix(host, ".opencode.ai") {
		sum := sha256.Sum256([]byte("station-panel:" + req.APIKey))
		h := hex.EncodeToString(sum[:16])
		httpReq.Header.Set("x-opencode-session", h[0:8]+"-"+h[8:12]+"-"+h[12:16]+"-"+h[16:20]+"-"+h[20:32])
	}
	if req.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+req.APIKey)
	}
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		jsonOK(w, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		jsonOK(w, map[string]interface{}{"ok": false, "status": resp.StatusCode, "error": truncate(string(body), 1000)})
		return
	}
	reply := ""
	var parsed map[string]interface{}
	if json.Unmarshal(body, &parsed) == nil {
		if isResponses {
			if c, ok := parsed["output_text"].(string); ok {
				reply = c
			}
			if reply == "" {
				if output, ok := parsed["output"].([]interface{}); ok {
					var parts []string
					for _, item := range output {
						im, ok := item.(map[string]interface{})
						if !ok {
							continue
						}
						if content, ok := im["content"].([]interface{}); ok {
							for _, part := range content {
								pm, ok := part.(map[string]interface{})
								if !ok {
									continue
								}
								if text, ok := pm["text"].(string); ok && text != "" {
									parts = append(parts, text)
								}
							}
						}
					}
					reply = strings.Join(parts, " ")
				}
			}
		} else if choices, ok := parsed["choices"].([]interface{}); ok && len(choices) > 0 {
			if cm, ok := choices[0].(map[string]interface{}); ok {
				if msg, ok := cm["message"].(map[string]interface{}); ok {
					if c, ok := msg["content"].(string); ok {
						reply = c
					}
				}
			}
		}
	}
	if reply == "" {
		reply = truncate(string(body), 1000)
	}
	jsonOK(w, map[string]interface{}{"ok": true, "status": resp.StatusCode, "reply": reply})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ---------- logs ----------

func tailFile(path string, lines int) (string, int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", 0, err
	}
	maxBytes := int64(1024 * 1024)
	start := int64(0)
	if st.Size() > maxBytes {
		start = st.Size() - maxBytes
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	_, _ = f.Seek(start, io.SeekStart)
	b, err := io.ReadAll(f)
	if err != nil {
		return "", 0, err
	}
	parts := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	if lines > 0 && len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n"), st.Size(), nil
}

func apiLogs(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	var out string
	var err error
	var path string
	switch name {
	case "bridge":
		path = filepath.Join(*quasarDir, "bridge.log")
		out, _, err = tailFile(path, lines)
	case "autostart":
		path = filepath.Join(*quasarDir, "autostart.log")
		out, _, err = tailFile(path, lines)
	case "conversations":
		path = filepath.Join(*quasarDir, "conversations.jsonl")
		out, _, err = tailFile(path, lines)
	case "logcat":
		out, err = runCmd(8*time.Second, fmt.Sprintf("logcat -d -t %d 2>/dev/null", lines))
		path = "logcat -d"
	default:
		jsonErr(w, 400, "unknown log")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true, "path": path, "text": out})
}

// ---------- stream ----------

const (
	bridgeURL  = "ws://127.0.0.1:8443/uni.ws"
	yandexURL  = "wss://uniproxy.alice.yandex.net/uni.ws"
	quicURL    = "uniproxy-quic.alice.yandex.net:8443/uni.ws"
	datRelPath = "files/data/data/user_config.dat"
	cfgRelPath = "files/system/quasar.cfg"
	ovlRelPath = "files/system/yandexstation_2_overlay.cfg"
)

var (
	reProxy = regexp.MustCompile(`"(uniProxyUrl)"\s*:\s*"[^"]*"`)
	reQuic  = regexp.MustCompile(`"(uniProxyQuicUrl)"\s*:\s*"[^"]*"`)
	reDat   = regexp.MustCompile(`"uniProxyUrl"\s*:\s*"[^"]*"\s*`)
)

func readDatURLs() []string {
	b, err := os.ReadFile(filepath.Join(*sdkDir, datRelPath))
	if err != nil {
		return nil
	}
	ms := regexp.MustCompile(`"uniProxyUrl"\s*:\s*"([^"]*)"`).FindAllSubmatch(b, -1)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, string(m[1]))
	}
	return out
}

func streamStatus() map[string]interface{} {
	cfg := fileString(filepath.Join(*sdkDir, cfgRelPath))
	cfgURL := ""
	if m := regexp.MustCompile(`"uniProxyUrl"\s*:\s*"([^"]*)"`).FindStringSubmatch(cfg); len(m) > 1 {
		cfgURL = m[1]
	}
	quic := ""
	if m := regexp.MustCompile(`"uniProxyQuicUrl"\s*:\s*"([^"]*)"`).FindStringSubmatch(cfg); len(m) > 1 {
		quic = m[1]
	}
	dats := readDatURLs()
	active := ""
	if len(dats) > 0 {
		active = dats[len(dats)-1]
	}
	mode := "unknown"
	if strings.Contains(active, "127.0.0.1:8443") {
		mode = "bridge"
	} else if strings.Contains(active, "uniproxy.alice.yandex.net") {
		mode = "yandex"
	}
	sdkPID, _ := runCmd(1*time.Second, "pidof com.yandex.io.sdk 2>/dev/null")
	return map[string]interface{}{"mode": mode, "cfg_url": cfgURL, "quic": quic, "dat_urls": dats, "active_url": active, "sdk_pid": strings.TrimSpace(sdkPID)}
}

func setRouterMode(mode string) error {
	panelMu.RLock()
	token := panelCfg.RouterToken
	panelMu.RUnlock()
	if token == "" {
		return errors.New("router token not configured")
	}
	body, _ := json.Marshal(map[string]string{"mode": mode})
	req, err := http.NewRequest(http.MethodPost, "https://"+fakequasarIP+"/__fakequasar/mode", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Panel-Token", token)
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("router mode HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func switchStream(mode string) (map[string]interface{}, error) {
	if mode != "bridge" && mode != "yandex" {
		return nil, errors.New("mode must be bridge or yandex")
	}
	// Router-side fakequasar is the source of truth for Max sync: switch its mode first,
	// then restart io.sdk so it receives the updated sync config.
	if err := setRouterMode(mode); err != nil {
		return nil, fmt.Errorf("router sync mode: %w", err)
	}
	for _, rel := range []string{cfgRelPath, ovlRelPath, datRelPath} {
		backupFile(filepath.Join(*sdkDir, rel))
	}
	_, _ = runCmd(3*time.Second, "kill -9 $(pidof com.yandex.io.sdk) 2>/dev/null || true")
	pid := ""
	for i := 0; i < 20; i++ {
		time.Sleep(700 * time.Millisecond)
		if p, _ := runCmd(1*time.Second, "pidof com.yandex.io.sdk 2>/dev/null"); strings.TrimSpace(p) != "" {
			pid = strings.TrimSpace(p)
			break
		}
	}
	deadline := time.Now().Add(18 * time.Second)
	st := streamStatus()
	for time.Now().Before(deadline) {
		st = streamStatus()
		if st["mode"] == mode && fmt.Sprint(st["sdk_pid"]) != "" {
			break
		}
		time.Sleep(800 * time.Millisecond)
	}
	return map[string]interface{}{"ok": true, "mode": mode, "sdk_pid": pid, "router_mode_set": true, "status": st}, nil
}

func apiStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		jsonOK(w, streamStatus())
		return
	}
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "GET or POST only")
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || (req.Mode != "bridge" && req.Mode != "yandex") {
		jsonErr(w, 400, "mode must be bridge or yandex")
		return
	}
	res, err := switchStream(req.Mode)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, res)
}

// ---------- system / led / password / reboot ----------

const (
	ledBrightnessPath = "/sys/class/backlight/fb4/brightness"
	ledAutoFlagPath   = "/data/station-panel/led_auto"
	ledSensorPath     = "/sys/bus/iio/devices/iio:device0/in_intensity_input"
)

var ledMu sync.Mutex

func ledAutoEnabled() bool {
	b, err := os.ReadFile(ledAutoFlagPath)
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

func ledSetAutoFlag(on bool) error {
	v := "0\n"
	if on {
		v = "1\n"
	}
	return os.WriteFile(ledAutoFlagPath, []byte(v), 0644)
}

func ledReadLux() float64 {
	s := strings.TrimSpace(fileString(ledSensorPath))
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0
	}
	return f
}

func ledReadBrightness() int {
	n, _ := strconv.Atoi(strings.TrimSpace(fileString(ledBrightnessPath)))
	if n < 0 {
		return 0
	}
	if n > 200 {
		return 200
	}
	return n
}

// ledTargetFromLux maps ambient illuminance (ltr308als01, lux) to LED screen
// brightness 10..200 using a log curve: dark ~15, room ~75, bright ~135, sun ~200.
func ledTargetFromLux(lux float64) int {
	if lux < 0 {
		lux = 0
	}
	ratio := math.Log10(1+lux) / 3.0
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return 10 + int(math.Round(190*ratio))
}

func ledWriteBrightness(v int, save bool) error {
	if v < 0 {
		v = 0
	}
	if v > 200 {
		v = 200
	}
	if err := os.WriteFile(ledBrightnessPath, []byte(strconv.Itoa(v)), 0644); err != nil {
		return err
	}
	if save {
		_ = os.WriteFile("/data/local/tmp/led_brightness", []byte(strconv.Itoa(v)), 0644)
	}
	return nil
}

// applyLedAutoStepLocked must be called with ledMu held.
func applyLedAutoStepLocked(smooth bool) {
	if !ledAutoEnabled() {
		return
	}
	target := ledTargetFromLux(ledReadLux())
	cur := ledReadBrightness()
	next := target
	if smooth {
		d := target - cur
		if d == 0 {
			return
		}
		step := int(math.Round(float64(d) * 0.5))
		if step == 0 {
			if d > 0 {
				step = 1
			} else {
				step = -1
			}
		}
		next = cur + step
	}
	if next != cur {
		_ = ledWriteBrightness(next, true)
	}
}

func startLedAutoLoop() {
	ledMu.Lock()
	if !leddAlive() {
		applyLedAutoStepLocked(false)
	}
	ledMu.Unlock()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		if leddAlive() {
			continue // station-ledd owns fb4/fb5 + ALS brightness
		}
		ledMu.Lock()
		applyLedAutoStepLocked(true)
		ledMu.Unlock()
	}
}

type panelLEDState struct {
	Brightness int
	Auto       bool
	Lux        float64
}

func localLedState() panelLEDState {
	return panelLEDState{Brightness: ledReadBrightness(), Auto: ledAutoEnabled(), Lux: ledReadLux()}
}

func currentLedState() panelLEDState {
	if leddAlive() {
		if st, err := leddStatus(); err == nil {
			ls := localLedState()
			if v, ok := st["matrixBrightness"].(float64); ok {
				ls.Brightness = int(v)
			}
			if v, ok := st["matrixAuto"].(bool); ok {
				ls.Auto = v
			}
			if v, ok := st["alsLux"].(float64); ok {
				ls.Lux = v
			}
			return ls
		}
	}
	return localLedState()
}

func panelLedJSON(s panelLEDState) map[string]interface{} {
	return map[string]interface{}{"ok": true, "brightness": s.Brightness, "auto": s.Auto, "lux": s.Lux}
}

func ledStateJSON() map[string]interface{} {
	return map[string]interface{}{
		"ok":         true,
		"brightness": ledReadBrightness(),
		"auto":       ledAutoEnabled(),
		"lux":        ledReadLux(),
	}
}

func apiLED(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		jsonOK(w, panelLedJSON(currentLedState()))
		return
	}
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "GET or POST only")
		return
	}
	var req struct {
		Brightness *int  `json:"brightness"`
		Auto       *bool `json:"auto"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || (req.Brightness == nil && req.Auto == nil) {
		jsonErr(w, 400, "bad request")
		return
	}
	useLedd := leddAlive()
	if req.Auto != nil {
		on := *req.Auto
		if useLedd {
			fields := map[string]interface{}{}
			cur := currentLedState().Brightness
			if on {
				fields["matrixBrightness"] = -1
			} else {
				fields["matrixBrightness"] = cur
			}
			if _, err := leddControl(fields); err != nil {
				jsonErr(w, 500, "ledd: "+err.Error())
				return
			}
			ledMu.Lock()
			_ = ledSetAutoFlag(on)
			if !on {
				_ = ledWriteBrightness(cur, true)
			}
			ledMu.Unlock()
		} else {
			ledMu.Lock()
			err := ledSetAutoFlag(on)
			if err == nil && on {
				applyLedAutoStepLocked(false)
			}
			ledMu.Unlock()
			if err != nil {
				jsonErr(w, 500, "write auto flag: "+err.Error())
				return
			}
		}
	}
	if req.Brightness != nil {
		b := *req.Brightness
		if b < 0 {
			b = 0
		}
		if b > 200 {
			b = 200
		}
		if useLedd {
			if _, err := leddControl(map[string]interface{}{"matrixBrightness": b}); err != nil {
				jsonErr(w, 500, "ledd: "+err.Error())
				return
			}
			ledMu.Lock()
			_ = ledSetAutoFlag(false) // manual brightness disables auto mode
			_ = ledWriteBrightness(b, true)
			ledMu.Unlock()
		} else {
			ledMu.Lock()
			_ = ledSetAutoFlag(false)
			err := ledWriteBrightness(b, true)
			ledMu.Unlock()
			if err != nil {
				jsonErr(w, 500, "write brightness: "+err.Error())
				return
			}
		}
	}
	jsonOK(w, panelLedJSON(currentLedState()))
}
func apiPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Password) < 4 {
		jsonErr(w, 400, "password must be at least 4 chars")
		return
	}
	panelMu.Lock()
	panelCfg.Password = req.Password
	err := savePanelConfigLocked()
	panelMu.Unlock()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	// Смена пароля завершает все прочие сессии, текущую оставляем.
	keep := ""
	if c, err := r.Cookie("panel_session"); err == nil {
		keep = c.Value
	}
	sessMu.Lock()
	for tok := range sessions {
		if tok != keep {
			delete(sessions, tok)
		}
	}
	saveSessionsLocked()
	sessMu.Unlock()
	jsonOK(w, map[string]interface{}{"ok": true})
}

func apiRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Target string `json:"target"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	switch req.Target {
	case "bridge":
		_, _ = runCmd(3*time.Second, "pkill -x quasar-bridge 2>/dev/null || true")
		time.Sleep(500 * time.Millisecond)
		out, err := runCmd(6*time.Second, "/odm/bin/start-quasar.sh")
		// wait for port
		for i := 0; i < 15; i++ {
			time.Sleep(500 * time.Millisecond)
			if portOpen(8443) {
				jsonOK(w, map[string]interface{}{"ok": true, "output": out})
				return
			}
		}
		jsonErr(w, 500, "bridge did not start: "+out+" "+fmt.Sprint(err))
	case "mediadaemon":
		_, _ = runCmd(4*time.Second, "pkill -f mediaseeker.dex 2>/dev/null || true; sleep 1; /odm/bin/start-mediadaemon.sh")
		jsonOK(w, map[string]interface{}{"ok": true})
	case "panel":
		jsonOK(w, map[string]interface{}{"ok": true, "note": "panel restart via service not required"})
	default:
		jsonErr(w, 400, "unknown target")
	}
}

func apiReboot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	jsonOK(w, map[string]interface{}{"ok": true})
	go func() {
		time.Sleep(500 * time.Millisecond)
		_, _ = runCmd(8*time.Second, "sync; reboot")
	}()
}

// ---------- APK install ----------

func apiInstallAPK(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		jsonErr(w, 400, "multipart form required: "+err.Error())
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		jsonErr(w, 400, "file field required")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(hdr.Filename), ".apk") {
		jsonErr(w, 400, "only .apk accepted")
		return
	}
	tmp := "/data/local/tmp/panel-install.apk"
	dst, err := os.Create(tmp)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	n, err := io.Copy(dst, io.LimitReader(file, 300<<20))
	_ = dst.Close()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	before, _ := runCmd(4*time.Second, "pm list packages -3 2>/dev/null")
	out, err := runCmd(120*time.Second, fmt.Sprintf("pm install -r -d -g %s 2>&1", tmp))
	if err != nil || !strings.Contains(out, "Success") {
		jsonErr(w, 500, "install failed: "+out)
		return
	}
	after, _ := runCmd(4*time.Second, "pm list packages -3 2>/dev/null")
	beforeSet := map[string]bool{}
	for _, l := range strings.Split(before, "\n") {
		beforeSet[strings.TrimPrefix(strings.TrimSpace(l), "package:")] = true
	}
	newPkg := ""
	for _, l := range strings.Split(after, "\n") {
		p := strings.TrimPrefix(strings.TrimSpace(l), "package:")
		if p != "" && !beforeSet[p] {
			newPkg = p
			break
		}
	}
	if newPkg == "" {
		// maybe update of existing; parse package from apk via dumpsys? leave
	}
	_ = os.Remove(tmp)
	jsonOK(w, map[string]interface{}{"ok": true, "output": out, "bytes": n, "package": newPkg})
}

// ---------- main ----------

func main() {
	flag.Parse()
	_ = os.MkdirAll(*dataDir, 0700)
	loadPanelConfig()
	loadSessions()
	// If router token not set, generate one and persist (used by panel for fakequasar mode switching if available)
	panelMu.Lock()
	if panelCfg.RouterToken == "" {
		rb := make([]byte, 16)
		_, _ = rand.Read(rb)
		panelCfg.RouterToken = hex.EncodeToString(rb)
		_ = savePanelConfigLocked()
	}
	panelMu.Unlock()
	initTimerSoundPaths(*dataDir, *sdkDir)
	timerSoundInit()
	go hdmiRestoreOnStart()
	go startLedAutoLoop()
	go startAliceStateWatcher()
	go startWeatherUpdater()
	startMetricsCollector()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/session", apiSession)
	mux.HandleFunc("/api/login", apiLogin)
	mux.HandleFunc("/api/logout", apiLogout)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(indexHTML)
	})
	api := func(path string, h http.HandlerFunc) { mux.HandleFunc(path, authWrap(h)) }
	api("/api/status", apiStatus)
	api("/api/metrics", apiMetrics)
	api("/api/roomcal", apiRoomcal)
	api("/api/hdmi", apiHdmi)
	api("/api/ledd", apiLedd)
	api("/api/weather", apiWeather)
	api("/api/player", apiPlayer)
	api("/api/timer-sound", apiTimerSound)
	api("/api/timer-sound/upload", apiTimerSoundUpload)
	api("/api/timer-sound/preview", apiTimerSoundPreview)
	api("/api/display", apiDisplay)
	api("/api/blehid", apiBleHid)
	api("/api/apps", apiApps)
	api("/api/app", apiApp)
	api("/api/key", apiKey)
	api("/api/config", apiConfig)
	api("/api/config/save", apiConfigSave)
	api("/api/prompts/save", apiPromptsSave)
	api("/api/llm/test", apiLLMTest)
	api("/api/logs", apiLogs)
	api("/api/stream", apiStream)
	api("/api/led", apiLED)
	api("/api/password", apiPassword)
	api("/api/restart", apiRestart)
	api("/api/reboot", apiReboot)
	api("/api/apps/install", apiInstallAPK)

	srv := &http.Server{
		Addr:              *listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("station-panel listening on %s (data=%s quasar=%s)", *listenAddr, *dataDir, *quasarDir)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

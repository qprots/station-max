package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	displayModePath      = "/data/adb/ledd/display_mode"
	displayModeCharlotte = "charlotte"
	displayModeAlice     = "alice"
	fbMatrixDev          = "/dev/graphics/fb4"
	fbRingDev            = "/dev/graphics/fb5"
	fbMatrixBrightness   = "/sys/class/backlight/fb4/brightness"
	fbRingBrightness     = "/sys/class/backlight/fb5/brightness"
	sdkPackageName       = "com.yandex.io.sdk"
	sdkApkPath           = "/system/priv-app/ServicesIosdk/ServicesIosdk.apk"
	sdkPatchedApkPath    = "/data/adb/ServicesIosdk.patched.apk"
)

var displayMu sync.Mutex

func normalizeDisplayMode(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), displayModeAlice) {
		return displayModeAlice
	}
	return displayModeCharlotte
}

func displayMode() string {
	b, err := os.ReadFile(displayModePath)
	if err != nil {
		return displayModeCharlotte
	}
	return normalizeDisplayMode(string(b))
}

func writeDisplayMode(mode string) error {
	if err := os.MkdirAll(filepath.Dir(displayModePath), 0755); err != nil {
		return err
	}
	tmp := displayModePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(mode+"\n"), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, displayModePath)
}

func sdkPIDs() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		cmd := strings.TrimRight(string(b), "\x00")
		if cmd == "" {
			continue
		}
		args := strings.Split(cmd, "\x00")
		if len(args) > 0 && (args[0] == sdkPackageName || strings.HasPrefix(args[0], sdkPackageName+":")) {
			out = append(out, pid)
		}
	}
	return out
}

func procHasFb(pid int) bool {
	fds, err := os.ReadDir(filepath.Join("/proc", strconv.Itoa(pid), "fd"))
	if err != nil {
		return false
	}
	for _, fd := range fds {
		link, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "fd", fd.Name()))
		if err != nil {
			continue
		}
		if link == fbMatrixDev || link == fbRingDev {
			return true
		}
	}
	return false
}

func sdkFbPIDs() []int {
	var out []int
	for _, pid := range sdkPIDs() {
		if procHasFb(pid) {
			out = append(out, pid)
		}
	}
	return out
}

func fbModeString(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%04o", fi.Mode().Perm())
}

func setFbPermissions(perm os.FileMode) error {
	if err := os.Chmod(fbMatrixDev, perm); err != nil {
		return fmt.Errorf("chmod %s: %w", fbMatrixDev, err)
	}
	if err := os.Chmod(fbRingDev, perm); err != nil {
		return fmt.Errorf("chmod %s: %w", fbRingDev, err)
	}
	return nil
}

func setBacklightPermissions(perm os.FileMode) {
	for _, path := range []string{fbMatrixBrightness, fbRingBrightness} {
		_ = os.Chmod(path, perm)
	}
}

func sdkPatchedMounted() bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	return strings.Contains(string(b), " "+sdkApkPath+" ")
}

func mountSdkPatched() error {
	if sdkPatchedMounted() {
		return nil
	}
	if _, err := os.Stat(sdkPatchedApkPath); err != nil {
		return fmt.Errorf("патченый APK не найден: %w", err)
	}
	out, err := runCmd(5*time.Second, "mount --bind "+sdkPatchedApkPath+" "+sdkApkPath)
	if err != nil {
		return fmt.Errorf("mount patched APK: %s %v", strings.TrimSpace(out), err)
	}
	if !sdkPatchedMounted() {
		return errors.New("патченый APK не смонтирован")
	}
	return nil
}

func unmountSdkPatched() error {
	if !sdkPatchedMounted() {
		return nil
	}
	// Lazy unmount immediately detaches the bind from the namespace, so any
	// new ServicesIosdk launch opens the stock APK even while old processes
	// still map the patched one.
	out, err := runCmd(5*time.Second, "umount -l "+sdkApkPath)
	if err != nil {
		return fmt.Errorf("umount patched APK: %s %v", strings.TrimSpace(out), err)
	}
	if sdkPatchedMounted() {
		return errors.New("патченый APK всё ещё смонтирован")
	}
	return nil
}

func killSDKProcesses() {
	old := sdkPIDs()
	for _, pid := range old {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, oldPid := range old {
		for time.Now().Before(deadline) {
			found := false
			for _, pid := range sdkPIDs() {
				if pid == oldPid {
					found = true
					break
				}
			}
			if !found {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func startSDKProcesses() {
	services := [][2]string{
		{"com.yandex.io.sdk/com.yandex.devices.io.service.common.YandexIoBindableService", "ru.yandex.quasar.io.sdk.START_QUASAR_DAEMONS"},
		{"com.yandex.io.sdk/.YandexIoAliceService", "ru.yandex.quasar.io.sdk.START_ALICE_SERVICE"},
		{"com.yandex.io.sdk/.YandexIoConfigService", "com.yandex.tv.action.BIND_YANDEX_IO_CONFIG_SERVICE"},
		{"com.yandex.io.sdk/.iocom.IoSdkIoComHostService", "ru.yandex.quasar.services.iocom.SERVICE"},
	}
	for _, svc := range services {
		go func(component, action string) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = exec.CommandContext(ctx, "am", "start-service", "-n", component, "-a", action).Run()
		}(svc[0], svc[1])
	}
}

func procMapsRealFb(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasSuffix(line, " "+fbMatrixDev) || strings.HasSuffix(line, " "+fbRingDev) {
			return true
		}
	}
	return false
}

func sdkMapsRealFb() bool {
	for _, pid := range sdkFbPIDs() {
		if procMapsRealFb(pid) {
			return true
		}
	}
	return false
}

// restartSDKProcesses restarts stock Alice immediately through its exported
// service entrypoints. Letting ActivityManager recover a SIGKILLed process on
// its own applies crash backoff (up to 31 s for AliceService/ConfigService).
func restartSDKProcesses() {
	killSDKProcesses()
	startSDKProcesses()
}

func waitSDKNoFb(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(sdkFbPIDs()) == 0 {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("штатная Алиса всё ещё держит fb4/fb5")
}

func waitSDKWithFbMode(timeout time.Duration, expectPatched bool) error {
	deadline := time.Now().Add(timeout)
	var stableSince time.Time
	for time.Now().Before(deadline) {
		fbPids := sdkFbPIDs()
		if !expectPatched {
			if len(fbPids) > 0 && sdkMapsRealFb() {
				return nil
			}
		} else if len(fbPids) > 0 && !sdkMapsRealFb() {
			if stableSince.IsZero() {
				stableSince = time.Now()
			} else if time.Since(stableSince) >= 300*time.Millisecond {
				return nil
			}
		} else {
			stableSince = time.Time{}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if expectPatched {
		return errors.New("штатная Алиса не загрузила патченый LED-контроллер (fb4/fb5)")
	}
	return errors.New("штатная Алиса не получила доступ к LED-экрану")
}

func applyDisplayModeLocked(mode string) error {
	mode = normalizeDisplayMode(mode)
	if mode == displayModeAlice {
		if err := leddService("stop"); err != nil {
			return err
		}
		if err := writeDisplayMode(displayModeAlice); err != nil {
			return err
		}
		umountErr := unmountSdkPatched()
		killSDKProcesses()
		if umountErr != nil {
			return umountErr
		}
		if err := setFbPermissions(0660); err != nil {
			return err
		}
		setBacklightPermissions(0666)
		startSDKProcesses()
		if err := waitSDKWithFbMode(15*time.Second, false); err != nil {
			return err
		}
		return nil
	}

	if err := writeDisplayMode(displayModeCharlotte); err != nil {
		return err
	}
	// Mount first: ActivityManager may respawn ServicesIosdk right after kill,
	// and the respawned process must open the patched APK.
	if err := mountSdkPatched(); err != nil {
		return err
	}
	if err := setFbPermissions(0660); err != nil {
		return err
	}
	// In Charlotte mode station-ledd owns LED rendering; stock Alice runs the
	// patched ServicesIosdk APK (anonymous LED mapping) so its volume/LED
	// capabilities initialize without touching the real fb4/fb5 memory.
	// Block stock Alice from overwriting ledd's ALS/manual backlight values.
	setBacklightPermissions(0644)
	killSDKProcesses()
	if err := leddService("start"); err != nil {
		return err
	}
	startSDKProcesses()
	if err := waitSDKWithFbMode(15*time.Second, true); err != nil {
		return err
	}
	return nil
}

func switchDisplayMode(mode string) error {
	displayMu.Lock()
	defer displayMu.Unlock()
	return applyDisplayModeLocked(mode)
}

func displayState() map[string]interface{} {
	mode := displayMode()
	pids := sdkPIDs()
	fbPids := sdkFbPIDs()
	return map[string]interface{}{
		"ok":                true,
		"mode":              mode,
		"leddRunning":       leddAlive(),
		"sdkPids":           pids,
		"sdkFbPids":         fbPids,
		"sdkHasFb":          len(fbPids) > 0,
		"sdkMapsRealFb":     sdkMapsRealFb(),
		"patchedApkMounted": sdkPatchedMounted(),
		"fb4Mode":           fbModeString(fbMatrixDev),
		"fb5Mode":           fbModeString(fbRingDev),
	}
}

func apiDisplay(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, displayState())
	case http.MethodPost:
		var req struct {
			Mode string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		mode := strings.ToLower(strings.TrimSpace(req.Mode))
		if mode != displayModeAlice && mode != displayModeCharlotte {
			jsonErr(w, http.StatusBadRequest, "mode must be alice or charlotte")
			return
		}
		if err := switchDisplayMode(mode); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(w, displayState())
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

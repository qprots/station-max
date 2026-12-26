package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	hdmiDexPath = "/data/adb/bin/hdmictl.dex"
	hdmiProp    = "persist.vendor.audio_sink.hdmi"
)

func hdmiPropEnabled() bool {
	out, _ := runCmd(2*time.Second, "getprop "+hdmiProp+" 2>/dev/null")
	return strings.TrimSpace(out) == "true"
}

// hdmiConnected reports whether an HDMI sink/TV is currently detected by the HDMI TX.
func hdmiConnected() bool {
	b, err := os.ReadFile("/sys/class/switch/hdmi/state")
	if err != nil {
		return false
	}
	s := strings.TrimSpace(string(b))
	return s == "1" || strings.HasSuffix(s, "=1")
}

func hdmiSetEnabled(on bool) error {
	if st, err := os.Stat(hdmiDexPath); err != nil || st.IsDir() {
		return errors.New("HDMI helper не установлен: " + hdmiDexPath)
	}
	arg := "off"
	if on {
		arg = "on"
	}
	// SystemExtensionService's HdmiAudio service (system UID/system_app SELinux context)
	// writes persist.vendor.audio_sink.hdmi and calls AudioManager.setWiredDeviceConnectionState.
	// The helper replicates exactly those two calls under the same SELinux context.
	cmd := fmt.Sprintf("/system/bin/toybox runcon u:r:system_app:s0 env CLASSPATH=%s /system/bin/app_process /system/bin HdmiCtl %s 2>&1", hdmiDexPath, arg)
	out, err := runCmd(12*time.Second, cmd)
	trimmed := strings.TrimSpace(out)
	if err != nil {
		return fmt.Errorf("HDMI helper: %s: %v", trimmed, err)
	}
	if !strings.Contains(trimmed, "prop_set=ok") || !strings.Contains(trimmed, "wired_state=") {
		return errors.New("HDMI helper неожиданный ответ: " + trimmed)
	}
	if got := hdmiPropEnabled(); got != on {
		return fmt.Errorf("HDMI состояние не изменилось (prop=%v, want %v): %s", got, on, trimmed)
	}
	return nil
}

func hdmiState() map[string]interface{} {
	return map[string]interface{}{
		"ok":        true,
		"enabled":   hdmiPropEnabled(),
		"connected": hdmiConnected(),
	}
}

func apiHdmi(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, hdmiState())
	case http.MethodPost:
		var req struct {
			Enabled *bool  `json:"enabled"`
			Action  string `json:"action"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		var on bool
		switch {
		case req.Enabled != nil:
			on = *req.Enabled
		case req.Action == "on":
			on = true
		case req.Action == "off":
			on = false
		default:
			jsonErr(w, http.StatusBadRequest, "enabled or action=on/off required")
			return
		}
		if err := hdmiSetEnabled(on); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(w, hdmiState())
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

// hdmiRestoreOnStart re-applies a persisted "on" state after boot/panel restart:
// the Yandex SystemExtensionService resets the wired HDMI device to unavailable at boot.
func hdmiRestoreOnStart() {
	if !hdmiPropEnabled() {
		return
	}
	for i := 0; i < 6; i++ {
		if err := hdmiSetEnabled(true); err == nil {
			return
		}
		time.Sleep(5 * time.Second)
	}
}

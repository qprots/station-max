package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	blehidPidPath     = "/data/adb/blehid.pid"
	blehidLogPath     = "/data/adb/blehid.log"
	blehidMapPath     = "/data/adb/blehid-map.json"
	blehidBatteryPath = "/data/adb/blehid.battery"
	blehidStartScript = "/data/adb/bin/start-blehid.sh"
)

func blehidDefaultMapping() map[string]int {
	return map[string]int{
		"0x41":  23,  // OK / MenuPick -> DPAD_CENTER
		"0x42":  19,  // Up
		"0x43":  20,  // Down
		"0x44":  21,  // Left
		"0x45":  22,  // Right
		"0x224": 4,   // Back
		"0x223": 3,   // Home
		"0x196": 82,  // Menu / browser button
		"0xe9":  24,  // Volume Up
		"0xea":  25,  // Volume Down
		"0xe2":  164, // Mute
		"0xcf":  231, // Voice Assist
		"0xcd":  85,  // Play/Pause
		"0xb5":  87,  // Next
		"0xb6":  88,  // Previous
		"0xb7":  86,  // Stop
		"0xb0":  126, // Play
		"0xb1":  127, // Pause
		"0x30":  26,  // Power
		"0x8e":  0,
		"0x19c": 0,
		"0x19e": 0,
		"0x19f": 0,
	}
}

func loadBlehidMapping() map[string]int {
	m := blehidDefaultMapping()
	b, err := os.ReadFile(blehidMapPath)
	if err != nil {
		return m
	}
	var file map[string]int
	if json.Unmarshal(b, &file) != nil {
		return m
	}
	for k, v := range file {
		key := strings.ToLower(strings.TrimSpace(k))
		if v >= 0 && v <= 400 {
			m[key] = v
		}
	}
	return m
}

func blehidDaemonPID() (int, bool) {
	b, err := os.ReadFile(blehidPidPath)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	cmd, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || !strings.Contains(string(cmd), "BleHidDaemon") {
		return 0, false
	}
	return pid, true
}

func blehidBluetoothOn() bool {
	out, err := runCmd(1500*time.Millisecond, "settings get global bluetooth_on 2>/dev/null")
	return err == nil && strings.TrimSpace(out) == "1"
}

func blehidStatusFromLog(logText string, running bool) (string, string, string) {
	if !running {
		return "stopped", "Мост остановлен", ""
	}
	lines := strings.Split(logText, "\n")
	device := ""
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if device == "" && strings.HasPrefix(line, "FOUND ") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				device = f[1]
			}
		}
		switch {
		case strings.Contains(line, "READY subscribed"):
			return "connected", "Пульт подключён", device
		case strings.Contains(line, "DAEMON_STOP"):
			return "stopped", "Мост остановлен", ""
		case strings.Contains(line, "SCAN_STARTED"), strings.Contains(line, "RECONNECT"), strings.Contains(line, "SCAN_FAILED"):
			return "searching", "Поиск пульта — переведите пульт в режим сопряжения", device
		case strings.Contains(line, "CONNECTING "), strings.Contains(line, "FOUND "):
			return "connecting", "Подключение к пульту…", device
		case strings.Contains(line, "DAEMON_START"):
			return "starting", "Запуск моста…", device
		}
	}
	return "unknown", "Состояние неизвестно", device
}

func blehidStatusText(status string) string {
	switch status {
	case "connected":
		return "Пульт подключён"
	case "searching":
		return "Поиск пульта — переведите пульт в режим сопряжения"
	case "connecting":
		return "Подключение к пульту…"
	case "starting":
		return "Запуск моста…"
	case "stopped":
		return "Мост остановлен"
	default:
		return "Состояние неизвестно"
	}
}

func blehidState() map[string]interface{} {
	pid, running := blehidDaemonPID()
	logText, _, _ := tailFile(blehidLogPath, 80)
	status, statusText, device := blehidStatusFromLog(logText, running)
	if running {
		raw := strings.TrimSpace(fileString("/data/adb/blehid.state"))
		if raw != "" {
			f := strings.Fields(raw)
			if len(f) > 0 {
				status = f[0]
				if len(f) > 1 {
					device = f[1]
				}
				statusText = blehidStatusText(status)
			}
		}
	} else {
		status = "stopped"
		statusText = blehidStatusText(status)
	}
	battery := -1
	if b, err := os.ReadFile(blehidBatteryPath); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v >= 0 && v <= 100 {
			battery = v
		}
	}
	return map[string]interface{}{
		"ok":             true,
		"bluetooth_on":   blehidBluetoothOn(),
		"daemon_running": running,
		"pid":            pid,
		"status":         status,
		"status_text":    statusText,
		"device":         device,
		"battery":        battery,
		"mapping":        loadBlehidMapping(),
		"log":            logText,
	}
}

func stopBleHid() {
	if pid, running := blehidDaemonPID(); running {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		for i := 0; i < 12; i++ {
			time.Sleep(100 * time.Millisecond)
			if _, ok := blehidDaemonPID(); !ok {
				break
			}
		}
		if _, ok := blehidDaemonPID(); ok {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			time.Sleep(150 * time.Millisecond)
		}
	}
	_ = os.Remove(blehidPidPath)
}

func startBleHid() error {
	if _, running := blehidDaemonPID(); running {
		return nil
	}
	if _, err := os.Stat(blehidStartScript); err != nil {
		return err
	}
	_, err := runCmd(6*time.Second, blehidStartScript)
	if err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	return nil
}

func apiBleHid(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, blehidState())
	case http.MethodPost:
		var req struct {
			Action  string         `json:"action"`
			Mapping map[string]int `json:"mapping"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		switch req.Action {
		case "connect":
			stopBleHid()
			if _, err := runCmd(15*time.Second, "svc bluetooth disable; sleep 1; svc bluetooth enable; sleep 2"); err != nil {
				jsonErr(w, http.StatusInternalServerError, "не удалось перезапустить Bluetooth: "+err.Error())
				return
			}
			if err := startBleHid(); err != nil {
				jsonErr(w, http.StatusInternalServerError, "не удалось запустить мост: "+err.Error())
				return
			}
			time.Sleep(700 * time.Millisecond)
		case "start":
			if err := startBleHid(); err != nil {
				jsonErr(w, http.StatusInternalServerError, "не удалось запустить мост: "+err.Error())
				return
			}
		case "stop":
			stopBleHid()
		case "save_mapping":
			out := map[string]int{}
			for k, v := range req.Mapping {
				key := strings.ToLower(strings.TrimSpace(k))
				if !strings.HasPrefix(key, "0x") {
					jsonErr(w, http.StatusBadRequest, "неверный код кнопки: "+k)
					return
				}
				if _, err := strconv.ParseUint(key[2:], 16, 16); err != nil {
					jsonErr(w, http.StatusBadRequest, "неверный код кнопки: "+k)
					return
				}
				if v < 0 || v > 400 {
					jsonErr(w, http.StatusBadRequest, "неверный код клавиши для "+k)
					return
				}
				out[key] = v
			}
			if len(out) == 0 {
				jsonErr(w, http.StatusBadRequest, "пустая карта кнопок")
				return
			}
			b, _ := json.MarshalIndent(out, "", "  ")
			if err := atomicWrite(blehidMapPath, append(b, '\n'), 0644, -1, -1); err != nil {
				jsonErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			time.Sleep(150 * time.Millisecond)
		default:
			jsonErr(w, http.StatusBadRequest, "unknown action")
			return
		}
		jsonOK(w, blehidState())
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

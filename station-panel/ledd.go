package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	leddPIDPath     = "/data/adb/ledd/ledd.pid"
	leddStartScript = "/data/adb/post-boot.d/10-ledd.sh"
	leddBaseURL     = "http://127.0.0.1:8766"
)

var leddHTTPClient = &http.Client{Timeout: 4 * time.Second}

func leddPID() int {
	b, err := os.ReadFile(leddPIDPath)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

func leddAlive() bool {
	pid := leddPID()
	if pid <= 0 {
		return false
	}
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
		comm := strings.TrimSpace(string(b))
		if comm != "" && comm != "station-ledd" {
			return false
		}
	}
	return true
}

func leddHTTP(method, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequest(method, leddBaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := leddHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("station-ledd недоступен: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("station-ledd HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func leddStatus() (map[string]interface{}, error) {
	b, err := leddHTTP(http.MethodGet, "/status", nil)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	m["running"] = true
	m["pid"] = leddPID()
	m["displayMode"] = displayMode()
	return m, nil
}

func leddControl(fields map[string]interface{}) (map[string]interface{}, error) {
	if !leddAlive() {
		return nil, errors.New("station-ledd не запущен")
	}
	body, _ := json.Marshal(fields)
	if _, err := leddHTTP(http.MethodPost, "/control", body); err != nil {
		return nil, err
	}
	return leddStatus()
}

func leddService(action string) error {
	switch action {
	case "start":
		if leddAlive() {
			return nil
		}
		if out, err := runCmd(5*time.Second, leddStartScript); err != nil {
			return fmt.Errorf("start station-ledd: %s %v", strings.TrimSpace(out), err)
		}
	case "stop":
		pid := leddPID()
		if pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGTERM)
			for i := 0; i < 20; i++ {
				time.Sleep(100 * time.Millisecond)
				if syscall.Kill(pid, 0) != nil {
					break
				}
			}
			_ = syscall.Kill(pid, syscall.SIGKILL)
			_ = os.Remove(leddPIDPath)
		}
	case "restart":
		if err := leddService("stop"); err != nil {
			return err
		}
		return leddService("start")
	default:
		return errors.New("unknown service action")
	}
	for i := 0; i < 30; i++ {
		if action == "stop" {
			if !leddAlive() {
				return nil
			}
		} else if leddAlive() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if action == "stop" {
		return nil
	}
	return errors.New("station-ledd не запустился")
}

func apiLedd(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !leddAlive() {
			jsonOK(w, map[string]interface{}{"ok": false, "running": false, "displayMode": displayMode(), "error": "station-ledd не запущен"})
			return
		}
		st, err := leddStatus()
		if err != nil {
			jsonOK(w, map[string]interface{}{"ok": false, "running": false, "error": err.Error()})
			return
		}
		jsonOK(w, st)
	case http.MethodPost:
		body, err := io.ReadAll(io.LimitReader(r.Body, 8192))
		if err != nil || len(bytes.TrimSpace(body)) == 0 {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		var req map[string]interface{}
		if err := json.Unmarshal(body, &req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		if svc, ok := req["service"].(string); ok && svc != "" {
			if (svc == "start" || svc == "restart") && displayMode() == displayModeAlice {
				jsonErr(w, http.StatusConflict, "Сейчас выбран экран Алисы. Переключите экран на Анимации.")
				return
			}
			if svc == "stop" && displayMode() == displayModeCharlotte {
				if err := switchDisplayMode(displayModeAlice); err != nil {
					jsonErr(w, http.StatusInternalServerError, err.Error())
					return
				}
				jsonOK(w, map[string]interface{}{"ok": true, "running": false, "displayMode": displayMode(), "error": "station-ledd остановлен — экран ведёт штатная Алиса"})
				return
			}
			if err := leddService(svc); err != nil {
				jsonErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			if st, err := leddStatus(); err == nil {
				jsonOK(w, st)
			} else {
				jsonOK(w, map[string]interface{}{"ok": true, "running": leddAlive(), "displayMode": displayMode()})
			}
			return
		}
		if !leddAlive() {
			jsonErr(w, http.StatusServiceUnavailable, "station-ledd не запущен")
			return
		}
		if _, err := leddHTTP(http.MethodPost, "/control", body); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		st, err := leddStatus()
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(w, st)
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

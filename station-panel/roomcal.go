package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	roomcalBin         = "/data/adb/bin/station-roomcal"
	roomcalSweepDex    = "/data/adb/bin/sweepplayer.dex"
	roomcalStatePath   = "/data/adb/roomcal/state.json"
	roomcalMeasurePath = "/data/adb/roomcal/measurement.json"
	roomcalPdmInfo     = "/proc/asound/card0/pcm1c/info"
	roomcalPdmStatus   = "/proc/asound/card0/pcm1c/sub0/status"
)

var roomcalCalibMu sync.Mutex

type roomcalFileBackup struct {
	path    string
	data    []byte
	existed bool
}

func backupRoomcalFile(path string) roomcalFileBackup {
	b := roomcalFileBackup{path: path}
	if data, err := os.ReadFile(path); err == nil {
		b.data = data
		b.existed = true
	}
	return b
}

func restoreRoomcalFile(b roomcalFileBackup) {
	if b.existed {
		_ = os.WriteFile(b.path, b.data, 0600)
	} else {
		_ = os.Remove(b.path)
	}
}

func roomcalRestoreAndApply(backups ...roomcalFileBackup) {
	for _, b := range backups {
		restoreRoomcalFile(b)
	}
	_, _, _ = runRoomcal("--apply-saved")
}

func roomcalValidTarget(t string) bool {
	return t == "balanced" || t == "flat" || t == "warm" || t == "clear"
}

// roomcalCalibrate runs the room calibration flow:
// bypass DSP -> kill io.sdk (releases /dev/snd/pcmC0D1c) -> start 7-mic PDM capture
// -> play synchronized Farina sweep through AudioTrack -> deconvolve & apply 7-band EQ.
func roomcalCalibrate(target string) (string, error) {
	if !roomcalValidTarget(target) {
		return "", errors.New("unknown target")
	}
	if st, err := os.Stat(roomcalBin); err != nil || st.IsDir() {
		return "", errors.New("station-roomcal не установлен")
	}
	if st, err := os.Stat(roomcalSweepDex); err != nil || st.IsDir() {
		return "", errors.New("sweep helper не установлен: " + roomcalSweepDex)
	}

	roomcalCalibMu.Lock()
	defer roomcalCalibMu.Unlock()

	bkState := backupRoomcalFile(roomcalStatePath)
	bkMeasure := backupRoomcalFile(roomcalMeasurePath)
	restore := func() { roomcalRestoreAndApply(bkState, bkMeasure) }

	// 1. Bypass EQ so the sweep measures the raw speaker + room response.
	if out, errb, err := runRoomcal("--apply", "--enabled", "0"); err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = strings.TrimSpace(errb)
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("bypass EQ failed: %s", msg)
	}

	// 2. Release PDM capture: kill io.sdk; Android restarts it automatically
	//    (it also releases the mic for ~8s, enough for the 5.2s capture).
	_, _ = runCmd(3*time.Second, "kill -9 $(pidof com.yandex.io.sdk) 2>/dev/null || true")
	pdmFree := false
	for i := 0; i < 50; i++ {
		info := fileString(roomcalPdmInfo)
		if strings.Contains(info, "subdevices_avail: 1") {
			pdmFree = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !pdmFree {
		restore()
		return "", errors.New("PDM capture всё ещё занят: не удалось освободить микрофон (io.sdk)")
	}
	time.Sleep(120 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	capCmd := exec.CommandContext(ctx, roomcalBin, "--capture-analyze", "--target", target)
	var capOut, capErr bytes.Buffer
	capCmd.Stdout = &capOut
	capCmd.Stderr = &capErr
	if err := capCmd.Start(); err != nil {
		restore()
		return "", fmt.Errorf("запуск захвата: %w", err)
	}
	capDone := make(chan error, 1)
	go func() { capDone <- capCmd.Wait() }()

	// 3. Wait until roomcal actually owns the PDM device.
	ready := false
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case werr := <-capDone:
			msg := strings.TrimSpace(capOut.String())
			if msg == "" {
				msg = strings.TrimSpace(capErr.String())
			}
			restore()
			return "", fmt.Errorf("захват PDM не запустился: %s (%v)", msg, werr)
		default:
		}
		st := strings.TrimSpace(fileString(roomcalPdmStatus))
		if strings.HasPrefix(st, "state: RUNNING") {
			ready = true
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !ready {
		_ = capCmd.Process.Kill()
		<-capDone
		restore()
		return "", errors.New("захват PDM не запустился за 4 с")
	}

	// 4. Let capture record the quiet lead-in, then play the 4.8s sweep.
	time.Sleep(250 * time.Millisecond)
	sweepCtx, sweepCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer sweepCancel()
	sweepCmd := exec.CommandContext(sweepCtx, "/system/bin/sh", "-c",
		"env CLASSPATH="+roomcalSweepDex+" /system/bin/app_process /system/bin SweepPlayer 2>&1")
	sweepOut, sweepErr := sweepCmd.CombinedOutput()
	if sweepErr != nil || !strings.Contains(string(sweepOut), "SWEEP_PLAYED") {
		_ = capCmd.Process.Kill()
		<-capDone
		restore()
		msg := strings.TrimSpace(string(sweepOut))
		if msg == "" {
			msg = sweepErr.Error()
		}
		return "", fmt.Errorf("воспроизведение свипа не удалось: %s", msg)
	}

	// 5. Wait for capture + FFT analysis + DSP write to finish.
	var waitErr error
	select {
	case waitErr = <-capDone:
	case <-time.After(20 * time.Second):
		_ = capCmd.Process.Kill()
		waitErr = <-capDone
		restore()
		return "", errors.New("анализ замера не завершился за 20 с")
	}
	outStr := strings.TrimSpace(capOut.String())
	var parsed struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if outStr != "" {
		_ = json.Unmarshal([]byte(outStr), &parsed)
	}
	if waitErr != nil || !parsed.OK {
		restore()
		if parsed.Error != "" {
			return "", errors.New(parsed.Error)
		}
		msg := outStr
		if msg == "" {
			msg = strings.TrimSpace(capErr.String())
		}
		if msg == "" && waitErr != nil {
			msg = waitErr.Error()
		}
		if msg == "" {
			msg = "station-roomcal capture failed"
		}
		return "", errors.New(msg)
	}
	return outStr, nil
}

func runRoomcal(args ...string) (string, string, error) {
	if st, err := os.Stat(roomcalBin); err != nil || st.IsDir() {
		return "", "", errors.New("station-roomcal не установлен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, roomcalBin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return out.String(), errb.String(), errors.New("station-roomcal timeout")
	}
	return out.String(), errb.String(), err
}

func writeRoomcalJSON(w http.ResponseWriter, body string) {
	body = strings.TrimSpace(body)
	if body == "" || !json.Valid([]byte(body)) {
		jsonErr(w, http.StatusInternalServerError, "station-roomcal вернул некорректный ответ")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body + "\n"))
}

func apiRoomcal(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		out, errb, err := runRoomcal("--status")
		if strings.TrimSpace(out) == "" && err != nil {
			msg := strings.TrimSpace(errb)
			if msg == "" {
				msg = err.Error()
			}
			jsonErr(w, http.StatusInternalServerError, msg)
			return
		}
		writeRoomcalJSON(w, out)
	case http.MethodPost:
		var req struct {
			Action  string `json:"action"`
			Enabled *bool  `json:"enabled"`
			Mode    string `json:"mode"`
			Target  string `json:"target"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		args := []string{}
		switch req.Action {
		case "calibrate":
			target := req.Target
			if target == "" {
				target = "balanced"
			}
			if !roomcalValidTarget(target) {
				jsonErr(w, http.StatusBadRequest, "unknown target")
				return
			}
			out, err := roomcalCalibrate(target)
			if err != nil {
				jsonErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeRoomcalJSON(w, out)
			return
		case "reset":
			args = append(args, "--reset")
		case "apply":
			args = append(args, "--apply")
			if req.Enabled != nil {
				if *req.Enabled {
					args = append(args, "--enabled", "1")
				} else {
					args = append(args, "--enabled", "0")
				}
			}
			if req.Mode != "" {
				switch req.Mode {
				case "stock", "calibrated", "wall", "corner", "desk", "custom":
					args = append(args, "--mode", req.Mode)
				default:
					jsonErr(w, http.StatusBadRequest, "unknown mode")
					return
				}
			}
			if req.Target != "" {
				switch req.Target {
				case "balanced", "flat", "warm", "clear":
					args = append(args, "--target", req.Target)
				default:
					jsonErr(w, http.StatusBadRequest, "unknown target")
					return
				}
			}
		default:
			jsonErr(w, http.StatusBadRequest, "unknown action")
			return
		}
		out, errb, err := runRoomcal(args...)
		trimmed := strings.TrimSpace(out)
		if trimmed != "" && strings.HasPrefix(trimmed, "{") && json.Valid([]byte(trimmed)) {
			writeRoomcalJSON(w, trimmed)
			return
		}
		msg := strings.TrimSpace(errb)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		if msg == "" {
			msg = "station-roomcal failed"
		}
		jsonErr(w, http.StatusInternalServerError, msg)
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

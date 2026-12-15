package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed terminal-settings.json
var terminalSettings []byte

// terminalDir is the top directory of the portable Windows Terminal archive
// pinned in magefile.go.
const terminalDir = "terminal-1.25.3131.0"

var (
	procProcessList   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	procGetWindowLong = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowLongPtrW")
	procSetWindowLong = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowLongPtrW")
)

// openTerminal restarts a double-clicked installer in the embedded Windows
// Terminal and reports whether this process should exit. Inside an existing
// shell the installer stays where the user started it.
func openTerminal(files fs.FS) bool {
	if files == nil || os.Getenv("WT_SESSION") != "" {
		return false
	}
	var pids [2]uint32
	count, _, _ := procProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if count != 1 {
		return false
	}
	// Shortcuts and launchers may start us in a system directory, while tokens
	// belong next to the installer.
	if self, err := os.Executable(); err == nil {
		os.Chdir(filepath.Dir(self))
	}
	fmt.Println("Открываю терминал...")
	if err := startTerminal(files); err != nil {
		fmt.Println("Встроенный терминал не запустился, продолжаю здесь:", err)
		return false
	}
	return true
}

func startTerminal(files fs.FS) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "YaRTC", terminalDir)
	if !exists(filepath.Join(dir, "WindowsTerminal.exe")) {
		archive, err := fs.ReadFile(files, "terminal.zip")
		if err != nil {
			return err
		}
		if err := installTerminal(archive, dir); err != nil {
			return err
		}
	}
	// Portable mode keeps the settings here, away from the user's own terminal.
	if err := os.MkdirAll(filepath.Join(dir, "settings"), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "settings", "settings.json"), terminalSettings, 0600); err != nil {
		return err
	}

	self, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	// -in-terminal prevents a restart loop. Windows Terminal splits its command
	// line at unescaped semicolons.
	args := append([]string{"new-tab", "--title", "YaRTC", "-d", cwd, self, "-in-terminal"}, os.Args[1:]...)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], ";", `\;`)
	}
	cmd := exec.Command(filepath.Join(dir, "WindowsTerminal.exe"), args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	// The terminal runs until its window is closed; an early exit is a failure.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.After(5 * time.Second)
	shown := false
	for {
		select {
		case err := <-exited:
			if err == nil {
				err = errors.New("терминал сразу закрылся")
			}
			return err
		case <-deadline:
			return nil
		case <-time.After(100 * time.Millisecond):
		}
		if !shown && disableMaximize(uint32(cmd.Process.Pid)) {
			shown = true
			deadline = time.After(time.Second)
		}
	}
}

// disableMaximize forbids maximizing the visible window of the process and
// reports whether the window was found. The terminal has no setting for it.
func disableMaximize(pid uint32) bool {
	const (
		gwlStyle      = ^uintptr(15) // GWL_STYLE, -16
		wsMaximizeBox = 0x00010000
	)
	found := false
	callback := windows.NewCallback(func(window windows.HWND, _ uintptr) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(window, &owner)
		if owner != pid || !windows.IsWindowVisible(window) {
			return 1
		}
		style, _, _ := procGetWindowLong.Call(uintptr(window), gwlStyle)
		if style&wsMaximizeBox != 0 {
			procSetWindowLong.Call(uintptr(window), gwlStyle, style&^wsMaximizeBox)
			found = true
		}
		return 1
	})
	windows.EnumWindows(callback, nil)
	return found
}

// installTerminal unpacks the archive next to dir and renames it, so that an
// interrupted copy is never used.
func installTerminal(archive []byte, dir string) error {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "unpack-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, file := range reader.File {
		name, ok := strings.CutPrefix(file.Name, terminalDir+"/")
		if !ok || name == "" || file.FileInfo().IsDir() {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("недопустимый путь в архиве: %s", file.Name)
		}
		if err := unpackFile(file, filepath.Join(tmp, name)); err != nil {
			return err
		}
	}
	// Windows Terminal loads fonts from its own directory.
	if err := os.WriteFile(filepath.Join(tmp, "JetBrainsMono-Regular.ttf"), fontData, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, ".portable"), nil, 0600); err != nil {
		return err
	}
	os.RemoveAll(dir)
	return os.Rename(tmp, dir)
}

func unpackFile(file *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

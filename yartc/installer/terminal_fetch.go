//go:build mage

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Portable Windows Terminal (MIT). Update terminalDir in terminal_windows.go
// together with the version.
const (
	terminalVersion = "1.25.3131.0"
	terminalSHA256  = "273d6f1502eca1b5bd95c43f5d4d7ec72cc503df340102f8659717e5bead3437"
)

// windowsTerminal returns the verified archive, downloading it only once.
func windowsTerminal() ([]byte, error) {
	name := "Microsoft.WindowsTerminal_" + terminalVersion + "_x64.zip"
	path := filepath.Join(".cache", name)
	valid := func(data []byte) bool { return fmt.Sprintf("%x", sha256.Sum256(data)) == terminalSHA256 }
	if data, err := os.ReadFile(path); err == nil && valid(data) {
		return data, nil
	}

	url := "https://github.com/microsoft/terminal/releases/download/v" + terminalVersion + "/" + name
	fmt.Fprintln(os.Stderr, "Downloading", url)
	client := http.Client{Timeout: 5 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP status %s", name, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if !valid(data) {
		return nil, fmt.Errorf("download %s: SHA-256 mismatch", name)
	}
	if err := os.MkdirAll(".cache", 0755); err != nil {
		return nil, err
	}
	return data, os.WriteFile(path, data, 0644)
}

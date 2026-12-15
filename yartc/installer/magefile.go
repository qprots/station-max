//go:build mage

package main

import (
	"os"
	"path/filepath"

	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

var Default = Build

// Build makes self-contained installers for Windows and Linux. Each one embeds
// the station package and the helper programs, so it needs neither Go nor the
// repository.
func Build() error {
	if err := sh.RunV("go", "tool", "mage", "-d", filepath.Join("..", "station"), "package"); err != nil {
		return err
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	// The license of the font embedded in the Windows binary travels with it.
	if err := sh.Copy(filepath.Join("dist", "JetBrainsMono-OFL.txt"), filepath.Join("fonts", "OFL.txt")); err != nil {
		return err
	}
	defer os.RemoveAll("bundle")
	for _, target := range []struct{ os, arch, suffix string }{
		{"windows", "amd64", ".exe"},
		{"linux", "amd64", ""},
		{"linux", "arm64", ""},
	} {
		if err := build(target.os, target.arch, target.suffix); err != nil {
			return err
		}
	}
	return nil
}

func build(goos, goarch, suffix string) error {
	if err := os.RemoveAll("bundle"); err != nil {
		return err
	}
	if err := os.MkdirAll("bundle", 0755); err != nil {
		return err
	}
	const pkg = "YARTC-station.yampkg"
	if err := sh.Copy(filepath.Join("bundle", pkg), filepath.Join("..", "station", "dist", pkg)); err != nil {
		return err
	}
	if goos == "windows" {
		terminal, err := windowsTerminal()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("bundle", "terminal.zip"), terminal, 0644); err != nil {
			return err
		}
	}
	env := map[string]string{"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0"}
	compile := func(out string, args ...string) error {
		args = append([]string{"build", "-trimpath", "-ldflags=-s -w", "-o", out}, args...)
		return sh.RunWithV(env, "go", args...)
	}
	if err := compile(filepath.Join("bundle", "yartc-prepare"+suffix), "../station/cmd/yartc-prepare"); err != nil {
		return err
	}
	if err := compile(filepath.Join("bundle", "yartc-cloud"+suffix), "../phone/cmd/yartc-cloud"); err != nil {
		return err
	}
	out := filepath.Join("dist", "YARTC-installer-"+goos+"-"+goarch+suffix)
	if err := compile(out, "-tags", "bundle", "."); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

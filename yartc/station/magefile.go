//go:build mage

package main

import (
	"os"
	"path/filepath"

	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

var Default = Build

// Build cross-compiles the Mini 3 receiver for Linux ARMv7.
func Build() error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	return sh.RunWithV(map[string]string{
		"GOOS": "linux", "GOARCH": "arm", "GOARM": "7", "CGO_ENABLED": "0",
	}, "go", "build", "-tags", "station_only", "-trimpath", "-ldflags=-s -w",
		"-o", filepath.Join("dist", "yartc-station-armv7"), "./cmd/yartc-station")
}

// BuildARM64 cross-compiles the Station Max receiver for Android/Linux ARM64.
func BuildARM64() error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	return sh.RunWithV(map[string]string{
		"GOOS": "linux", "GOARCH": "arm64", "CGO_ENABLED": "0",
	}, "go", "build", "-tags", "station_only", "-trimpath", "-ldflags=-s -w",
		"-o", filepath.Join("dist", "yartc-station-arm64"), "./cmd/yartc-station")
}

// Package builds and packs the receiver with yam-publish.
func Package() error {
	if err := Build(); err != nil {
		return err
	}
	publisher, err := yamPublisher()
	if err != nil {
		return err
	}
	out := filepath.Join("dist", "YARTC-station.yampkg")
	if err := sh.RunV(publisher, "pack", "--source", "yam", "--platform", "bergamot",
		"--profiles", filepath.Join("yam", "platforms"), "--output", out); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

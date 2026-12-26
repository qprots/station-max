//go:build !windows

package main

import "io/fs"

func openTerminal(fs.FS) bool { return false }

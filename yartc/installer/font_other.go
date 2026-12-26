//go:build !windows

package main

// loadFont does nothing: Linux terminals choose their font themselves.
func loadFont() (restore func()) { return func() {} }

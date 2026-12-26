package main

import "golang.org/x/sys/windows"

// enableANSI turns on escape sequences in the classic Windows console.
func enableANSI() bool {
	var mode uint32
	if windows.GetConsoleMode(windows.Stdout, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(windows.Stdout, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

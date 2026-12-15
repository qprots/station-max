package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// JetBrains Mono 2.304, SIL Open Font License 1.1, see fonts/OFL.txt.
//
//go:embed fonts/JetBrainsMono-Regular.ttf
var fontData []byte

const fontName = "JetBrains Mono"

var (
	procAddFont    = windows.NewLazySystemDLL("gdi32.dll").NewProc("AddFontResourceW")
	procRemoveFont = windows.NewLazySystemDLL("gdi32.dll").NewProc("RemoveFontResourceW")
	procGetFont    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentConsoleFontEx")
	procSetFont    = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetCurrentConsoleFontEx")
)

// consoleFont is CONSOLE_FONT_INFOEX.
type consoleFont struct {
	size          uint32
	index         uint32
	width, height int16
	family        uint32
	weight        uint32
	face          [32]uint16
}

func getConsoleFont(console windows.Handle) (consoleFont, bool) {
	var font consoleFont
	font.size = uint32(unsafe.Sizeof(font))
	ok, _, _ := procGetFont.Call(uintptr(console), 0, uintptr(unsafe.Pointer(&font)))
	return font, ok != 0
}

func setConsoleFont(console windows.Handle, font consoleFont) bool {
	ok, _, _ := procSetFont.Call(uintptr(console), 0, uintptr(unsafe.Pointer(&font)))
	return ok != 0
}

// loadFont switches the classic console to the embedded font without
// installing it and returns a function that restores the previous one. It is
// cosmetic, so failures are ignored. Windows Terminal and other emulators
// choose their font themselves and are not affected.
func loadFont() (restore func()) {
	restore = func() {}
	name, _ := windows.UTF16PtrFromString("CONOUT$")
	console, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return restore
	}
	old, ok := getConsoleFont(console)
	if !ok {
		windows.CloseHandle(console)
		return restore
	}

	// A fixed name avoids piling up copies if Windows still holds the file when
	// the installer exits.
	path := filepath.Join(os.TempDir(), "yartc-JetBrainsMono-2.304.ttf")
	if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, fontData) {
		if err := os.WriteFile(path, fontData, 0600); err != nil {
			windows.CloseHandle(console)
			return restore
		}
	}
	file, _ := windows.UTF16PtrFromString(path)
	added, _, _ := procAddFont.Call(uintptr(unsafe.Pointer(file)))
	restore = func() {
		setConsoleFont(console, old)
		windows.CloseHandle(console)
		if added != 0 {
			procRemoveFont.Call(uintptr(unsafe.Pointer(file)))
		}
		os.Remove(path)
	}
	if added == 0 {
		return restore
	}

	font := consoleFont{size: old.size, height: max(old.height, 16), family: 54, weight: 400} // FF_MODERN, TrueType
	copy(font.face[:len(font.face)-1], windows.StringToUTF16(fontName))
	setConsoleFont(console, font)
	return restore
}

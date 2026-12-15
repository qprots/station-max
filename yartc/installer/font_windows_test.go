package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestLoadFont(t *testing.T) {
	name, _ := windows.UTF16PtrFromString("CONOUT$")
	console, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skip("no console")
	}
	defer windows.CloseHandle(console)
	before, ok := getConsoleFont(console)
	if !ok {
		t.Skip("the console does not report its font")
	}
	restore := loadFont()
	during, _ := getConsoleFont(console)
	restore()
	after, _ := getConsoleFont(console)
	t.Logf("%q -> %q -> %q", windows.UTF16ToString(before.face[:]),
		windows.UTF16ToString(during.face[:]), windows.UTF16ToString(after.face[:]))
	if after.face != before.face || after.height != before.height {
		t.Error("the previous font was not restored")
	}
}

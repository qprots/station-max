package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

type fakeRemote struct {
	out   string
	calls int
}

func (f *fakeRemote) Run(context.Context, string) (string, error)  { f.calls++; return f.out, nil }
func (f *fakeRemote) Upload(context.Context, string, string) error { return nil }
func (f *fakeRemote) Close() error                                 { return nil }

func TestPair(t *testing.T) {
	const link = "yartc://pair?url=https%3A%2F%2F10.0.0.2%3A8789&pin=ab&code=CD"
	station := &fakeRemote{out: "code: CD\n\nuri: " + link + "\n\nexpires: 120s\n"}
	var screen bytes.Buffer
	in := &installer{remote: station, ui: newPrompter(strings.NewReader("2\n1\n"), &screen)}
	if err := in.pair(context.Background()); err != nil {
		t.Fatal(err)
	}
	if station.calls != 2 || strings.Count(screen.String(), link) != 2 {
		t.Fatalf("calls %d, screen %q", station.calls, screen.String())
	}
	station.out = "garbage"
	if in.pair(context.Background()) == nil {
		t.Fatal("missing link must be an error")
	}
}

// TestPairStation asks a real station for a link. It needs YARTC_TEST_ADB and
// YARTC_TEST_STATION and never prints the link.
func TestPairStation(t *testing.T) {
	adb, serial := os.Getenv("YARTC_TEST_ADB"), os.Getenv("YARTC_TEST_STATION")
	if adb == "" || serial == "" {
		t.Skip("no station configured")
	}
	var screen bytes.Buffer
	in := &installer{
		remote: &adbRemote{adb: adb, serial: serial},
		ui:     newPrompter(strings.NewReader("1\n"), &screen),
	}
	if err := in.pair(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen.String(), "yartc://pair?url=https") {
		t.Fatal("no link on the screen")
	}
}

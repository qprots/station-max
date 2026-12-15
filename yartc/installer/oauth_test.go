package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStationOAuthClient(t *testing.T) {
	const good = "0123456789abcdef0123456789abcdef"
	nested := `{"label":"Мини 3","oauth_client":{"client_id":"` + good + `","client_secret":"` + good + `"},"sip":{"token":"LEAKTOKEN"}}`
	cases := []struct {
		name, out string
		want      bool
	}{
		{"nested", nested, true},
		{"flat", `{"client_id":"` + good + `","client_secret":"` + good + `"}`, true},
		{"none", "", false},
		{"garbage", "not json", false},
		{"short id", `{"client_id":"abc","client_secret":"` + good + `"}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			in := &installer{private: dir, remote: &fakeRemote{out: c.out}}
			path, err := in.stationOAuthClient(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if (path != "") != c.want {
				t.Fatalf("path %q, want written=%v", path, c.want)
			}
			if c.want {
				blob, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if s := string(blob); !strings.Contains(s, good) || strings.Contains(s, "LEAKTOKEN") {
					t.Fatalf("written file leaks or lacks the client: %s", s)
				}
			}
		})
	}
	// No station connected yet: never a crash, never a file.
	in := &installer{private: t.TempDir()}
	if path, err := in.stationOAuthClient(context.Background()); err != nil || path != "" {
		t.Fatalf("got %q, %v", path, err)
	}
}

func TestFindOAuthClient(t *testing.T) {
	root := t.TempDir()
	dist := filepath.Join(root, "installer", "dist")
	for _, dir := range []string{filepath.Join(root, "private"), filepath.Join(dist, "private")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got := findOAuthClient(dist); got != "" {
		t.Fatalf("found %q in empty directories", got)
	}
	for _, want := range []string{filepath.Join(root, "private", "oauth-client.json"), filepath.Join(dist, "private", "oauth-client.json")} {
		if err := os.WriteFile(want, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := findOAuthClient(dist); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

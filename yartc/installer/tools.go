package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// tools says where the station package and the two helper programs come from:
// the repository (built with Go) or the files embedded in a release binary.
type tools struct {
	dir     string   // working directory of the helpers
	pkg     string   // YARTC-station.yampkg
	prepare []string // yartc-prepare command line
	cloud   []string // yartc-cloud command line
	bundled bool
}

// findTools returns the tools and a function that removes extracted files.
func findTools(files fs.FS) (tools, func(), error) {
	cwd, err := os.Getwd()
	if err != nil {
		return tools{}, nil, err
	}
	if files != nil {
		return extractTools(files, cwd)
	}
	root, err := findRepo(cwd)
	if err != nil {
		return tools{}, nil, err
	}
	if _, err := exec.LookPath("go"); err != nil {
		return tools{}, nil, errors.New("не найден go: установите Go 1.27.3+ и добавьте его в PATH")
	}
	return tools{
		dir:     root,
		pkg:     filepath.Join(root, "station", "dist", packageFile),
		prepare: []string{"go", "run", "./station/cmd/yartc-prepare"},
		cloud:   []string{"go", "run", "./phone/cmd/yartc-cloud"},
	}, func() {}, nil
}

func extractTools(files fs.FS, cwd string) (tools, func(), error) {
	tmp, err := os.MkdirTemp("", "yartc-installer-*")
	if err != nil {
		return tools{}, nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	t := tools{
		dir:     cwd,
		pkg:     filepath.Join(tmp, packageFile),
		prepare: []string{filepath.Join(tmp, "yartc-prepare"+suffix)},
		cloud:   []string{filepath.Join(tmp, "yartc-cloud"+suffix)},
		bundled: true,
	}
	for _, path := range []string{t.pkg, t.prepare[0], t.cloud[0]} {
		data, err := fs.ReadFile(files, filepath.Base(path))
		if err == nil {
			err = os.WriteFile(path, data, 0700)
		}
		if err != nil {
			cleanup()
			return tools{}, nil, err
		}
	}
	return t, cleanup, nil
}

func findRepo(dir string) (string, error) {
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(data)), "module yartc") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("запустите установщик из каталога репозитория YaRTC")
		}
		dir = parent
	}
}

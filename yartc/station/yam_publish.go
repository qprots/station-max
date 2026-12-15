//go:build mage

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const yamRelease = "yam-v0.2.5"

var yamPublishAssets = map[string]struct{ target, sha256 string }{
	"darwin/arm64":  {"aarch64-apple-darwin", "b5976e827f9672ba8663d6268676448bb97d170ecefeea419b6e46a9714cc5f0"},
	"linux/amd64":   {"x86_64-unknown-linux-musl", "bca3ae9cd1624dd83bc9a2aa2c20d63ae910cc5cbfc79c8d6cbc54e607fb903b"},
	"linux/arm64":   {"aarch64-unknown-linux-musl", "902368a791228d601953e4d5407adad059aee8b4f5583fbcab98a7fad2956ec7"},
	"linux/arm":     {"armv7-unknown-linux-musleabihf", "bae38558e0eb8ca26edaaacdc0ce932a12b5887f7ef4925a40e41a3123556e5f"},
	"windows/amd64": {"x86_64-pc-windows-msvc.exe", "e06a88ad4dd874ef26142fc56b6b9cb1456d11bef820f46d71a8aabd8175eb46"},
}

func yamPublisher() (string, error) {
	if publisher := os.Getenv("YAM_PUBLISH"); publisher != "" {
		return publisher, nil
	}

	host := runtime.GOOS + "/" + runtime.GOARCH
	asset, ok := yamPublishAssets[host]
	if !ok {
		return "", fmt.Errorf("%s has no yam-publish binary for %s; set YAM_PUBLISH", yamRelease, host)
	}
	name := "yam-publish-" + asset.target
	path, err := filepath.Abs(filepath.Join("dist", "tools", yamRelease, name))
	if err != nil {
		return "", err
	}
	if validYAMPublisher(path, asset.sha256) {
		return path, nil
	}

	url := "https://github.com/nyakokitsu/yam/releases/download/" + yamRelease + "/" + name
	fmt.Fprintln(os.Stderr, "Downloading", url)
	if err := downloadYAMPublisher(url, path, asset.sha256); err != nil {
		return "", fmt.Errorf("download %s: %w", name, err)
	}
	return path, nil
}

func validYAMPublisher(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && fmt.Sprintf("%x", h.Sum(nil)) == want && f.Chmod(0755) == nil
}

func downloadYAMPublisher(url, path, want string) error {
	client := http.Client{Timeout: 2 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP status %s", res.Status)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "yam-publish-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()

	h := sha256.New()
	const limit = 64 << 20
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, limit))
	if err != nil {
		return err
	}
	if n == limit {
		return fmt.Errorf("binary exceeds download limit")
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != want {
		return fmt.Errorf("SHA-256 mismatch")
	}
	if err := f.Chmod(0755); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

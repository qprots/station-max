//go:build mage

package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

var Default = Build

const (
	zxingURL    = "https://repo1.maven.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar"
	zxingSHA256 = "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82"
)

// Build creates a debug-signed Android arm64 APK.
func Build() error {
	sdk, err := resolveAndroidSDK()
	if err != nil {
		return err
	}
	kotlin, err := resolveKotlinHome()
	if err != nil {
		return err
	}
	zxing, err := resolveZXingJar()
	if err != nil {
		return err
	}
	private := os.Getenv("YARTC_SIGNING_DIR")
	if private == "" {
		private = filepath.Join("..", "..", "private", "signing")
	}
	out := os.Getenv("YARTC_APK")
	if out == "" {
		out = filepath.Join("dist", "YARTC-android-arm64.apk")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(private, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "yartc-android-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	tools, err := resolveBuildTools(sdk)
	if err != nil {
		return err
	}
	platform := filepath.Join(sdk, "platforms", "android-34", "android.jar")
	if _, err := os.Stat(platform); err != nil {
		return fmt.Errorf("missing Android SDK platform android-34 at %s", platform)
	}
	java, keytool := resolveJavaTools()
	core := filepath.Join(work, "libyartc.so")
	if err := sh.RunWithV(map[string]string{
		"GOOS": "android", "GOARCH": "arm64", "CGO_ENABLED": "0",
	}, "go", "build", "-trimpath", "-ldflags=-checklinkname=0 -s -w", "-o", core, "../cmd/yartc"); err != nil {
		return err
	}
	classes, dex := filepath.Join(work, "classes"), filepath.Join(work, "dex")
	for _, dir := range []string{classes, dex} {
		if err := os.Mkdir(dir, 0755); err != nil {
			return err
		}
	}
	stdlib := filepath.Join(kotlin, "lib", "kotlin-stdlib.jar")
	annotations := filepath.Join(kotlin, "lib", "annotations-13.0.jar")
	args := []string{"-cp", filepath.Join(kotlin, "lib") + string(os.PathSeparator) + "*",
		"org.jetbrains.kotlin.cli.jvm.K2JVMCompiler", "-no-stdlib", "-no-reflect", "-classpath",
		strings.Join([]string{platform, stdlib, zxing}, string(os.PathListSeparator)),
		"-jvm-target", "1.8", "-Xlambdas=class", "-Xsam-conversions=class", "-d", classes}
	if err := walkFiles("src", ".kt", func(path string) error {
		args = append(args, path)
		return nil
	}); err != nil {
		return err
	}
	if err := sh.RunV(java, args...); err != nil {
		return err
	}
	classjar := filepath.Join(work, "classes.jar")
	if err := writeZIP(classjar, func(w *zip.Writer) error {
		return walkFiles(classes, ".class", func(path string) error {
			name, err := filepath.Rel(classes, path)
			if err != nil {
				return err
			}
			return addFile(w, filepath.ToSlash(name), path, zip.Deflate)
		})
	}); err != nil {
		return err
	}
	if err := sh.RunV(java, "-Xmx768m", "-cp", filepath.Join(tools, "lib", "d8.jar"), "com.android.tools.r8.R8",
		"--release", "--min-api", "29", "--lib", platform, "--pg-conf", "r8.pro", "--output", dex,
		classjar, stdlib, annotations, zxing); err != nil {
		return err
	}

	aapt := filepath.Join(tools, executable("aapt2"))
	resClean := filepath.Join(work, "res")
	if err := copyCleanDir("res", resClean); err != nil {
		return err
	}
	resources := filepath.Join(work, "resources.zip")
	if err := sh.RunV(aapt, "compile", "--dir", resClean, "-o", resources); err != nil {
		return err
	}
	manifest := filepath.Join(work, "manifest.apk")
	if err := sh.RunV(aapt, "link", "-I", platform, "--manifest", "AndroidManifest.xml",
		"--min-sdk-version", "29", "--target-sdk-version", "34", "-o", manifest, resources); err != nil {
		return err
	}
	unsigned := filepath.Join(work, "unsigned.apk")
	if err := assembleAPK(unsigned, manifest, dex, core); err != nil {
		return err
	}
	aligned := filepath.Join(work, "aligned.apk")
	if err := sh.RunV(filepath.Join(tools, executable("zipalign")), "-f", "-p", "4", unsigned, aligned); err != nil {
		return err
	}
	key := filepath.Join(private, "android-debug.keystore")
	if _, err := os.Stat(key); errors.Is(err, os.ErrNotExist) {
		if err := sh.RunV(keytool, "-genkeypair", "-keystore", key, "-storepass", "android", "-keypass", "android",
			"-alias", "androiddebugkey", "-dname", "CN=YARTC Debug", "-validity", "3650", "-keyalg", "RSA", "-keysize", "2048"); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	signer := filepath.Join(tools, "lib", "apksigner.jar")
	if err := sh.RunV(java, "-jar", signer, "sign", "--ks", key, "--ks-pass", "pass:android",
		"--key-pass", "pass:android", "--out", out, aligned); err != nil {
		return err
	}
	if err := sh.RunV(java, "-jar", signer, "verify", "--verbose", out); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

func resolveAndroidSDK() (string, error) {
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if v := os.Getenv(env); v != "" {
			return v, nil
		}
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, "Library", "Android", "sdk"),
		filepath.Join(home, "Android", "Sdk"),
		"/opt/android-sdk",
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("set ANDROID_HOME or ANDROID_SDK_ROOT")
}

func resolveKotlinHome() (string, error) {
	if v := os.Getenv("KOTLIN_HOME"); v != "" {
		return v, nil
	}
	candidates := []string{
		"/Applications/Android Studio.app/Contents/plugins/Kotlin/kotlinc",
		"/usr/local/opt/kotlin/libexec",
		"/opt/homebrew/opt/kotlin/libexec",
		"/opt/kotlinc",
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "lib", "kotlin-stdlib.jar")); err == nil {
			return c, nil
		}
	}
	return "", errors.New("set KOTLIN_HOME")
}

func resolveJavaTools() (string, string) {
	java, keytool := executable("java"), executable("keytool")
	home := os.Getenv("JAVA_HOME")
	if home == "" {
		if _, err := os.Stat("/Applications/Android Studio.app/Contents/jbr/Contents/Home/bin/java"); err == nil {
			home = "/Applications/Android Studio.app/Contents/jbr/Contents/Home"
		}
	}
	if home != "" {
		java = filepath.Join(home, "bin", java)
		keytool = filepath.Join(home, "bin", keytool)
	}
	return java, keytool
}

func resolveBuildTools(sdk string) (string, error) {
	preferred := filepath.Join(sdk, "build-tools", "34.0.0")
	if _, err := os.Stat(filepath.Join(preferred, "lib", "d8.jar")); err == nil {
		return preferred, nil
	}
	entries, err := os.ReadDir(filepath.Join(sdk, "build-tools"))
	if err != nil {
		return "", fmt.Errorf("read build-tools: %w", err)
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(sdk, "build-tools", e.Name(), "lib", "d8.jar")); err == nil {
				versions = append(versions, e.Name())
			}
		}
	}
	if len(versions) == 0 {
		return "", errors.New("no Android build-tools with d8.jar found")
	}
	sort.Slice(versions, func(i, j int) bool {
		return compareDotted(versions[i], versions[j]) < 0
	})
	return filepath.Join(sdk, "build-tools", versions[len(versions)-1]), nil
}

func compareDotted(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func resolveZXingJar() (string, error) {
	if v := os.Getenv("ZXING_JAR"); v != "" {
		return v, nil
	}
	cached, err := filepath.Abs(filepath.Join("dist", "tools", "core-3.5.3.jar"))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(cached); err == nil {
		return cached, nil
	}
	if err := os.MkdirAll(filepath.Dir(cached), 0755); err != nil {
		return "", err
	}
	fmt.Fprintln(os.Stderr, "Downloading", zxingURL)
	client := http.Client{Timeout: 60 * time.Second}
	res, err := client.Get(zxingURL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download zxing core: HTTP %s", res.Status)
	}
	tmp := cached + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, 16<<20))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		return "", errors.Join(copyErr, closeErr)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if zxingSHA256 != "" && got != zxingSHA256 {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("zxing SHA-256 mismatch: got %s", got)
	}
	if err := os.Rename(tmp, cached); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return cached, nil
}

func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func walkFiles(root, ext string, add func(string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), "._") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && filepath.Ext(path) == ext {
			return add(path)
		}
		return nil
	})
}

func copyCleanDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), "._") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
}

func writeZIP(path string, populate func(*zip.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	return errors.Join(populate(w), w.Close(), f.Close())
}

func addFile(w *zip.Writer, name, path string, method uint16) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return addEntry(w, name, f, method)
}

func addEntry(w *zip.Writer, name string, src io.Reader, method uint16) error {
	entry, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, src)
	return err
}

func assembleAPK(out, manifest, dex, core string) error {
	src, err := zip.OpenReader(manifest)
	if err != nil {
		return fmt.Errorf("open linked APK: %w", err)
	}
	defer src.Close()
	return writeZIP(out, func(w *zip.Writer) error {
		for _, entry := range src.File {
			if err := w.Copy(entry); err != nil {
				return err
			}
		}
		if err := walkFiles(dex, ".dex", func(path string) error {
			return addFile(w, filepath.Base(path), path, zip.Deflate)
		}); err != nil {
			return err
		}
		return addFile(w, "lib/arm64-v8a/libyartc.so", core, zip.Store)
	})
}

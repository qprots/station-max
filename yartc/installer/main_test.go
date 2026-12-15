package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestUSBDevicesSkipStation(t *testing.T) {
	out := "* daemon started successfully\r\nList of devices attached\r\n" +
		"192.168.1.10:5555\tdevice\r\nadb-X1._adb-tls-connect._tcp\tdevice\r\nR5CT\tunauthorized\r\n\r\n"
	got := usbDevices(parseDevices(out))
	if len(got) != 1 || got[0] != (adbDevice{"R5CT", "unauthorized"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestSplitStatus(t *testing.T) {
	out, code, err := splitStatus("hello\r\n__YARTC_RC=7\r\n")
	if err != nil || out != "hello\n" || code != 7 {
		t.Fatalf("got %q %d %v", out, code, err)
	}
	if _, _, err := splitStatus("connection lost"); err == nil {
		t.Fatal("missing marker must be an error")
	}
}

func TestPrompter(t *testing.T) {
	p := newPrompter(strings.NewReader("\n\"C:\\a b\\key\"\n9\n2\nмм\nда\n"), io.Discard)
	if got, _ := p.ask("q", "def"); got != "def" {
		t.Fatal(got)
	}
	if got, _ := p.ask("q", ""); got != `C:\a b\key` {
		t.Fatal(got)
	}
	if got, _ := p.choose("q", "a", "b"); got != 1 {
		t.Fatal(got)
	}
	if ok, _ := p.confirm("q"); !ok {
		t.Fatal("want yes")
	}
	if _, err := p.ask("q", "def"); err == nil {
		t.Fatal("EOF must not select the default")
	}
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// serveSSH accepts exec requests: "fail" exits with 3, "cat" stores its stdin.
func serveSSH(t *testing.T, hostKey ssh.Signer, client ssh.PublicKey, uploaded chan<- string) string {
	t.Helper()
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if string(key.Marshal()) != string(client.Marshal()) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, nil
	}}
	config.AddHostKey(hostKey)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				_, channels, requests, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for newChannel := range channels {
					channel, reqs, err := newChannel.Accept()
					if err != nil {
						return
					}
					go func() {
						for req := range reqs {
							var payload struct{ Command string }
							ssh.Unmarshal(req.Payload, &payload)
							req.Reply(true, nil)
							status := uint32(0)
							switch {
							case payload.Command == "fail":
								io.WriteString(channel, "boom")
								status = 3
							case strings.HasPrefix(payload.Command, "cat > "):
								data, _ := io.ReadAll(channel)
								uploaded <- payload.Command + "|" + string(data)
							default:
								io.WriteString(channel, "ok")
							}
							channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
							channel.Close()
						}
					}()
				}
			}()
		}
	}()
	return listener.Addr().String()
}

func TestSSHRemote(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	key, hostKey := newSigner(t), newSigner(t)
	uploaded := make(chan string, 1)
	address := serveSSH(t, hostKey, key.PublicKey(), uploaded)

	private := t.TempDir()
	dial := func(answers string) (remote, error) {
		in := &installer{private: private, ui: newPrompter(strings.NewReader(answers), io.Discard)}
		callback, err := in.hostKeyCallback()
		if err != nil {
			t.Fatal(err)
		}
		return dialSSH(ctx, address, &ssh.ClientConfig{
			User: "root", Auth: []ssh.AuthMethod{ssh.PublicKeys(key)}, HostKeyCallback: callback,
		})
	}
	if _, err := dial("нет\n"); err == nil {
		t.Fatal("rejected host key must fail")
	}
	if r, err := dial("да\n"); err != nil {
		t.Fatal(err)
	} else {
		r.Close()
	}
	// The key is remembered now, so no answer is needed.
	r, err := dial("")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	if out, err := r.Run(ctx, "true"); err != nil || out != "ok" {
		t.Fatalf("got %q %v", out, err)
	}
	if _, err := r.Run(ctx, "fail"); err == nil || !strings.Contains(err.Error(), "кодом 3: boom") {
		t.Fatalf("got %v", err)
	}
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, []byte("data\x00\r\n"), 0600)
	if err := r.Upload(ctx, file, "/data/f"); err != nil {
		t.Fatal(err)
	}
	if got := <-uploaded; got != "cat > '/data/f'|data\x00\r\n" {
		t.Fatalf("got %q", got)
	}
}

func TestCloudFromFile(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	private, dir := t.TempDir(), t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("{}"), 0600)
	good := filepath.Join(root, "internal", "cloudsdk", "default_template.json")
	// Missing and invalid files return to the menu instead of aborting.
	answers := "2\n" + filepath.Join(dir, "none") + "\n2\n" + bad + "\n2\n\"" + good + "\"\n"
	in := &installer{tools: tools{dir: root, cloud: []string{"go", "run", "./phone/cmd/yartc-cloud"}}, private: private, ui: newPrompter(strings.NewReader(answers), io.Discard)}
	if err := in.phoneCloud(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(private, "cloud.json")) {
		t.Fatal("cloud.json not written")
	}
}

func TestMenuKeys(t *testing.T) {
	for keys, want := range map[string]int{
		"\r": 0, "\x1b[B\r": 1, "\x1bOB\x1b[B\r": 2, "\x1b[A\r": 2, "\x1b[B\x1b[A\r": 0, "3\r": 2, "9x\r": 0,
	} {
		p := newPrompter(strings.NewReader(keys), io.Discard)
		if got, err := p.menu([]string{"a", "b", "c"}); err != nil || got != want {
			t.Errorf("%q: got %d %v, want %d", keys, got, err, want)
		}
	}
	p := newPrompter(strings.NewReader("\x03"), io.Discard)
	if _, err := p.menu([]string{"a"}); err != errInterrupted {
		t.Fatalf("got %v", err)
	}
}

func TestExtractTools(t *testing.T) {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	files := fstest.MapFS{packageFile: {Data: []byte("pkg")}, "yartc-prepare" + suffix: {Data: []byte("p")}}
	if _, _, err := findTools(files); err == nil {
		t.Fatal("incomplete bundle must fail")
	}
	files["yartc-cloud"+suffix] = &fstest.MapFile{Data: []byte("c")}
	got, cleanup, err := findTools(files)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(got.pkg); string(data) != "pkg" || !got.bundled {
		t.Fatalf("got %q %+v", data, got)
	}
	cleanup()
	if exists(got.pkg) {
		t.Fatal("extracted files were not removed")
	}
}

// Command installer interactively builds YaRTC and installs it on a Yandex
// Station from scratch, over ADB or SSH.
//
//	go run ./installer [-adb path/to/adb] [-station ip:port]
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)

const (
	yamRun     = "/data/yam/bin/yam-run"
	stationBin = "/data/yam/bin/yartc-station"
	dataDir    = "/data/yam/var/local.yartc-station"
	// The station has a read-only root, so /private from the README cannot be
	// created there. This directory holds tokens and is removed afterwards.
	stageDir    = "/data/yartc-install"
	packageFile = "YARTC-station.yampkg"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// The first Ctrl+C lets the installer clean up, the second one kills it.
	go func() { <-ctx.Done(); stop() }()

	adb := flag.String("adb", "", "путь к adb (по умолчанию ищется в PATH и Android SDK)")
	station := flag.String("station", "", "IP:порт станции для ADB, предлагается по умолчанию")
	inTerminal := flag.Bool("in-terminal", false, "не открывать встроенный терминал Windows")
	flag.Parse()
	if !*inTerminal && openTerminal(bundle()) {
		return
	}

	ui := newTerminal(ctx)
	restoreFont := func() {}
	if ui.tty && os.Getenv("WT_SESSION") == "" {
		restoreFont = loadFont()
	}
	if *inTerminal && ui.tty {
		// The embedded terminal has no title bar and so no close button.
		ui.println(ui.paint(dim, "Ctrl+C — выход, окно перетаскивается за верхний край"))
	}
	err := run(ctx, ui, *adb, *station)
	if err != nil {
		fmt.Fprintln(os.Stderr, "\n"+ui.paint(red, "ОШИБКА: "+err.Error()))
	}
	// A double-clicked release binary owns its window, which closes on exit.
	if ui.tty && bundle() != nil && ctx.Err() == nil && !errors.Is(err, errInterrupted) {
		ui.ask("Enter — закрыть", "")
	}
	restoreFont()
	if err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, ui *prompter, adb, station string) error {
	tools, cleanup, err := findTools(bundle())
	if err != nil {
		return err
	}
	defer cleanup()
	in := &installer{
		tools:   tools,
		private: filepath.Join(tools.dir, "private"),
		adbPath: adb,
		station: station,
		ui:      ui,
	}
	ui.println(ui.paint(cyan, "YaRTC") + ui.paint(bold, " — установка на Яндекс Станцию"))
	ui.println(ui.paint(dim, "Файлы с токенами: "+in.private))

	type step struct {
		title string
		run   func(context.Context) error
	}
	// The station is connected before configuration so that a previous
	// Alice-call install on it can supply the OAuth client automatically.
	steps := []step{
		{"Cloud-профиль с телефона", in.phoneCloud},
		{"Подключение к станции", in.connect},
		{"Конфигурация станции и вход в Яндекс", in.configure},
		{"Установка на станцию", in.deploy},
	}
	if !tools.bundled {
		steps = append([]step{{"Сборка пакета", in.build}}, steps...)
	}
	defer func() {
		if in.remote != nil {
			in.remote.Close()
		}
	}()
	for i, step := range steps {
		ui.step(i+1, len(steps), step.title)
		if err := step.run(ctx); err != nil {
			if ctx.Err() != nil {
				return errInterrupted
			}
			return fmt.Errorf("%s: %w", step.title, err)
		}
	}
	return nil
}

type installer struct {
	tools            tools
	private, station string
	adbPath          string // from the command line
	adb              string // resolved by needADB
	ui               *prompter
	remote           remote
}

// ---------------------------------------------------------------------------
// Local tools

// needADB finds adb on first use: with SSH and a ready cloud.json it is not
// needed at all.
func (in *installer) needADB() error {
	if in.adb != "" {
		return nil
	}
	if in.adbPath != "" {
		found, err := exec.LookPath(in.adbPath)
		in.adb = found
		return err
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	candidates := []string{"adb"}
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if sdk := os.Getenv(env); sdk != "" {
			candidates = append(candidates, filepath.Join(sdk, "platform-tools", name))
		}
	}
	for _, candidate := range candidates {
		if found, err := exec.LookPath(candidate); err == nil {
			in.adb = found
			return nil
		}
	}
	for {
		answer, err := in.ui.askRequired("adb не найден. Путь к adb", "")
		if err != nil {
			return err
		}
		if found, err := exec.LookPath(answer); err == nil {
			in.adb = found
			return nil
		}
		in.ui.warn("Файл не найден или не запускается.")
	}
}

// helper prepares one of the helper programs to run with args.
func (in *installer) helper(ctx context.Context, base []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, base[0], append(base[1:len(base):len(base)], args...)...)
	cmd.Dir = in.tools.dir
	return cmd
}

func (in *installer) adbOutput(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, in.adb, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("adb %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// ---------------------------------------------------------------------------
// Build and configuration

func (in *installer) build(ctx context.Context) error {
	return in.ui.task("сборка пакета станции", func() error {
		out, err := in.helper(ctx, []string{"go"}, "tool", "mage", "-d", "station", "package").CombinedOutput()
		if err != nil {
			return fmt.Errorf("mage: %w\n%s", err, strings.TrimSpace(string(out)))
		}
		return nil
	})
}

// configure creates dashboard-setup.json and exit.json around the profile that
// phoneCloud has saved.
func (in *installer) configure(ctx context.Context) error {
	args := []string{"-quiet", "-require-sip", "-out", in.private, "-cloud", filepath.Join(in.private, "cloud.json")}
	if exists(filepath.Join(in.private, "dashboard-setup.json")) || exists(filepath.Join(in.private, "exit.json")) {
		choice, err := in.ui.choose("В каталоге private уже есть конфигурация станции:",
			"Создать заново (потребуется вход в Яндекс)", "Использовать существующую")
		if err != nil {
			return err
		}
		if choice == 1 {
			if !exists(filepath.Join(in.private, "dashboard-setup.json")) || !exists(filepath.Join(in.private, "exit.json")) {
				return errors.New("нужны оба файла: dashboard-setup.json и exit.json; создайте конфигурацию заново")
			}
			if !usesBuiltinClient(filepath.Join(in.private, "dashboard-setup.json")) {
				return nil
			}
			in.ui.warn("Эта конфигурация создана со встроенным OAuth-клиентом, сервер звонков её не примет. Создаём заново.")
		}
		args = append(args, "-force")
	}
	// The call server rejects the built-in client. Prefer a local file, then
	// one the station already carries, and only then ask the user.
	client := findOAuthClient(in.tools.dir)
	if client == "" {
		found, err := in.stationOAuthClient(ctx)
		if err != nil {
			return err
		}
		if found != "" {
			client = found
			in.ui.detail("OAuth-клиент взят с самой станции (из прежней установки).")
		}
	}
	if client == "" {
		in.ui.warn("OAuth-клиент не найден ни в private, ни на станции.")
		in.ui.warn("Положите в private файл oauth-client.json, dashboard.json или quark.cfg.")
		for {
			path, err := in.ui.askRequired("Путь к oauth-client.json / dashboard.json / quark.cfg", "")
			if err != nil {
				return err
			}
			if abs, e := filepath.Abs(path); e == nil && exists(abs) {
				client = abs
				break
			}
			in.ui.warn("Файл не найден.")
		}
	}
	args = append(args, "-oauth-client", client)
	in.ui.info("Сейчас появится ссылка и QR-код: войдите аккаунтом владельца станции.")
	cmd := in.helper(ctx, in.tools.prepare, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("yartc-prepare: %w", err)
	}
	return nil
}

// findOAuthClient looks in private next to the installer and in the directories
// above it: a binary started from installer/dist finds the one of the checkout.
func findOAuthClient(dir string) string {
	for range 4 {
		for _, name := range []string{"oauth-client.json", "quark.cfg"} {
			if path := filepath.Join(dir, "private", name); exists(path) {
				return path
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func usesBuiltinClient(setup string) bool {
	data, err := os.ReadFile(setup)
	return err == nil && bytes.Contains(data, []byte("c0ebe342af7d48fbbbfcf2d2eedb8f9e"))
}

var tokenValue = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

// stationOAuthClient reuses a non-built-in OAuth client that a previous
// Alice-call or YaRTC install left on the station, so a fresh user needs no
// file of their own. It writes the client to private and returns its path, or
// "" when the station carries none. The secret is never shown on screen.
func (in *installer) stationOAuthClient(ctx context.Context) (string, error) {
	if in.remote == nil {
		return "", nil
	}
	const script = `for f in /data/yam/var/local.*/dashboard.json; do
 [ -f "$f" ] || continue
 grep -q c0ebe342af7d48fbbbfcf2d2eedb8f9e "$f" && continue
 grep -q '"client_id"' "$f" || continue
 cat "$f"; exit 0
done`
	out, err := in.remote.Run(ctx, script)
	if err != nil {
		return "", nil // a failed scan is not fatal: fall back to asking
	}
	raw := []byte(strings.TrimSpace(out))
	if len(raw) == 0 || len(raw) > 131072 {
		return "", nil
	}
	type creds struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	var doc struct {
		creds
		OAuthClient *creds `json:"oauth_client"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", nil
	}
	c := doc.creds
	if doc.OAuthClient != nil && doc.OAuthClient.ClientID != "" {
		c = *doc.OAuthClient
	}
	if !tokenValue.MatchString(c.ClientID) || !tokenValue.MatchString(c.ClientSecret) {
		return "", nil
	}
	if err := os.MkdirAll(in.private, 0700); err != nil {
		return "", err
	}
	blob, err := json.Marshal(creds{c.ClientID, c.ClientSecret})
	if err != nil {
		return "", err
	}
	path := filepath.Join(in.private, "oauth-client.json")
	if err := os.WriteFile(path, blob, 0600); err != nil {
		return "", err
	}
	return path, nil
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ---------------------------------------------------------------------------
// Cloud.json from the phone

type adbDevice struct{ serial, state string }

func parseDevices(output string) []adbDevice {
	var devices []adbDevice
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "List of") {
			continue
		}
		devices = append(devices, adbDevice{fields[0], fields[1]})
	}
	return devices
}

// usbDevices drops network devices: the station itself is usually one of them.
func usbDevices(devices []adbDevice) []adbDevice {
	var usb []adbDevice
	for _, d := range devices {
		if !strings.Contains(d.serial, ":") && !strings.Contains(d.serial, "._adb") {
			usb = append(usb, d)
		}
	}
	return usb
}

// phoneCloud writes private/cloud.json from the phone or from a file that the
// user already has.
func (in *installer) phoneCloud(ctx context.Context) error {
	out := filepath.Join(in.private, "cloud.json")
	options := []string{"Подключить телефон с приложением YaRTC по ADB", "Указать готовый файл cloud.json"}
	if exists(out) {
		options = append(options, "Использовать уже полученный private/cloud.json")
	}
	for {
		choice, err := in.ui.choose("Откуда взять cloud.json?", options...)
		if err != nil {
			return err
		}
		done := false
		switch choice {
		case 0:
			done, err = in.cloudFromPhone(ctx, out)
		case 1:
			done, err = in.cloudFromFile(ctx, out)
		default:
			done, err = in.parseCloud(ctx, out, out), nil
		}
		if err != nil || done {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// cloudFromPhone reports false if the user wants to pick another source.
func (in *installer) cloudFromPhone(ctx context.Context, out string) (bool, error) {
	if err := in.needADB(); err != nil {
		return false, err
	}
	in.ui.info("Подключите телефон по USB, включите отладку по USB и разрешите её на экране.")
	serial, err := in.waitPhone(ctx)
	if err != nil {
		return false, err
	}
	in.ui.info("телефон: %s", serial)

	// Pull into a temporary file: on failure yartc-cloud writes its built-in
	// template, which must not replace a real profile received earlier.
	tmp := out + ".new"
	defer os.Remove(tmp)
	var text []byte
	err = in.ui.task("получение cloud.json", func() error {
		var err error
		text, err = in.helper(ctx, in.tools.cloud, "pull",
			"--adb", in.adb, "--serial", serial, "--out", tmp, "--timeout", "60s").CombinedOutput()
		if err != nil {
			return fmt.Errorf("yartc-cloud pull: %w: %s", err, strings.TrimSpace(string(text)))
		}
		return nil
	})
	if err != nil {
		return false, err
	} // yartc-cloud reports success even if it found nothing on the phone.
	if strings.Contains(string(text), "built-in template") {
		in.ui.warn("Телефон не отдал cloud.json. Откройте на нём приложение YaRTC, войдите в аккаунт и повторите.")
		return false, nil
	}
	if err := os.Rename(tmp, out); err != nil {
		return false, err
	}
	in.ui.detail(strings.ReplaceAll(strings.TrimSpace(string(text)), tmp, out))
	return true, nil
}

func (in *installer) cloudFromFile(ctx context.Context, out string) (bool, error) {
	path, err := in.ui.askRequired("Путь к cloud.json", "")
	if err != nil {
		return false, err
	}
	if path, err = filepath.Abs(path); err != nil || !exists(path) {
		in.ui.warn("Файл не найден.")
		return false, nil
	}
	return in.parseCloud(ctx, path, out), nil
}

// parseCloud validates the profile with yartc-cloud and saves it to out.
func (in *installer) parseCloud(ctx context.Context, path, out string) bool {
	var text []byte
	err := in.ui.task("проверка cloud.json", func() error {
		var err error
		text, err = in.helper(ctx, in.tools.cloud, "parse", "--out", out, path).CombinedOutput()
		return err
	})
	if err != nil {
		in.ui.warn("Файл не подходит: %s", strings.TrimSpace(string(text)))
	}
	return err == nil
}
func (in *installer) waitPhone(ctx context.Context) (string, error) {
	const waiting = "жду телефон по USB (Ctrl+C — отмена)"
	spin := in.ui.spin(waiting)
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			spin.clear()
		}
	}
	defer stop()
	for {
		out, err := in.adbOutput(ctx, "devices")
		if err != nil {
			return "", err
		}
		var ready []string
		status := waiting
		for _, d := range usbDevices(parseDevices(out)) {
			switch d.state {
			case "device":
				ready = append(ready, d.serial)
			case "unauthorized":
				status = "телефон " + d.serial + " не авторизован: подтвердите отладку на его экране"
			default:
				status = "телефон " + d.serial + " в состоянии " + d.state
			}
		}
		if len(ready) == 1 {
			return ready[0], nil
		}
		if len(ready) > 1 {
			stop()
			choice, err := in.ui.choose("Найдено несколько устройств:", ready...)
			if err != nil {
				return "", err
			}
			return ready[choice], nil
		}
		spin.set(status)

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// ---------------------------------------------------------------------------
// Connection to the station

// remote is a root shell on the station.
type remote interface {
	// Run returns the combined output; a non-zero exit status is an error.
	Run(ctx context.Context, command string) (string, error)
	Upload(ctx context.Context, local, remotePath string) error
	Close() error
}

func (in *installer) connect(ctx context.Context) error {
	choice, err := in.ui.choose("Как подключиться к станции?", "ADB", "SSH (по ключу)")
	if err != nil {
		return err
	}
	if choice == 0 {
		in.remote, err = in.connectADB(ctx)
	} else {
		in.remote, err = in.connectSSH(ctx)
	}
	if err != nil {
		return err
	}
	uid, err := in.remote.Run(ctx, "id -u")
	if err != nil {
		return err
	}
	if strings.TrimSpace(uid) != "0" {
		return fmt.Errorf("нужен root на станции, получен uid %s", strings.TrimSpace(uid))
	}
	if _, err := in.remote.Run(ctx, "[ -x "+yamRun+" ]"); err != nil {
		return fmt.Errorf("на станции не найден %s: сначала установите YAM (%w)", yamRun, err)
	}
	in.ui.info("подключено, root есть, YAM найден")
	return nil
}

func (in *installer) connectADB(ctx context.Context) (remote, error) {
	if err := in.needADB(); err != nil {
		return nil, err
	}
	for {
		address, err := in.ui.ask("IP:порт станции", in.station)
		if err != nil {
			return nil, err
		}
		if host, port, err := net.SplitHostPort(address); err != nil || host == "" || !validPort(port) {
			in.ui.warn("Нужен формат IP:порт, например 192.168.1.10:5555.")
			continue
		}
		// adb connect exits with 0 even on failure, so check the device state.
		err = in.ui.task("подключение к "+address, func() error {
			out, err := in.adbOutput(ctx, "connect", address)
			if err != nil {
				return err
			}
			if _, err = in.adbOutput(ctx, "-s", address, "get-state"); err != nil {
				return errors.New(strings.TrimSpace(out))
			}
			return nil
		})
		if err == nil {
			return &adbRemote{adb: in.adb, serial: address}, nil
		}
		in.ui.warn("Не удалось подключиться: %v", err)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
}

func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n < 65536
}

type adbRemote struct{ adb, serial string }

var rcPattern = regexp.MustCompile(`(?s)^(.*)__YARTC_RC=(\d+)\s*$`)

// splitStatus separates the output from the status marker appended by Run.
func splitStatus(raw string) (string, int, error) {
	match := rcPattern.FindStringSubmatch(strings.ReplaceAll(raw, "\r", ""))
	if match == nil {
		return raw, 0, errors.New("связь прервалась: станция не вернула код завершения")
	}
	code, err := strconv.Atoi(match[2])
	return match[1], code, err
}

// Run appends the exit status to the output, because adbd on the station does
// not support the shell v2 protocol and "adb shell" always exits with 0.
func (a *adbRemote) Run(ctx context.Context, command string) (string, error) {
	raw, err := exec.CommandContext(ctx, a.adb, "-s", a.serial, "shell",
		"( "+command+"\n); echo __YARTC_RC=$?").CombinedOutput()
	if err != nil {
		return string(raw), fmt.Errorf("adb shell: %w: %s", err, strings.TrimSpace(string(raw)))
	}
	out, code, err := splitStatus(string(raw))
	if err != nil {
		return out, err
	}
	if code != 0 {
		return out, commandError(code, out)
	}
	return out, nil
}

func (a *adbRemote) Upload(ctx context.Context, local, remotePath string) error {
	out, err := exec.CommandContext(ctx, a.adb, "-s", a.serial, "push", local, remotePath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("adb push: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (a *adbRemote) Close() error { return nil }

func commandError(code int, output string) error {
	output = strings.TrimSpace(output)
	if output == "" {
		return fmt.Errorf("команда на станции завершилась с кодом %d", code)
	}
	return fmt.Errorf("команда на станции завершилась с кодом %d: %s", code, output)
}

func (in *installer) connectSSH(ctx context.Context) (remote, error) {
	defaultHost := ""
	if host, _, err := net.SplitHostPort(in.station); err == nil {
		defaultHost = host
	}
	host, err := in.ui.askRequired("IP станции", defaultHost)
	if err != nil {
		return nil, err
	}
	port, err := in.ui.ask("Порт SSH", "22")
	if err != nil {
		return nil, err
	}
	if !validPort(port) {
		return nil, fmt.Errorf("неверный порт %q", port)
	}
	user, err := in.ui.ask("Пользователь", "root")
	if err != nil {
		return nil, err
	}
	keyPath, err := in.ui.askRequired("Путь к приватному SSH-ключу", "")
	if err != nil {
		return nil, err
	}
	signer, err := in.loadKey(keyPath)
	if err != nil {
		return nil, err
	}
	hostKey, err := in.hostKeyCallback()
	if err != nil {
		return nil, err
	}
	return dialSSH(ctx, net.JoinHostPort(host, port), &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKey,
	})
}

func (in *installer) loadKey(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("SSH-ключ: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		fmt.Print("Пароль от ключа: ")
		passphrase, readErr := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if readErr != nil {
			return nil, fmt.Errorf("не удалось прочитать пароль: %w", readErr)
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, passphrase)
	}
	if err != nil {
		return nil, fmt.Errorf("SSH-ключ: %w", err)
	}
	return signer, nil
}

// hostKeyCallback asks once about an unknown station key and remembers it. A
// changed key is always an error.
func (in *installer) hostKeyCallback() (ssh.HostKeyCallback, error) {
	if err := os.MkdirAll(in.private, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(in.private, "known_hosts")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		return nil, err
	}
	file.Close()
	known, err := knownhosts.New(path)
	if err != nil {
		return nil, err
	}
	return func(host string, addr net.Addr, key ssh.PublicKey) error {
		err := known(host, addr, key)
		var keyErr *knownhosts.KeyError
		if !errors.As(err, &keyErr) {
			return err
		}
		if len(keyErr.Want) > 0 {
			return fmt.Errorf("ключ хоста %s изменился; если это ожидаемо, удалите его строку из %s", host, path)
		}
		ok, err := in.ui.confirm(fmt.Sprintf("Новый хост %s, ключ %s %s. Доверять?", host, key.Type(), ssh.FingerprintSHA256(key)))
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("ключ хоста отклонён")
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = fmt.Fprintln(file, knownhosts.Line([]string{knownhosts.Normalize(host)}, key))
		return err
	}, nil
}

type sshRemote struct{ client *ssh.Client }

func dialSSH(ctx context.Context, address string, config *ssh.ClientConfig) (remote, error) {
	conn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	sshConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("ssh %s: %w", address, err)
	}
	return &sshRemote{ssh.NewClient(sshConn, channels, requests)}, nil
}

func (s *sshRemote) exec(ctx context.Context, command string, stdin io.Reader) (string, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("ssh: %w", err)
	}
	defer session.Close()
	stop := context.AfterFunc(ctx, func() { session.Close() })
	defer stop()
	session.Stdin = stdin
	raw, err := session.CombinedOutput(command)
	if ctx.Err() != nil {
		return string(raw), ctx.Err()
	}
	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return string(raw), commandError(exit.ExitStatus(), string(raw))
	}
	return string(raw), err
}

func (s *sshRemote) Run(ctx context.Context, command string) (string, error) {
	return s.exec(ctx, command, nil)
}

// Upload streams through "cat": dropbear on the station has no SFTP server.
func (s *sshRemote) Upload(ctx context.Context, local, remotePath string) error {
	file, err := os.Open(local)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = s.exec(ctx, "cat > '"+remotePath+"'", file)
	return err
}

func (s *sshRemote) Close() error { return s.client.Close() }

// ---------------------------------------------------------------------------
// Deployment

type command struct {
	title, script string
}

// detectScript prints every trace of a previous YaRTC installation. Files are
// matched by exact YaRTC names so that other YAM packages are never touched.
const detectScript = `for f in ` + dataDir + ` /data/yam/pkgs/local/yartc-station /data/yam/share/local.yartc-station \
 /data/yam/bin/yartc-station /data/yam/bin/yartc-station-core /etc/init.d/S99yartc \
 /data/private/dashboard-setup.json /data/private/exit.json /data/YARTC-station*.yampkg /data/local/YARTC-station*.yampkg; do
 if [ -e "$f" ] || [ -L "$f" ]; then echo "$f"; fi
done
iptables -w -S OUTPUT 2>/dev/null | grep -e '--comment yartc-station-' | sed 's/^/iptables /'
exit 0`

// cleanCommands removes what detectScript reports.
var cleanCommands = []command{
	{"остановка службы", `if [ -x ` + stationBin + ` ]; then ` + stationBin + ` disable; fi
pids() { for p in /proc/[0-9]*; do case "$(readlink "$p/exe" 2>/dev/null)" in */yartc-station/*/bin/yartc-station-core*) echo "${p#/proc/}";; esac; done; }
for p in $(pids); do kill "$p"; done
n=0; while [ -n "$(pids)" ] && [ "$n" -lt 10 ]; do sleep 1; n=$((n+1)); done
[ -z "$(pids)" ]`},
	{"удаление правил iptables", `iptables -w -S OUTPUT | grep -e '--comment yartc-station-' | sed 's/^-A/-D/' | while read -r rule; do iptables -w $rule || exit 1; done`},
	{"удаление пакета YAM", `if ` + yamRun + ` list | grep -q '^local/yartc-station[[:space:]]'; then ` + yamRun + ` remove local/yartc-station; fi`},
	{"удаление автозапуска", `f=/etc/init.d/S99yartc
[ -e "$f" ] || exit 0
grep -q yartc-owned-init "$f" || { echo "$f создан не YaRTC"; exit 1; }
if awk '$2=="/" && $4 ~ /(^|,)ro(,|$)/ {f=1} END {exit !f}' /proc/mounts; then mount -o remount,rw / || exit 1; trap 'mount -o remount,ro /' EXIT; fi
rm -f "$f"`},
	{"удаление данных и старых файлов", `rm -rf ` + dataDir + ` /data/yam/pkgs/local/yartc-station /data/yam/share/local.yartc-station
rm -f /data/yam/bin/yartc-station /data/yam/bin/yartc-station-core
rm -f /data/private/dashboard-setup.json /data/private/exit.json /data/YARTC-station*.yampkg /data/local/YARTC-station*.yampkg
rmdir /data/private 2>/dev/null
exit 0`},
}

var installCommands = []command{
	{"установка пакета", "cd " + stageDir + " && " + yamRun + " install --yes " + packageFile},
	{"первичная настройка", stationBin + " setup " + stageDir + "/dashboard-setup.json " + stageDir + "/exit.json"},
	{"импорт cloud.json", stationBin + " cloud " + stageDir + "/cloud.json"},
	{"включение службы", stationBin + " enable"},
}

func (in *installer) runAll(ctx context.Context, commands []command) error {
	for _, c := range commands {
		out := ""
		err := in.ui.task(c.title, func() error {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			var err error
			out, err = in.remote.Run(ctx, c.script)
			return err
		})
		if err != nil {
			return fmt.Errorf("%s: %w", c.title, err)
		}
		if out = strings.TrimSpace(out); out != "" {
			in.ui.detail(out)
		}
	}
	return nil
}
func (in *installer) deploy(ctx context.Context) (err error) {
	found, err := in.remote.Run(ctx, detectScript)
	if err != nil {
		return err
	}
	found = strings.TrimSpace(found)

	// The directory holds account tokens: remove it even after a failure.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if _, rmErr := in.remote.Run(cleanup, "rm -rf "+stageDir); rmErr != nil {
			in.ui.warn("Удалите со станции вручную %s, там токены: %v", stageDir, rmErr)
		}
	}()
	// Upload before wiping, so a broken link leaves the old installation intact.
	if err := in.uploadAll(ctx); err != nil {
		return err
	}
	if found != "" {
		in.ui.warn("На станции уже есть YaRTC:")
		in.ui.detail(found)
		ok, err := in.ui.confirm("Безвозвратно удалить всё это (настройки, пароль, сертификат) и установить с нуля?")
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("отменено, станция не изменена")
		}
		if err := in.runAll(ctx, cleanCommands); err != nil {
			return fmt.Errorf("очистка: %w", err)
		}
		left, err := in.remote.Run(ctx, detectScript)
		if err != nil {
			return err
		}
		if left = strings.TrimSpace(left); left != "" {
			return fmt.Errorf("очистка не завершена, осталось:\n%s", left)
		}
		in.ui.info("станция очищена")
	}
	if err := in.runAll(ctx, installCommands); err != nil {
		return err
	}
	status, err := in.waitRunning(ctx)
	if err != nil {
		return err
	}
	in.ui.detail(status)
	if !registered(status) {
		logs, _ := in.remote.Run(ctx, stationBin+" logs 10")
		in.ui.detail(strings.TrimSpace(logs))
		// 403 is about the address: the server sends it even for a garbage token.
		if strings.Contains(logs, "registration status 403") {
			return errors.New("станция установлена, но сервер звонков Яндекса сейчас отклоняет внешний IP вашей сети (403). Аккаунт и OAuth-клиент ни при чём, переустановка не поможет. Блокировка может быть временной: служба повторит вход сама, либо смените внешний IP (перезагрузка роутера, другая сеть)")
		}
		if strings.Contains(logs, "registration status 401") {
			return errors.New("служба запущена, но Яндекс не принял токен: запустите установку заново и войдите ещё раз")
		}
		return errors.New("служба запущена, но не подключилась к серверу звонков Яндекса")
	}
	in.ui.println("\n" + in.ui.paint(green, "Готово, служба YaRTC работает."))
	// The installation itself is complete, so a pairing problem is not fatal.
	if err := in.pair(ctx); err != nil {
		if errors.Is(err, errInterrupted) || ctx.Err() != nil {
			return errInterrupted
		}
		in.ui.warn("Ссылка не получена: %v", err)
		in.ui.println("Получить её позже: " + stationBin + " pair")
	}
	in.stationCommands()
	return nil
}

// stationCommands lists the handy yartc-station subcommands with the exact
// prefix for how we connected, so the user can manage the station afterwards.
func (in *installer) stationCommands() {
	in.ui.println("\n" + in.ui.paint(bold, "Управление станцией."))
	if a, ok := in.remote.(*adbRemote); ok {
		in.ui.println("Команды выполняйте через adb shell:")
		in.ui.println("  " + a.adb + " -s " + a.serial + " shell \"" + stationBin + " <команда>\"")
	} else {
		in.ui.println("На станции под root: " + stationBin + " <команда>")
	}
	for _, c := range [][2]string{
		{"status", "состояние службы и VPN"},
		{"pair", "ссылка для подключения телефона"},
		{"logs 50", "последние строки журнала"},
		{"vpn on|off", "включить или выключить VPN"},
		{"outbound direct", "выход в интернет напрямую (или socks5|http <host:port>)"},
		{"password <новый>", "сменить пароль панели (https://<станция>:8789/)"},
		{"restart", "перезапустить службу"},
	} {
		in.ui.println("  " + in.ui.paint(cyan, c[0]) + " — " + c[1])
	}
}

func (in *installer) uploadAll(ctx context.Context) error {
	if _, err := in.remote.Run(ctx, "rm -rf "+stageDir+" && mkdir -p "+stageDir+" && chmod 700 "+stageDir); err != nil {
		return err
	}
	for _, local := range []string{
		in.tools.pkg,
		filepath.Join(in.private, "dashboard-setup.json"),
		filepath.Join(in.private, "exit.json"),
		filepath.Join(in.private, "cloud.json"),
	} {
		name := filepath.Base(local)
		target := stageDir + "/" + name
		data, err := os.ReadFile(local)
		if err != nil {
			return err
		}
		err = in.ui.task("загрузка "+name, func() error {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			return in.remote.Upload(ctx, local, target)
		})
		if err != nil {
			return fmt.Errorf("загрузка %s: %w", name, err)
		}
		sum := sha256.Sum256(data)
		out, err := in.remote.Run(ctx, "chmod 600 "+target+" && sha256sum "+target)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(strings.TrimSpace(out), hex.EncodeToString(sum[:])) {
			return fmt.Errorf("файл %s повреждён при передаче", name)
		}
	}
	return nil
}

// registered reports whether the receiver has signed in to the call server.
func registered(status string) bool {
	for _, phase := range []string{"(waiting)", "(calling)", "(connected)"} {
		if strings.Contains(status, phase) {
			return true
		}
	}
	return false
}

// waitRunning requires the service to stay up for several checks in a row: the
// manager restarts a crashing process, so one good answer proves little.
func (in *installer) waitRunning(ctx context.Context) (status string, err error) {
	spin := in.ui.spin("ожидание запуска службы")
	defer func() { spin.finish(err) }()
	const needed = 4
	good, last := 0, ""
	for attempt := 0; attempt < 20; attempt++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(3 * time.Second):
		}
		out, err := in.remote.Run(ctx, stationBin+" status")
		last = strings.TrimSpace(out)
		if err == nil && strings.Contains(out, "service: running") {
			// A receiver that has not signed in yet gets more time.
			if good++; good >= needed && (registered(out) || good >= 3*needed) {
				return last, nil
			}
		} else {
			good = 0
		}
	}
	logs, _ := in.remote.Run(ctx, "cat "+dataDir+"/manager.log; "+stationBin+" logs 30")
	return "", fmt.Errorf("служба не запустилась\n%s\nЖурналы:\n%s", last, strings.TrimSpace(logs))
}

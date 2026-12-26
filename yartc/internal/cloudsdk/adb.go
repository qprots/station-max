package cloudsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const (
	AppPackage      = "cc.schizoware.alicertc"
	BridgeReceiver  = AppPackage + "/.CloudBridgeReceiver"
	ActionExport    = AppPackage + ".EXPORT_CLOUD"
	ActionImport    = AppPackage + ".IMPORT_CLOUD"
	RemoteExport    = "files/cloud.json"
	RemoteIncoming  = "files/incoming.cloud.json"
	ExternalCloud   = "/sdcard/Android/data/" + AppPackage + "/files/cloud.json"
)

// Runner executes an adb command and returns stdout.
type Runner func(ctx context.Context, stdin []byte, args ...string) ([]byte, error)

// ADBClient transfers and parses cloud.json between the phone and PC over adb.
type ADBClient struct {
	ADB    string
	Serial string
	Run    Runner
}

func (c *ADBClient) run(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	full := make([]string, 0, len(args)+2)
	if c.Serial != "" {
		full = append(full, "-s", c.Serial)
	}
	full = append(full, args...)
	if c.Run != nil {
		return c.Run(ctx, stdin, full...)
	}
	bin := c.ADB
	if bin == "" {
		bin = "adb"
	}
	cmd := exec.CommandContext(ctx, bin, full...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return nil, fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, msg)
		}
		return nil, fmt.Errorf("adb %s: %w", strings.Join(args, " "), err)
	}
	return out.Bytes(), nil
}

// PullCloud triggers the YARTC Android app to extract/stage cloud.json and pulls it over ADB.
// Falls back to common sdcard locations and rooted Yandex app directories.
func (c *ADBClient) PullCloud(ctx context.Context) (CloudConfig, string, error) {
	// Ask the Android app to refresh files/cloud.json from its vault or device sources.
	_, _ = c.run(ctx, nil, "shell", "am", "broadcast", "-a", ActionExport, "-n", BridgeReceiver)

	sources := []struct {
		name string
		args []string
	}{
		{"app:" + RemoteExport, []string{"exec-out", "run-as", AppPackage, "cat", RemoteExport}},
		{"sdcard:" + ExternalCloud, []string{"exec-out", "cat", ExternalCloud}},
		{"sdcard:/sdcard/Download/cloud.json", []string{"exec-out", "cat", "/sdcard/Download/cloud.json"}},
		{"sdcard:/sdcard/cloud.json", []string{"exec-out", "cat", "/sdcard/cloud.json"}},
	}
	for _, src := range sources {
		data, err := c.run(ctx, nil, src.args...)
		if err != nil || len(data) == 0 {
			continue
		}
		if cfg, err := ParseAuto(data); err == nil {
			return cfg, src.name, nil
		}
	}

	// Root fallback: look for cloud.json inside Yandex app directories.
	findCmd := `su -c 'for d in /data/data/ru.yandex.searchplugin /data/data/com.yandex.iot /data/data/com.yandex.aliceapp; do [ -d "$d" ] && find "$d" -maxdepth 4 -type f -name "cloud.json" 2>/dev/null; done'`
	if out, err := c.run(ctx, nil, "shell", findCmd); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			p := strings.TrimSpace(line)
			if p == "" || strings.ContainsAny(p, "'\"`$;|&") {
				continue
			}
			data, err := c.run(ctx, nil, "exec-out", "su", "-c", "cat '"+p+"'")
			if err != nil || len(data) == 0 {
				continue
			}
			if cfg, err := ParseAuto(data); err == nil {
				return cfg, "root:" + p, nil
			}
		}
	}

	return CloudConfig{}, "", errors.New("valid cloud.json not found on device")
}

// PushCloud validates cfg and sends it into the YARTC Android app over ADB.
func (c *ADBClient) PushCloud(ctx context.Context, cfg CloudConfig) error {
	if err := Validate(cfg); err != nil {
		return err
	}
	data, err := json.Marshal(Normalize(cfg))
	if err != nil {
		return err
	}
	if _, err := c.run(ctx, data, "shell", "run-as", AppPackage, "sh", "-c", "cat > "+RemoteIncoming); err != nil {
		return err
	}
	_, err = c.run(ctx, nil, "shell", "am", "broadcast", "-a", ActionImport, "-n", BridgeReceiver)
	return err
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"yartc/internal/callapp"
	"yartc/internal/proxy"
	"yartc/station/dashboard"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "STATION_ERROR", e)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("data", "", "private writable station data directory")
	setup := flag.String("setup", "", "initialize from private dashboard JSON")
	renew := flag.Bool("renew-cert", false, "replace local TLS certificate; service must be stopped")
	uid := flag.Int("drop-uid", 0, "drop root before listening")
	flag.Parse()
	if *dir == "" {
		return fmt.Errorf("--data is required")
	}
	if args := flag.Args(); len(args) > 0 && args[0] == "ctl" {
		return runCLI(*dir, args[1:])
	}
	if *renew {
		return dashboard.RenewCertificate(*dir)
	}
	if *setup != "" {
		b, e := os.ReadFile(*setup)
		if e != nil || len(b) > 131072 {
			return fmt.Errorf("setup unavailable")
		}
		var c dashboard.Config
		if json.Unmarshal(b, &c) != nil {
			return fmt.Errorf("invalid setup")
		}
		_, e = dashboard.Setup(*dir, c)
		if e != nil {
			return e
		}
		fmt.Println("Initialized. Initial password:", filepath.Join(*dir, "admin-password.txt"))
		return nil
	}
	if *uid != 0 {
		if e := callapp.DropPrivileges(*uid); e != nil {
			return e
		}
	}
	server, e := dashboard.New(*dir)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	fmt.Println("STATION_API_READY")
	return server.Serve(ctx)
}

func runCLI(dir string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ctl status|vpn|outbound|label|pair|cloud|password")
	}
	switch args[0] {
	case "status":
		if resp, err := dashboard.ControlRequest(dir, "GET", "/ctl/status", nil); err == nil {
			ob, _ := resp["outbound"].(map[string]any)
			mode := "direct"
			addr := ""
			if ob != nil {
				if m, ok := ob["mode"].(string); ok && m != "" {
					mode = m
				}
				if a, ok := ob["address"].(string); ok {
					addr = a
				}
			}
			fmt.Printf("service: running\n")
			fmt.Printf("label: %v\n", resp["label"])
			fmt.Printf("vpn: %v (%v)\n", boolWord(resp["enabled"]), resp["phase"])
			if addr != "" {
				fmt.Printf("outbound: %s %s\n", mode, addr)
			} else {
				fmt.Printf("outbound: %s\n", mode)
			}
			fmt.Printf("listen: %v\n", resp["listen"])
			fmt.Printf("fingerprint: %v\n", resp["fingerprint"])
			fmt.Printf("uptime: %vs\n", resp["uptime_seconds"])
			return nil
		}
		cfg, err := dashboard.OfflineStatus(dir)
		if err != nil {
			return err
		}
		mode := cfg.Outbound.Mode
		if mode == "" {
			mode = "direct"
		}
		fmt.Printf("service: stopped\n")
		fmt.Printf("label: %s\n", cfg.Label)
		fmt.Printf("vpn: %s\n", boolWord(cfg.Enabled))
		if cfg.Outbound.Address != "" {
			fmt.Printf("outbound: %s %s\n", mode, cfg.Outbound.Address)
		} else {
			fmt.Printf("outbound: %s\n", mode)
		}
		return nil

	case "vpn":
		if len(args) != 2 || (args[1] != "on" && args[1] != "off") {
			return fmt.Errorf("usage: vpn on|off")
		}
		enabled := args[1] == "on"
		if _, err := dashboard.ControlRequest(dir, "POST", "/ctl/settings", map[string]any{"enabled": enabled}); err == nil {
			fmt.Printf("vpn: %s\n", args[1])
			return nil
		}
		if err := dashboard.OfflineConfigUpdate(dir, func(c *dashboard.Config) error {
			c.Enabled = enabled
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("vpn: %s (saved offline)\n", args[1])
		return nil

	case "label":
		if len(args) < 2 {
			return fmt.Errorf("usage: label <name>")
		}
		name := strings.TrimSpace(strings.Join(args[1:], " "))
		if name == "" || len(name) > 80 {
			return fmt.Errorf("label must be 1..80 characters")
		}
		if _, err := dashboard.ControlRequest(dir, "POST", "/ctl/settings", map[string]any{"label": name}); err == nil {
			fmt.Printf("label: %s\n", name)
			return nil
		}
		if err := dashboard.OfflineConfigUpdate(dir, func(c *dashboard.Config) error {
			c.Label = name
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("label: %s (saved offline)\n", name)
		return nil

	case "outbound":
		if len(args) < 2 {
			return fmt.Errorf("usage: outbound direct | outbound socks5|http <host:port> [user] [password]")
		}
		ob := proxy.ExitConfig{Mode: args[1]}
		if ob.Mode != "direct" {
			if len(args) < 3 {
				return fmt.Errorf("usage: outbound %s <host:port> [user] [password]", ob.Mode)
			}
			ob.Address = args[2]
			if len(args) >= 4 {
				ob.Username = args[3]
			}
			if len(args) >= 5 {
				ob.Password = args[4]
			}
		}
		if err := ob.Validate(); err != nil {
			return err
		}
		if _, err := dashboard.ControlRequest(dir, "POST", "/ctl/settings", map[string]any{"outbound": ob}); err == nil {
			fmt.Printf("outbound: %s %s\n", ob.Mode, ob.Address)
			return nil
		}
		if err := dashboard.OfflineConfigUpdate(dir, func(c *dashboard.Config) error {
			c.Outbound = ob
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("outbound: %s %s (saved offline)\n", ob.Mode, ob.Address)
		return nil

	case "pair":
		host := ""
		if len(args) >= 2 {
			host = args[1]
		}
		resp, err := dashboard.ControlRequest(dir, "POST", "/ctl/pair", map[string]any{"host": host})
		if err != nil {
			return fmt.Errorf("station service must be running to generate a pair code: %w", err)
		}
		fmt.Printf("code: %v\n", resp["code"])
		fmt.Printf("uri: %v\n", resp["uri"])
		fmt.Printf("fingerprint: %v\n", resp["fingerprint"])
		fmt.Printf("expires: %vs\n", resp["expires_seconds"])
		return nil

	case "cloud":
		if len(args) != 2 {
			return fmt.Errorf("usage: cloud <path/to/cloud.json>")
		}
		raw, err := os.ReadFile(args[1])
		if err != nil || len(raw) > 524288 {
			return fmt.Errorf("cannot read cloud.json")
		}
		var parsed map[string]json.RawMessage
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return fmt.Errorf("invalid cloud.json")
		}
		payload := json.RawMessage(raw)
		if inner, ok := parsed["cloud"]; ok && len(inner) > 0 {
			payload = inner
		}
		if _, err := dashboard.ControlRequest(dir, "POST", "/ctl/cloud", map[string]any{"cloud": payload}); err == nil {
			fmt.Println("cloud.json imported")
			return nil
		}
		if err := dashboard.OfflineSetCloud(dir, payload); err != nil {
			return err
		}
		fmt.Println("cloud.json imported (saved offline)")
		return nil

	case "password":
		if len(args) != 2 {
			return fmt.Errorf("usage: password <new-password>")
		}
		if _, err := dashboard.ControlRequest(dir, "POST", "/ctl/password", map[string]any{"password": args[1]}); err == nil {
			fmt.Println("password updated")
			return nil
		}
		if err := dashboard.OfflineSetPassword(dir, args[1]); err != nil {
			return err
		}
		fmt.Println("password updated (saved offline)")
		return nil

	default:
		return fmt.Errorf("unknown command %q; expected status|vpn|outbound|label|pair|cloud|password", args[0])
	}
}

func boolWord(v any) string {
	if b, ok := v.(bool); ok && b {
		return "on"
	}
	return "off"
}

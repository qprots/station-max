package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"yartc/internal/cloudsdk"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "yartc-cloud:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "pull":
		return runPull(ctx, args[1:])
	case "push":
		return runPush(ctx, args[1:])
	case "parse":
		return runParse(args[1:])
	case "template", "init":
		return runTemplate(args[1:])
	default:
		return usage()
	}
}

func usage() error {
	return errors.New("usage: yartc-cloud <pull|push|parse|template> [flags]")
}

func runTemplate(args []string) error {
	fs := flag.NewFlagSet("template", flag.ContinueOnError)
	out := fs.String("out", "cloud.json", "output file path or - for stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := cloudsdk.DefaultTemplate()
	if err := writeOutput(*out, cfg); err != nil {
		return err
	}
	if *out != "-" {
		fmt.Printf("saved %s (from built-in template)\n", *out)
	}
	return nil
}

func runPull(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	adb := fs.String("adb", "adb", "path to adb binary")
	serial := fs.String("serial", "", "adb device serial")
	out := fs.String("out", "cloud.json", "output file path or - for stdout")
	timeout := fs.Duration("timeout", 30*time.Second, "adb operation timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	client := &cloudsdk.ADBClient{ADB: *adb, Serial: *serial}
	cfg, source, err := client.PullCloud(ctx)
	if err != nil {
		cfg = cloudsdk.DefaultTemplate()
		source = "built-in template"
	}
	if err := writeOutput(*out, cfg); err != nil {
		return err
	}
	if *out != "-" {
		fmt.Printf("saved %s (from %s)\n", *out, source)
	}
	return nil
}

func runPush(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	adb := fs.String("adb", "adb", "path to adb binary")
	serial := fs.String("serial", "", "adb device serial")
	timeout := fs.Duration("timeout", 30*time.Second, "adb operation timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: yartc-cloud push [--serial ID] <cloud.json>")
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	cfg, err := cloudsdk.ParseAuto(data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	client := &cloudsdk.ADBClient{ADB: *adb, Serial: *serial}
	if err := client.PushCloud(ctx, cfg); err != nil {
		return err
	}
	fmt.Println("pushed cloud.json to", cloudsdk.AppPackage)
	return nil
}

func runParse(args []string) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	out := fs.String("out", "cloud.json", "output file path or - for stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: yartc-cloud parse [--out cloud.json] <input>")
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	cfg, err := cloudsdk.ParseAuto(data)
	if err != nil {
		return err
	}
	if err := writeOutput(*out, cfg); err != nil {
		return err
	}
	if *out != "-" {
		fmt.Printf("wrote %s\n", *out)
	}
	return nil
}

func writeOutput(out string, cfg cloudsdk.CloudConfig) error {
	if out == "-" {
		b, err := json.MarshalIndent(cloudsdk.Normalize(cfg), "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Println(string(b))
		return err
	}
	return cloudsdk.Save(out, cfg)
}

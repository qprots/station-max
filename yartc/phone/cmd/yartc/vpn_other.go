//go:build !android

package main

import (
	"context"
	"errors"
)

func runVPN(context.Context, string, []string) error { return errors.New("VPN requires Android") }

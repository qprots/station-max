//go:build !linux

package callapp

import "errors"

func DropPrivileges(int) error { return errors.New("dedicated exit UID is supported on Linux only") }

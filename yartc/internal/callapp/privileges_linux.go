//go:build linux

package callapp

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const androidInetGID = 3003

func isAndroidRuntime() bool {
	if _, err := os.Stat("/system/build.prop"); err == nil {
		return true
	}
	if _, err := os.Stat("/system/bin/app_process"); err == nil {
		return true
	}
	return false
}

func privilegeDropGroups() []int {
	if isAndroidRuntime() {
		// Android kernels compiled with CONFIG_ANDROID_PARANOID_NETWORK require
		// supplementary group AID_INET (3003) to create AF_INET/AF_INET6 sockets.
		return []int{androidInetGID}
	}
	return []int{}
}

func DropPrivileges(uid int) error {
	if uid < 10000 || uid > 2147483646 || os.Geteuid() != 0 {
		return errors.New("invalid dedicated exit UID")
	}
	groups := privilegeDropGroups()
	if unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != nil || syscall.Setgroups(groups) != nil || syscall.Setgid(uid) != nil || syscall.Setuid(uid) != nil || os.Geteuid() != uid {
		return errors.New("cannot drop exit privileges")
	}
	return nil
}

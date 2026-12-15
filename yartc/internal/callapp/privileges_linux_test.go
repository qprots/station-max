//go:build linux

package callapp

import (
	"reflect"
	"testing"
)

func TestParseDNSServers(t *testing.T) {
	got := parseDNSServers(" 77.88.8.8 , invalid, 1.1.1.1, fe80::1%wlan0 ")
	want := []string{"77.88.8.8", "1.1.1.1", "fe80::1%wlan0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDNSServers() = %#v, want %#v", got, want)
	}
}

func TestDropPrivilegesRejectsInvalidUID(t *testing.T) {
	for _, uid := range []int{0, 1, 9999, 2147483647} {
		if err := DropPrivileges(uid); err == nil {
			t.Fatalf("DropPrivileges(%d) succeeded, want error", uid)
		}
	}
}

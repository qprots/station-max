package callsip

import (
	"bufio"
	"strings"
	"testing"
)

func TestStatusDetail(t *testing.T) {
	raw := strings.Join([]string{
		"SIP/2.0 500 Server Internal Error",
		"Via: SIP/2.0/TLS 10.0.0.1:12345;branch=z9hG4bK1",
		"Call-ID: abc",
		"CSeq: 1 INVITE",
		"Reason: SIP;cause=500;text=\"no terminal\"",
		"Warning: 399 alicesbc \"routing failed\"",
		"X-Error: terminal_mismatch",
		"Content-Length: 11",
		"",
		"bad routing",
	}, "\r\n")
	msg, err := readMessage(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if msg.Status != 500 || msg.Phrase != "Server Internal Error" {
		t.Fatalf("got status=%d phrase=%q", msg.Status, msg.Phrase)
	}
	got := msg.StatusDetail()
	for _, want := range []string{
		"500 Server Internal Error",
		`reason=SIP;cause=500;text="no terminal"`,
		`warning=399 alicesbc "routing failed"`,
		"x-error=terminal_mismatch",
		"body=bad routing",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("StatusDetail()=%q missing %q", got, want)
		}
	}
}

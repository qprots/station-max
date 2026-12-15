package dashboard

import (
	"errors"
	"testing"
	"time"
)

func TestNextDelay(t *testing.T) {
	rejected := errors.New("SIP registration status 403 Forbidden")
	delay := retryDelay
	for _, want := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		if delay = nextDelay(delay, rejected); delay != want {
			t.Fatalf("got %v, want %v", delay, want)
		}
	}
	for _, err := range []error{nil, errors.New("SIP connection closed")} {
		if got := nextDelay(delay, err); got != retryDelay {
			t.Fatalf("%v: got %v", err, got)
		}
	}
}

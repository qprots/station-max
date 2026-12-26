//go:build station_only

package callapp

import (
	"context"
	"errors"
	"yartc/internal/callsip"
)

func createOwnRoute(context.Context, config, []byte) (callsip.Route, error) {
	return callsip.Route{}, errors.New("this compact build provides the paired exit only")
}

//go:build !station_only

package callapp

import (
	"context"
	"encoding/json"
	"time"
	"yartc/internal/callauth"
	"yartc/internal/callsip"
	"yartc/internal/cloudsdk"
	"yartc/internal/yandex"
)

func createOwnRoute(ctx context.Context, cfg config, key []byte) (callsip.Route, error) {
	var profile yandex.CloudConfig
	if len(cfg.Cloud) > 0 && len(cfg.Cloud) <= 65536 {
		_ = json.Unmarshal(cfg.Cloud, &profile)
	}
	if len(profile.Sync) == 0 || len(profile.Request) == 0 {
		tpl := cloudsdk.DefaultTemplate()
		profile.Headers = tpl.Headers
		profile.Sync = tpl.Sync
		profile.Request = tpl.Request
	}
	if profile.Speaker == "" && cfg.Speaker != "" {
		profile.Speaker = cfg.Speaker
	}
	id, err := callauth.NewID(key, time.Now())
	if err != nil {
		return callsip.Route{}, err
	}
	return yandex.CreateOwnCall(ctx, profile, cfg.SIP.Token, cfg.SIP.Login, id)
}

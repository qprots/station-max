package yandex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const AvailableURL = "https://iot.quasar.yandex.ru/w/user/devices/speakers/calls/available"

type Device struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	QuasarInfo struct {
		DeviceID string `json:"device_id"`
	} `json:"quasar_info"`
}

type Available struct {
	Status    string   `json:"status"`
	RequestID string   `json:"request_id"`
	Items     []Device `json:"items"`
}

func GetAvailable(ctx context.Context, token string) (Available, error) {
	if strings.TrimSpace(token) == "" || strings.ContainsAny(token, "\r\n") {
		return Available{}, errors.New("valid owner OAuth token is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, AvailableURL, nil)
	if err != nil {
		return Available{}, err
	}
	req.Header.Set("Authorization", "OAuth "+token)
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return Available{}, errors.New("Yandex request failed (credentials and response body omitted)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Available{}, fmt.Errorf("Yandex HTTP %d (response body omitted)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil {
		return Available{}, err
	}
	if len(raw) > 2*1024*1024 {
		return Available{}, errors.New("oversized API response")
	}
	var result Available
	if err = json.Unmarshal(raw, &result); err != nil {
		return result, errors.New("unexpected Yandex response schema")
	}
	if result.Status == "" || result.Items == nil {
		return Available{}, errors.New("Yandex response lacks required status/items fields")
	}
	return result, nil
}

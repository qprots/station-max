package yandex

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

func LoadToken(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("cannot open local Yandex credential file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(b) > 16384 {
		return "", errors.New("invalid or oversized Yandex credential file")
	}
	var value struct {
		XToken      string `json:"x_token"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(b, &value) != nil {
		return "", errors.New("invalid Yandex credential JSON")
	}
	token := value.XToken
	if token == "" {
		token = value.AccessToken
	}
	if token == "" || strings.TrimSpace(token) != token || strings.ContainsAny(token, "\r\n\t ") {
		return "", errors.New("credential file lacks a valid Yandex token")
	}
	return token, nil
}

func SafeAvailable(value Available) any {
	return struct {
		Status  string `json:"status"`
		Devices int    `json:"available_devices"`
	}{value.Status, len(value.Items)}
}

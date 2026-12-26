package yandex

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const AppTokenURL = "https://oauth.mobile.yandex.net/1/token"

type AppCredentials struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type AppToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type,omitempty"`
	ExpiresIn   int64  `json:"expires_in,omitempty"`
}

func LoadAppCredentials(path string) (AppCredentials, error) {
	f, err := os.Open(path)
	if err != nil {
		return AppCredentials{}, errors.New("cannot open local app credentials")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16385))
	var c AppCredentials
	valid := regexp.MustCompile(`^[A-Za-z0-9]{32}$`)
	if err != nil || len(data) > 16384 || json.Unmarshal(data, &c) != nil || !valid.MatchString(c.ClientID) || !valid.MatchString(c.ClientSecret) {
		return AppCredentials{}, errors.New("invalid app credentials file")
	}
	return c, nil
}

func ExchangeAppToken(ctx context.Context, xToken string, c AppCredentials) (AppToken, error) {
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return exchangeAppToken(ctx, client, AppTokenURL, xToken, c)
}

func exchangeAppToken(ctx context.Context, client *http.Client, endpoint, xToken string, c AppCredentials) (AppToken, error) {
	values := url.Values{"grant_type": {"x-token"}, "access_token": {xToken}, "client_id": {c.ClientID}, "client_secret": {c.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return AppToken{}, errors.New("cannot prepare app token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return AppToken{}, errors.New("app token request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return AppToken{}, errors.New("app token exchange rejected")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 131073))
	var token AppToken
	if err != nil || len(data) > 131072 || json.Unmarshal(data, &token) != nil || token.AccessToken == "" || strings.ContainsAny(token.AccessToken, "\r\n\t ") {
		return AppToken{}, errors.New("invalid app token response")
	}
	return token, nil
}

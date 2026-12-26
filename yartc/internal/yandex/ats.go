package yandex

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const ATSRegisterURL = "https://rpc.alice.yandex.net/ats_client/register_user"

type ATSAccount struct {
	ATSLogin         string `json:"ats_login"`
	RegistrationHTTP int    `json:"registration_http"`
}

var sipLogin = regexp.MustCompile(`^[A-Za-z0-9_.+\-]{1,128}$`)

func LoadATSAccount(path string) (ATSAccount, error) {
	file, err := os.Open(path)
	if err != nil {
		return ATSAccount{}, errors.New("cannot open private ATS account file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 16385))
	var account ATSAccount
	if err != nil || len(data) > 16384 || json.Unmarshal(data, &account) != nil || !sipLogin.MatchString(account.ATSLogin) {
		return ATSAccount{}, errors.New("invalid private ATS account file")
	}
	return account, nil
}

// ParseATSRegistration decodes the TUserRegistrationInfo protobuf.
func ParseATSRegistration(data []byte) (ATSAccount, error) {
	var account ATSAccount
	if len(data) > 128*1024 {
		return account, errors.New("oversized ATS registration response")
	}
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 || tag>>3 == 0 {
			return ATSAccount{}, errors.New("invalid ATS protobuf tag")
		}
		data = data[n:]
		field, wire := tag>>3, tag&7
		if field == 1 && wire != 2 {
			return ATSAccount{}, errors.New("invalid ATS login wire type")
		}
		var size uint64
		switch wire {
		case 0:
			_, n = binary.Uvarint(data)
			if n <= 0 {
				return ATSAccount{}, errors.New("invalid ATS protobuf integer")
			}
			size = uint64(n)
		case 1:
			size = 8
		case 2:
			var length int
			size, length = binary.Uvarint(data)
			if length <= 0 {
				return ATSAccount{}, errors.New("invalid ATS protobuf length")
			}
			data = data[length:]
		case 5:
			size = 4
		default:
			return ATSAccount{}, errors.New("unsupported ATS protobuf wire type")
		}
		if size > uint64(len(data)) {
			return ATSAccount{}, errors.New("truncated ATS registration response")
		}
		if field == 1 {
			if account.ATSLogin != "" || !sipLogin.Match(data[:int(size)]) {
				return ATSAccount{}, errors.New("invalid ATS login")
			}
			account.ATSLogin = string(data[:int(size)])
		}
		data = data[int(size):]
	}
	if account.ATSLogin == "" {
		return ATSAccount{}, errors.New("ATS registration response lacks login")
	}
	return account, nil
}

func RegisterATS(ctx context.Context, token string) (ATSAccount, error) {
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	return registerATS(ctx, client, ATSRegisterURL, token)
}

func registerATS(ctx context.Context, client *http.Client, endpoint, token string) (ATSAccount, error) {
	if token == "" || strings.ContainsAny(token, "\r\n\t ") {
		return ATSAccount{}, errors.New("valid owner token is required for ATS registration")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return ATSAccount{}, errors.New("cannot create ATS registration request")
	}
	var requestID [16]byte
	if _, err := rand.Read(requestID[:]); err != nil {
		return ATSAccount{}, err
	}
	request.Header.Set("Authorization", "OAuth "+token)
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("X-Yandex-RtLog", hex.EncodeToString(requestID[:]))
	response, err := client.Do(request)
	if err != nil {
		return ATSAccount{}, errors.New("ATS registration request failed; credentials omitted")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAlreadyReported {
		return ATSAccount{}, fmt.Errorf("ATS registration HTTP %d; response body omitted", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 128*1024+1))
	if err != nil {
		return ATSAccount{}, errors.New("cannot read ATS registration response")
	}
	account, err := ParseATSRegistration(body)
	if err != nil {
		return ATSAccount{}, err
	}
	account.RegistrationHTTP = response.StatusCode
	return account, nil
}

package yandex

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const SIPRegistrar = "alicesbc.tel.yandex.net:5081"
const SIPRealm = "alice-ats.yandex.net"
const SIPRegisterURI = "sip:" + SIPRegistrar + ";transport=tls"

type SIPProbe struct {
	TLSVerified       bool `json:"tls_verified"`
	Registration      int  `json:"registration_status"`
	Unregistration    int  `json:"unregistration_status,omitempty"`
	MinimumExpiration int  `json:"minimum_expiration,omitempty"`
}

type sipResponse struct {
	status  int
	headers map[string]string
	body    []byte
}

func readSIPResponse(reader *bufio.Reader) (sipResponse, error) {
	result := sipResponse{headers: make(map[string]string)}
	readLine := func() (string, error) {
		line, err := reader.ReadSlice('\n')
		if err != nil || len(line) < 2 || line[len(line)-2] != '\r' {
			return "", errors.New("invalid or oversized SIP header line")
		}
		return string(line[:len(line)-2]), nil
	}
	line, err := readLine()
	if err != nil {
		return result, err
	}
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[0] != "SIP/2.0" {
		return result, errors.New("invalid SIP response status")
	}
	result.status, err = strconv.Atoi(fields[1])
	if err != nil || result.status < 100 || result.status > 699 {
		return result, errors.New("invalid SIP response code")
	}
	total := len(line)
	for {
		line, err = readLine()
		if err != nil {
			return result, err
		}
		total += len(line) + 2
		if total > 128*1024 {
			return result, errors.New("SIP headers exceed limit")
		}
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return result, errors.New("malformed SIP header")
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "l" {
			name = "content-length"
		}
		if _, exists := result.headers[name]; exists && name == "content-length" {
			return result, errors.New("ambiguous SIP content length")
		}
		result.headers[name] = strings.TrimSpace(value)
	}
	if length, exists := result.headers["content-length"]; exists {
		size, err := strconv.Atoi(length)
		if err != nil || size < 0 || size > 512*1024 {
			return result, errors.New("invalid SIP body length")
		}
		result.body = make([]byte, size)
		if _, err := io.ReadFull(reader, result.body); err != nil {
			return result, errors.New("truncated SIP response body")
		}
	}
	return result, nil
}

func randomSIPID() (string, error) {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(data[:]), nil
}

func sipRegister(login, token, terminal, callID, tag, contact, local string, sequence, expiration int) (string, error) {
	if !sipLogin.MatchString(login) || token == "" || strings.ContainsAny(token, "\r\n\t ") {
		return "", errors.New("invalid SIP credentials")
	}
	for _, value := range []string{terminal, callID, tag, contact, local} {
		if value == "" || strings.ContainsAny(value, "\r\n") {
			return "", errors.New("invalid SIP identity")
		}
	}
	branch, err := randomSIPID()
	if err != nil {
		return "", err
	}
	lines := []string{
		"REGISTER " + SIPRegisterURI + " SIP/2.0",
		"Via: SIP/2.0/TLS " + local + ";rport;branch=z9hG4bK" + branch,
		"Max-Forwards: 70",
		"From: <sip:" + login + "@" + SIPRealm + ">;tag=" + tag,
		"To: <sip:" + login + "@" + SIPRealm + ">",
		"Call-ID: " + callID,
		fmt.Sprintf("CSeq: %d REGISTER", sequence),
		fmt.Sprintf("Contact: %s;expires=%d", contact, expiration),
		fmt.Sprintf("Expires: %d", expiration),
		"Supported: outbound, path",
		"User-Agent: AliceRTC-Research/0.1",
		"X-Ya-Terminal-Id: " + terminal,
		"Authorization: Bearer " + token,
		"Content-Length: 0", "", "",
	}
	return strings.Join(lines, "\r\n"), nil
}

// ProbeSIP registers a temporary Contact and removes it on success.
func ProbeSIP(ctx context.Context, token, login string) (SIPProbe, error) {
	if !sipLogin.MatchString(login) || token == "" || strings.ContainsAny(token, "\r\n\t ") {
		return SIPProbe{}, errors.New("invalid SIP credentials")
	}
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: &tls.Config{
		ServerName: "alicesbc.tel.yandex.net", MinVersion: tls.VersionTLS12,
	}}
	conn, err := dialer.DialContext(ctx, "tcp", SIPRegistrar)
	if err != nil {
		return SIPProbe{}, errors.New("SIP TLS connection failed; credentials omitted")
	}
	defer conn.Close()
	deadline := time.Now().Add(20 * time.Second)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return SIPProbe{}, err
	}
	result, err := probeSIPOnConn(conn, token, login)
	result.TLSVerified = true
	return result, err
}

func probeSIPOnConn(conn net.Conn, token, login string) (SIPProbe, error) {
	result := SIPProbe{}
	terminal, err := randomSIPID()
	if err != nil {
		return result, err
	}
	callID, err := randomSIPID()
	if err != nil {
		return result, err
	}
	local := conn.LocalAddr().String()
	instance := terminal[:8] + "-" + terminal[8:12] + "-" + terminal[12:16] + "-" + terminal[16:20] + "-" + terminal[20:]
	contact := "<sip:" + login + "@" + local + ";transport=TLS>;reg-id=1;+sip.instance=\"<urn:uuid:" + instance + ">\""
	reader := bufio.NewReaderSize(conn, 8192)
	exchange := func(sequence, expiration int) (sipResponse, error) {
		request, err := sipRegister(login, token, terminal, callID+"@alice-rtc.local", terminal[:16], contact, local, sequence, expiration)
		if err != nil {
			return sipResponse{}, err
		}
		if _, err := io.WriteString(conn, request); err != nil {
			return sipResponse{}, errors.New("SIP request send failed")
		}
		for n := 0; n < 8; n++ {
			response, err := readSIPResponse(reader)
			if err != nil {
				return response, err
			}
			if response.status >= 200 {
				return response, nil
			}
		}
		return sipResponse{}, errors.New("too many provisional SIP responses")
	}
	response, err := exchange(1, 60)
	if err != nil {
		return result, err
	}
	result.Registration = response.status
	if value := response.headers["min-expires"]; value != "" {
		result.MinimumExpiration, _ = strconv.Atoi(value)
	}
	if response.status == 200 {
		response, err = exchange(2, 0)
		if err != nil {
			return result, errors.New("SIP registration succeeded; own Contact cleanup failed; requested lifetime was 60s")
		}
		result.Unregistration = response.status
		if response.status != 200 {
			return result, errors.New("own SIP Contact cleanup was not acknowledged")
		}
	}
	return result, nil
}

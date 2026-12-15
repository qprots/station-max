package callsip

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Route struct {
	Login  string `json:"ats_login"`
	Domain string `json:"ats_domain"`
	CallID string `json:"ats_call_id"`
}
type Dialog struct {
	client                           *Client
	callID, remoteURI, from, to      string
	localSDP                         []byte
	seq                              atomic.Uint32
	done                             chan struct{}
	once                             sync.Once
	peerEnded                        atomic.Bool
	hungup                           atomic.Bool
	sessionSeconds                   int
	localRefresher                   bool
	nextRefresh, expires             time.Time
	sessionHeader, initialRemoteCSeq string
}

func (d *Dialog) setTimer(value string, localUAC bool) {
	d.sessionSeconds = 0
	d.sessionHeader = ""
	d.nextRefresh = time.Time{}
	d.expires = time.Time{}
	f := strings.Split(value, ";")
	n, err := strconv.Atoi(strings.TrimSpace(f[0]))
	if err != nil || n < 90 || n > 86400 {
		return
	}
	refresher := "uac"
	for _, part := range f[1:] {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && strings.EqualFold(k, "refresher") {
			refresher = strings.ToLower(v)
		}
	}
	if refresher != "uac" && refresher != "uas" {
		return
	}
	d.sessionSeconds = n
	d.localRefresher = (refresher == "uac") == localUAC
	d.sessionHeader = fmt.Sprintf("%d;refresher=%s", n, refresher)
	d.expires = time.Now().Add(time.Duration(n) * time.Second)
	d.nextRefresh = time.Now().Add(time.Duration(n) * time.Second / 2)
}
func (d *Dialog) sessionHeaders() []string {
	h := []string{"Supported: timer", "Allow: OPTIONS, ACK, INVITE, BYE, CANCEL, REGISTER, UPDATE"}
	if d.sessionHeader != "" {
		h = append(h, "Session-Expires: "+d.sessionHeader)
	}
	return h
}
func (d *Dialog) refreshSession(ctx context.Context) error {
	refresh, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	q := request{Method: "UPDATE", URI: d.remoteURI, CallID: d.callID, Seq: d.seq.Add(1), From: d.from, To: d.to, Extra: []string{"Supported: timer", fmt.Sprintf("Session-Expires: %d;refresher=uac", d.sessionSeconds)}}
	m, err := d.client.transact(refresh, q, nil)
	if err != nil {
		return errors.New("session refresh failed")
	}
	if m.Status != 200 {
		return fmt.Errorf("session refresh status %s", m.StatusDetail())
	}
	d.setTimer(m.Header("session-expires"), true)
	return nil
}

func uriFromContact(s string) string {
	start := strings.Index(s, "<")
	end := strings.Index(s, ">")
	if start >= 0 && end > start {
		return s[start+1 : end]
	}
	return strings.TrimSpace(strings.Split(s, ";")[0])
}
func (c *Client) Invite(ctx context.Context, route Route, offer []byte) (*Dialog, []byte, error) {
	if !loginPattern.MatchString(route.Login) || route.Domain != Realm || !safe(route.CallID) || len(route.CallID) > 128 {
		return nil, nil, errors.New("invalid own-account call route")
	}
	q := request{Method: "INVITE", URI: "sip:" + route.Login + "@" + Registrar + ";transport=tls", CallID: randomID(), Seq: 1, From: c.from(), To: "<sip:" + route.Login + "@" + Realm + ">", Branch: "z9hG4bK" + randomID(), Body: offer, Extra: []string{"Supported: timer", "Allow: OPTIONS, ACK, INVITE, BYE, CANCEL, REGISTER, UPDATE", "X-Call-Id: " + route.CallID, "X-Request-Id: " + route.CallID}}
	callctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	response, err := c.transact(callctx, q, nil)
	if err != nil {
		cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		q.Method = "CANCEL"
		q.Body = nil
		q.Extra = nil
		_, _ = c.transact(cleanup, q, nil)
		return nil, nil, errors.New("own call negotiation failed")
	}
	ack := q
	ack.Method = "ACK"
	ack.Body = nil
	ack.Extra = nil
	ack.To = response.Header("to")
	if response.Status < 300 {
		ack.URI = uriFromContact(response.Header("contact"))
		ack.Branch = ""
	}
	if ack.URI == "" {
		ack.URI = q.URI
	}
	_ = c.send(ack)
	if response.Status != 200 {
		return nil, nil, fmt.Errorf("own call status %s (from=%s to=%s)", response.StatusDetail(), c.credentials.Login, route.Login)
	}
	d := &Dialog{client: c, callID: q.CallID, remoteURI: ack.URI, from: q.From, to: ack.To, localSDP: offer, done: make(chan struct{})}
	d.seq.Store(1)
	d.setTimer(response.Header("session-expires"), true)
	return d, response.Body, nil
}

// Accept answers an INVITE after the caller validates its call proof.
func (c *Client) Accept(invite Message, answer []byte) (*Dialog, error) {
	if invite.Method != "INVITE" || invite.Header("call-id") == "" {
		return nil, errors.New("invalid incoming call")
	}
	to := invite.Header("to")
	if !strings.Contains(to, ";tag=") {
		to += ";tag=" + c.tag
	}
	if err := c.Response(invite, 100, "Trying", "", nil); err != nil {
		return nil, err
	}
	remote := uriFromContact(invite.Header("contact"))
	if !safe(remote) {
		return nil, errors.New("incoming call Contact missing")
	}
	d := &Dialog{client: c, callID: invite.Header("call-id"), remoteURI: remote, from: to, to: invite.Header("from"), localSDP: answer, done: make(chan struct{})}
	d.seq.Store(1)
	d.initialRemoteCSeq = invite.Header("cseq")
	d.setTimer(invite.Header("session-expires"), false)
	if err := c.ResponseWithHeaders(invite, 200, "OK", to, answer, d.sessionHeaders()); err != nil {
		return nil, err
	}
	return d, nil
}
func (d *Dialog) Done() <-chan struct{} { return d.done }
func (d *Dialog) finish()               { d.once.Do(func() { close(d.done) }) }
func (d *Dialog) Hangup(ctx context.Context) error {
	defer d.finish()
	if d.peerEnded.Load() || d.hungup.Swap(true) {
		return nil
	}
	q := request{Method: "BYE", URI: d.remoteURI, CallID: d.callID, Seq: d.seq.Add(1), From: d.from, To: d.to}
	response, err := d.client.transact(ctx, q, nil)
	if err != nil {
		return errors.New("call hangup exchange failed")
	}
	if response.Status != 200 {
		return fmt.Errorf("call hangup status %d", response.Status)
	}
	return nil
}

// Serve keeps the Contact alive and handles requests for a single dialog.
func (d *Dialog) Serve(ctx context.Context) error {
	ticker := time.NewTicker(time.Second)
	nextRegister := time.Now().Add(30 * time.Second)
	defer ticker.Stop()
	defer d.finish()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-d.done:
			return nil
		case <-d.client.done:
			return errors.New("SIP connection closed")
		case <-ticker.C:
			if time.Now().After(nextRegister) {
				if err := d.client.Register(ctx, 60); err != nil {
					return err
				}
				nextRegister = time.Now().Add(30 * time.Second)
			}
			if d.sessionSeconds > 0 && d.localRefresher && time.Now().After(d.nextRefresh) {
				if err := d.refreshSession(ctx); err != nil {
					return err
				}
			}
			if d.sessionSeconds > 0 && !d.localRefresher && time.Now().After(d.expires.Add(-30*time.Second)) {
				return errors.New("remote session refresh expired")
			}
		case m := <-d.client.requests:
			if m.Method == "OPTIONS" {
				_ = d.client.Response(m, 200, "OK", "", nil)
				continue
			}
			if m.Header("call-id") != d.callID {
				if m.Method == "INVITE" {
					_ = d.client.Response(m, 486, "Busy Here", "", nil)
				}
				continue
			}
			switch m.Method {
			case "BYE":
				d.peerEnded.Store(true)
				_ = d.client.Response(m, 200, "OK", "", nil)
				return nil
			case "CANCEL":
				d.peerEnded.Store(true)
				_ = d.client.Response(m, 200, "OK", "", nil)
				return nil
			case "INVITE":
				if d.initialRemoteCSeq != "" && m.Header("cseq") == d.initialRemoteCSeq {
					_ = d.client.ResponseWithHeaders(m, 200, "OK", d.from, d.localSDP, d.sessionHeaders())
					continue
				}
				// rekeying requires rebuilding the media circuit
				_ = d.client.Response(m, 488, "Not Acceptable Here", "", nil)
			case "UPDATE":
				if len(m.Body) > 0 {
					_ = d.client.Response(m, 488, "Not Acceptable Here", "", nil)
					continue
				}
				if value := m.Header("session-expires"); value != "" {
					d.setTimer(value, false)
				}
				_ = d.client.ResponseWithHeaders(m, 200, "OK", "", nil, d.sessionHeaders())
			case "ACK":
			default:
				if m.Header("cseq") != "" {
					_ = d.client.Response(m, 501, "Not Implemented", "", nil)
				}
			}
		}
	}
}

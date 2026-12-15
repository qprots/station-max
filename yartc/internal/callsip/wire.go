// Package callsip implements the SIP/TLS methods used by Alice ATS.
package callsip

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"yartc/internal/netprofile"
)

const Registrar = "alicesbc.tel.yandex.net:5081"
const Realm = "alice-ats.yandex.net"
const registerURI = "sip:" + Registrar + ";transport=tls"

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9_.+\-]{1,128}$`)

type Credentials struct {
	Login      string `json:"login"`
	Token      string `json:"token"`
	TerminalID string `json:"terminal_id"`
}
type Message struct {
	Status      int
	Phrase      string
	Method, URI string
	Headers     map[string][]string
	Body        []byte
}

func sanitizeSIPText(s string, limit int) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r == '\r' || r == '\n' || r == '\t' {
			b.WriteByte(' ')
		} else if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
		if b.Len() >= limit {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// StatusDetail returns status code, reason phrase, and diagnostic SIP headers.
func (m Message) StatusDetail() string {
	var parts []string
	head := strconv.Itoa(m.Status)
	if p := sanitizeSIPText(m.Phrase, 120); p != "" {
		head += " " + p
	}
	for _, k := range []string{"reason", "warning", "x-error", "x-reason", "x-yandex-error", "x-call-error", "x-ya-call-error", "error-info", "retry-after", "server"} {
		for _, v := range m.Headers[k] {
			if clean := sanitizeSIPText(v, 160); clean != "" {
				parts = append(parts, k+"="+clean)
			}
		}
	}
	if m.Status >= 400 && len(m.Body) > 0 {
		if body := sanitizeSIPText(string(m.Body), 160); body != "" {
			parts = append(parts, "body="+body)
		}
	}
	if len(parts) == 0 {
		return head
	}
	return head + " [" + strings.Join(parts, "; ") + "]"
}

func (m Message) Header(name string) string {
	v := m.Headers[strings.ToLower(name)]
	if len(v) == 0 {
		return ""
	}
	return v[0]
}
func readMessage(r *bufio.Reader) (Message, error) {
	var m Message
	m.Headers = make(map[string][]string)
	size := 0
	line := func() (string, error) {
		b, e := r.ReadSlice('\n')
		size += len(b)
		if e != nil || len(b) < 2 || len(b) > 8192 || size > 65536 || b[len(b)-2] != '\r' {
			return "", errors.New("invalid SIP framing")
		}
		return string(b[:len(b)-2]), nil
	}
	var first string
	var err error
	for i := 0; i < 8; i++ {
		first, err = line()
		if err != nil {
			return m, err
		}
		if first != "" {
			break
		}
	}
	f := strings.Fields(first)
	if len(f) < 3 {
		return m, errors.New("invalid SIP start line")
	}
	if f[0] == "SIP/2.0" {
		m.Status, _ = strconv.Atoi(f[1])
		if m.Status < 100 || m.Status > 699 {
			return m, errors.New("invalid SIP status")
		}
		m.Phrase = strings.TrimSpace(strings.Join(f[2:], " "))
	} else {
		if f[2] != "SIP/2.0" {
			return m, errors.New("invalid SIP version")
		}
		m.Method = f[0]
		m.URI = f[1]
	}
	for {
		s, e := line()
		if e != nil {
			return m, e
		}
		if s == "" {
			break
		}
		k, v, ok := strings.Cut(s, ":")
		if !ok || k == "" || strings.ContainsAny(k, " \t") {
			return m, errors.New("invalid SIP header")
		}
		k = strings.ToLower(k)
		m.Headers[k] = append(m.Headers[k], strings.TrimSpace(v))
	}
	if len(m.Headers["content-length"]) > 1 {
		return m, errors.New("ambiguous SIP body length")
	}
	n := 0
	if v := m.Header("content-length"); v != "" {
		n, err = strconv.Atoi(v)
		if err != nil || n < 0 || n > 131072 {
			return m, errors.New("invalid SIP body length")
		}
	}
	m.Body = make([]byte, n)
	if _, err = io.ReadFull(r, m.Body); err != nil {
		return m, errors.New("truncated SIP body")
	}
	return m, nil
}
func randomID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic("system random unavailable")
	}
	return hex.EncodeToString(b[:])
}
func safe(v string) bool { return v != "" && !strings.ContainsAny(v, "\r\n\x00") && len(v) < 16384 }

type Client struct {
	conn                       net.Conn
	reader                     *bufio.Reader
	credentials                Credentials
	local, contact, tag, regID string
	writeMu                    sync.Mutex
	mu                         sync.Mutex
	pending                    map[string]chan Message
	requests                   chan Message
	done                       chan struct{}
	once                       sync.Once
	regSeq                     atomic.Uint32
}

func Dial(ctx context.Context, creds Credentials, roots *tls.Config) (*Client, error) {
	if !loginPattern.MatchString(creds.Login) || !loginPattern.MatchString(creds.TerminalID) || !safe(creds.Token) || strings.ContainsAny(creds.Token, " \t") {
		return nil, errors.New("invalid private SIP credentials")
	}
	cfg := &tls.Config{ServerName: "alicesbc.tel.yandex.net", MinVersion: tls.VersionTLS12}
	if roots != nil {
		cfg = roots.Clone()
		cfg.ServerName = "alicesbc.tel.yandex.net"
		cfg.InsecureSkipVerify = false
		cfg.MinVersion = tls.VersionTLS12
	}
	raw, err := netprofile.DialContext(ctx, "tcp4", Registrar)
	var conn net.Conn
	if err == nil {
		secure := tls.Client(raw, cfg)
		handshake, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = secure.HandshakeContext(handshake)
		cancel()
		if err != nil {
			raw.Close()
		} else {
			conn = secure
		}
	}
	if err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) {
			return nil, fmt.Errorf("SIP TLS DNS resolution failed: %s", dns.Err)
		}
		var cert *tls.CertificateVerificationError
		var unknown x509.UnknownAuthorityError
		if errors.As(err, &cert) || errors.As(err, &unknown) {
			return nil, errors.New("SIP TLS certificate verification failed")
		}
		var call *os.SyscallError
		if errors.As(err, &call) {
			return nil, fmt.Errorf("SIP TLS socket failed: %v", call.Err)
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return nil, errors.New("SIP TLS connection timeout")
		}
		return nil, errors.New("SIP TLS connection failed")
	}
	c := &Client{conn: conn, reader: bufio.NewReaderSize(conn, 8192), credentials: creds, local: conn.LocalAddr().String(), tag: randomID(), regID: randomID(), pending: make(map[string]chan Message), requests: make(chan Message, 32), done: make(chan struct{})}
	instance := randomID()
	instance = instance[:8] + "-" + instance[8:12] + "-" + instance[12:16] + "-" + instance[16:20] + "-" + instance[20:]
	c.contact = "<sip:" + creds.Login + "@" + c.local + ";transport=tls;ob>;reg-id=1;+sip.instance=\"<urn:uuid:" + instance + ">\""
	go c.readLoop()
	if err = c.Register(ctx, 60); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
func (c *Client) readLoop() {
	defer c.Close()
	for {
		m, err := readMessage(c.reader)
		if err != nil {
			return
		}
		if m.Status != 0 {
			key := m.Header("call-id") + "\x00" + m.Header("cseq")
			c.mu.Lock()
			ch := c.pending[key]
			c.mu.Unlock()
			if ch != nil {
				select {
				case ch <- m:
				case <-c.done:
					return
				}
			}
		} else {
			select {
			case c.requests <- m:
			case <-c.done:
				return
			}
		}
	}
}
func (c *Client) write(lines []string, body []byte) error {
	for _, s := range lines {
		if strings.ContainsAny(s, "\r\n\x00") {
			return errors.New("invalid SIP output header")
		}
	}
	packet := strings.Join(lines, "\r\n") + fmt.Sprintf("\r\nContent-Length: %d\r\n\r\n", len(body))
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c.conn, packet); err != nil {
		return errors.New("SIP send failed")
	}
	if len(body) > 0 {
		if _, err := c.conn.Write(body); err != nil {
			return errors.New("SIP body send failed")
		}
	}
	return nil
}

type request struct {
	Method, URI, CallID, From, To, Branch, Contact string
	Seq                                            uint32
	Body                                           []byte
	Extra                                          []string
}

func (c *Client) send(q request) error {
	if !safe(q.URI) || !safe(q.CallID) || !safe(q.From) || !safe(q.To) {
		return errors.New("invalid SIP request identity")
	}
	if q.Branch == "" {
		q.Branch = "z9hG4bK" + randomID()
	}
	contact := c.contact
	if q.Contact != "" {
		contact = q.Contact
	}
	lines := []string{q.Method + " " + q.URI + " SIP/2.0", "Via: SIP/2.0/TLS " + c.local + ";rport;branch=" + q.Branch, "Max-Forwards: 70", "From: " + q.From, "To: " + q.To, "Call-ID: " + q.CallID, fmt.Sprintf("CSeq: %d %s", q.Seq, q.Method), "Contact: " + contact, "X-Ya-Terminal-Id: " + c.credentials.TerminalID, "Authorization: Bearer " + c.credentials.Token, "User-Agent: AliceRTC/0.2"}
	lines = append(lines, q.Extra...)
	if len(q.Body) > 0 {
		lines = append(lines, "Content-Type: application/sdp")
	}
	return c.write(lines, q.Body)
}
func (c *Client) transact(ctx context.Context, q request, progress func(Message)) (Message, error) {
	var empty Message
	key := q.CallID + "\x00" + fmt.Sprintf("%d %s", q.Seq, q.Method)
	ch := make(chan Message, 16)
	c.mu.Lock()
	if c.pending[key] != nil {
		c.mu.Unlock()
		return empty, errors.New("duplicate SIP transaction")
	}
	c.pending[key] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, key); c.mu.Unlock() }()
	if err := c.send(q); err != nil {
		return empty, err
	}
	for {
		select {
		case <-ctx.Done():
			return empty, ctx.Err()
		case <-c.done:
			return empty, errors.New("SIP connection closed")
		case m := <-ch:
			if m.Status >= 200 {
				return m, nil
			}
			if progress != nil {
				progress(m)
			}
		}
	}
}
func (c *Client) from() string { return "<sip:" + c.credentials.Login + "@" + Realm + ">;tag=" + c.tag }
func (c *Client) Register(ctx context.Context, expires int) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	seq := c.regSeq.Add(1)
	q := request{Method: "REGISTER", URI: registerURI, CallID: c.regID, Seq: seq, From: c.from(), To: "<sip:" + c.credentials.Login + "@" + Realm + ">", Extra: []string{fmt.Sprintf("Expires: %d", expires), "Supported: outbound, path"}}
	// expire only this contact
	q.Contact = fmt.Sprintf("%s;expires=%d", c.contact, expires)
	m, err := c.transact(ctx, q, nil)
	if err != nil {
		return errors.New("SIP registration exchange failed")
	}
	if m.Status != 200 {
		return fmt.Errorf("SIP registration status %s", m.StatusDetail())
	}
	return nil
}
func (c *Client) Response(m Message, status int, phrase, to string, body []byte) error {
	return c.ResponseWithHeaders(m, status, phrase, to, body, nil)
}
func (c *Client) ResponseWithHeaders(m Message, status int, phrase, to string, body []byte, extra []string) error {
	if to == "" {
		to = m.Header("to")
	}
	lines := []string{fmt.Sprintf("SIP/2.0 %d %s", status, phrase)}
	for _, via := range m.Headers["via"] {
		lines = append(lines, "Via: "+via)
	}
	lines = append(lines, "From: "+m.Header("from"), "To: "+to, "Call-ID: "+m.Header("call-id"), "CSeq: "+m.Header("cseq"), "Contact: "+c.contact)
	lines = append(lines, extra...)
	if len(body) > 0 {
		lines = append(lines, "Content-Type: application/sdp")
	}
	return c.write(lines, body)
}
func (c *Client) Requests() <-chan Message { return c.requests }
func (c *Client) Done() <-chan struct{}    { return c.done }
func (c *Client) Close() error {
	var err error
	c.once.Do(func() { close(c.done); err = c.conn.Close() })
	return err
}
func (c *Client) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = c.Register(ctx, 0)
	c.Close()
}

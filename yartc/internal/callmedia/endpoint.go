// Package callmedia carries an authenticated stream over SRTP.
package callmedia

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/srtp/v3"
	kcp "github.com/xtaci/kcp-go/v5"
	"golang.org/x/crypto/chacha20poly1305"
)

const profile = "AES_CM_128_HMAC_SHA1_80"

var prefix = []byte{'A', 'R', 1}

type MediaMode string

const (
	MediaAudio      MediaMode = "audio"
	MediaPCMU       MediaMode = "pcmu"
	MediaVideo      MediaMode = "video"
	MediaAudioVideo MediaMode = "av"
)

type Tuning struct {
	Media    MediaMode
	Pacing   time.Duration // <=0 = unpaced (default 0), >0 = inter-packet pacing
	MTU      int           // 0 = default (1200)
	Window   int           // 0 = default (128)
	DebugSDP bool
}

func DefaultTuning() Tuning {
	return Tuning{
		Media:  MediaAudio,
		Pacing: 0,
		MTU:    1200,
		Window: 128,
	}
}

func TuningFromEnv() Tuning {
	t := DefaultTuning()
	switch strings.ToLower(strings.TrimSpace(os.Getenv("YARTC_MEDIA"))) {
	case "pcmu":
		t.Media = MediaPCMU
	case "video":
		t.Media = MediaVideo
	case "av", "audio+video", "both":
		t.Media = MediaAudioVideo
	}
	if raw := strings.TrimSpace(os.Getenv("YARTC_PACING_US")); raw != "" {
		if us, err := strconv.Atoi(raw); err == nil && us >= 0 && us <= 100000 {
			t.Pacing = time.Duration(us) * time.Microsecond
		}
	} else if raw := strings.TrimSpace(os.Getenv("YARTC_PACING_MS")); raw != "" {
		if ms, err := strconv.Atoi(raw); err == nil && ms >= 0 && ms <= 100 {
			t.Pacing = time.Duration(ms) * time.Millisecond
		}
	}
	if raw := strings.TrimSpace(os.Getenv("YARTC_MTU")); raw != "" {
		if mtu, err := strconv.Atoi(raw); err == nil && mtu >= 300 && mtu <= 1300 {
			t.MTU = mtu
		}
	}
	if raw := strings.TrimSpace(os.Getenv("YARTC_WND")); raw != "" {
		if wnd, err := strconv.Atoi(raw); err == nil && wnd >= 16 && wnd <= 2048 {
			t.Window = wnd
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("YARTC_DEBUG_SDP"))) {
	case "1", "true", "yes":
		t.DebugSDP = true
	}
	return t
}

func (t Tuning) normalized() Tuning {
	if t.Media == "" {
		t.Media = MediaAudio
	}
	if t.Pacing < 0 {
		t.Pacing = 0
	}
	if t.MTU <= 0 {
		t.MTU = 1200
	}
	if t.MTU > 1300 {
		t.MTU = 1300
	}
	if t.Window <= 0 {
		t.Window = 128
	}
	return t
}

type MediaSpec struct {
	Kind        string
	Port        int
	Protocol    string
	PayloadType uint8
	Formats     []string
	Address     *net.UDPAddr
	Key         []byte
	CryptoTag   int
	RTCPMux     bool
	Rtpmaps     []string
}

func (m *MediaSpec) usable() bool {
	return m != nil && m.Port > 0 && m.Port <= 65535 &&
		m.Address != nil && m.Address.IP != nil && !m.Address.IP.IsUnspecified() &&
		len(m.Key) == 30 && m.CryptoTag >= 1
}

// HasOpus reports whether the media section advertises an Opus rtpmap.
func (m *MediaSpec) HasOpus() bool {
	if m == nil {
		return false
	}
	for _, rm := range m.Rtpmaps {
		_, codec, ok := strings.Cut(rm, " ")
		if ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(codec)), "opus/") {
			return true
		}
	}
	return false
}

type Remote struct {
	Address     *net.UDPAddr
	Key         []byte
	CryptoTag   int
	RTCPMux     bool
	PayloadType uint8
	Audio       *MediaSpec
	Video       *MediaSpec
}

func ParseSDP(s string) (Remote, error) {
	var r Remote
	if len(s) > 65536 {
		return r, errors.New("SDP exceeds limit")
	}
	var sessionIP net.IP
	var current *MediaSpec
	var currentIP net.IP
	var specs []*MediaSpec

	finalize := func() {
		if current == nil {
			return
		}
		ip := currentIP
		if ip == nil {
			ip = sessionIP
		}
		if ip != nil && current.Port > 0 && current.Port <= 65535 {
			current.Address = &net.UDPAddr{IP: ip, Port: current.Port}
		}
		if current.Kind == "audio" {
			for _, rm := range current.Rtpmaps {
				ptStr, codec, ok := strings.Cut(rm, " ")
				if ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(codec)), "opus/") {
					if pt, err := strconv.Atoi(strings.TrimSpace(ptStr)); err == nil && pt >= 0 && pt <= 127 {
						current.PayloadType = uint8(pt)
						break
					}
				}
			}
		}
		specs = append(specs, current)
		current = nil
		currentIP = nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if strings.HasPrefix(line, "m=") {
			finalize()
			kind := strings.TrimPrefix(f[0], "m=")
			if len(f) < 4 {
				return r, errors.New("malformed SDP media line")
			}
			port, _ := strconv.Atoi(f[1])
			proto := f[2]
			if (kind == "audio" || kind == "video") && port > 0 && proto != "RTP/SAVP" && proto != "RTP/SAVPF" {
				return r, errors.New("unsupported media profile")
			}
			pt := uint8(96)
			if parsedPT, err := strconv.Atoi(f[3]); err == nil && parsedPT >= 0 && parsedPT <= 127 {
				pt = uint8(parsedPT)
			}
			current = &MediaSpec{
				Kind:        kind,
				Port:        port,
				Protocol:    proto,
				PayloadType: pt,
				Formats:     append([]string(nil), f[3:]...),
			}
			continue
		}
		if f[0] == "c=IN" && len(f) >= 3 {
			ip := net.ParseIP(f[2])
			if current == nil {
				if sessionIP == nil {
					sessionIP = ip
				}
			} else {
				currentIP = ip
			}
			continue
		}
		if current == nil {
			continue
		}
		if line == "a=rtcp-mux" {
			current.RTCPMux = true
		} else if strings.HasPrefix(line, "a=rtpmap:") {
			current.Rtpmaps = append(current.Rtpmaps, strings.TrimPrefix(line, "a=rtpmap:"))
		} else if strings.HasPrefix(line, "a=crypto:") && len(f) >= 3 && f[1] == profile && len(current.Key) == 0 {
			current.CryptoTag, _ = strconv.Atoi(strings.TrimPrefix(f[0], "a=crypto:"))
			v := strings.Split(strings.TrimPrefix(f[2], "inline:"), "|")[0]
			current.Key, _ = base64.StdEncoding.DecodeString(v)
		}
	}
	finalize()

	for _, spec := range specs {
		switch spec.Kind {
		case "audio":
			if r.Audio == nil {
				r.Audio = spec
			}
		case "video":
			if r.Video == nil {
				r.Video = spec
			}
		}
	}

	var primary *MediaSpec
	if r.Video.usable() {
		primary = r.Video
	} else if r.Audio.usable() {
		primary = r.Audio
	}
	if primary == nil {
		return r, errors.New("unsupported SRTP SDP")
	}
	r.Address = primary.Address
	r.Key = primary.Key
	r.CryptoTag = primary.CryptoTag
	r.RTCPMux = primary.RTCPMux
	r.PayloadType = primary.PayloadType
	return r, nil
}

func RedactSDP(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if strings.Contains(line, "inline:") {
			idx := strings.Index(line, "inline:")
			lines[i] = line[:idx+len("inline:")] + "<REDACTED>"
		}
	}
	return strings.Join(lines, "\n")
}

type mediaLeg struct {
	socket          *net.UDPConn
	key             []byte
	out, in         *srtp.Context
	remote          *net.UDPAddr
	writeMu         sync.Mutex
	seq             uint16
	timestamp, ssrc uint32
	lastWrite       time.Time
	payloadType     uint8
	timestampStep   uint32
	pacing          time.Duration
}

func newMediaLeg(pt uint8, tsStep uint32, pacing time.Duration) (*mediaLeg, error) {
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil, err
	}
	leg := &mediaLeg{
		socket:        socket,
		key:           make([]byte, 30),
		payloadType:   pt,
		timestampStep: tsStep,
		pacing:        pacing,
	}
	var random [10]byte
	if _, err = rand.Read(leg.key); err == nil {
		_, err = rand.Read(random[:])
	}
	if err != nil {
		socket.Close()
		return nil, err
	}
	leg.ssrc = binary.BigEndian.Uint32(random[0:4])
	leg.timestamp = binary.BigEndian.Uint32(random[4:8])
	leg.seq = binary.BigEndian.Uint16(random[8:10])
	leg.out, err = srtp.CreateContext(leg.key[:16], leg.key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80)
	if err != nil {
		socket.Close()
		return nil, err
	}
	return leg, nil
}

func (l *mediaLeg) port() int {
	return l.socket.LocalAddr().(*net.UDPAddr).Port
}

func (l *mediaLeg) sendLocked(done <-chan struct{}, payload []byte, txCounter *atomic.Uint64) error {
	if l.pacing > 0 {
		if elapsed := time.Since(l.lastWrite); elapsed < l.pacing {
			t := time.NewTimer(l.pacing - elapsed)
			select {
			case <-done:
				t.Stop()
				return net.ErrClosed
			case <-t.C:
			}
		}
	}
	packet := rtp.Packet{
		Header: rtp.Header{
			Version:        2,
			PayloadType:    l.payloadType,
			SequenceNumber: l.seq,
			Timestamp:      l.timestamp,
			SSRC:           l.ssrc,
		},
		Payload: payload,
	}
	l.seq++
	l.timestamp += l.timestampStep
	raw, err := packet.Marshal()
	if err != nil {
		return err
	}
	encrypted, err := l.out.EncryptRTP(nil, raw, nil)
	if err != nil {
		return err
	}
	_, err = l.socket.WriteToUDP(encrypted, l.remote)
	if err == nil {
		if txCounter != nil {
			txCounter.Add(1)
		}
		l.lastWrite = time.Now()
	}
	return err
}

type Endpoint struct {
	ip                              string
	tuning                          Tuning
	audio                           *mediaLeg
	video                           *mediaLeg
	active                          *mediaLeg
	seal, open                      cipher.AEAD
	noncePrefix                     [16]byte
	nonceCounter                    uint64
	closeOnce                       sync.Once
	done                            chan struct{}
	configured                      bool
	Tx, Rx, Authenticated, Rejected, NonTunnelAudio atomic.Uint64
}

func New(localIP string) (*Endpoint, error) {
	return NewWithTuning(localIP, TuningFromEnv())
}

func NewWithTuning(localIP string, tuning Tuning) (*Endpoint, error) {
	if net.ParseIP(localIP) == nil {
		return nil, errors.New("local SDP address must be an IP")
	}
	t := tuning.normalized()
	e := &Endpoint{ip: localIP, tuning: t, done: make(chan struct{})}
	if _, err := rand.Read(e.noncePrefix[:]); err != nil {
		return nil, err
	}
	var err error
	if t.Media == MediaAudio || t.Media == MediaPCMU || t.Media == MediaAudioVideo {
		pt := uint8(96)
		step := uint32(960)
		if t.Media == MediaPCMU {
			pt = 0
			step = 160
		}
		e.audio, err = newMediaLeg(pt, step, t.Pacing)
		if err != nil {
			return nil, err
		}
	}
	if t.Media == MediaVideo || t.Media == MediaAudioVideo {
		e.video, err = newMediaLeg(98, 3000, t.Pacing)
		if err != nil {
			if e.audio != nil {
				_ = e.audio.socket.Close()
			}
			return nil, err
		}
	}
	if e.video != nil {
		e.active = e.video
	} else {
		e.active = e.audio
	}
	return e, nil
}

func (e *Endpoint) SDP(tag int, mux bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v=0\r\no=- %d 1 IN IP4 %s\r\ns=AliceRTC\r\nc=IN IP4 %s\r\nt=0 0\r\n",
		time.Now().Unix(), e.ip, e.ip)
	if e.audio != nil {
		pt := "96"
		if e.tuning.Media == MediaPCMU {
			pt = "0"
		}
		writeAudioSection(&b, e.audio, "RTP/SAVP", pt, tag, mux)
	}
	if e.video != nil {
		writeVideoSection(&b, e.video, "RTP/SAVP", "98", tag, mux)
	}
	return b.String()
}

// AnswerSDP generates an RFC 3264-compliant SDP answer matching the offered media lines.
func (e *Endpoint) AnswerSDP(remote Remote) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v=0\r\no=- %d 1 IN IP4 %s\r\ns=AliceRTC\r\nc=IN IP4 %s\r\nt=0 0\r\n",
		time.Now().Unix(), e.ip, e.ip)
	if remote.Audio != nil {
		if remote.Audio.usable() && e.audio != nil {
			writeAudioSection(&b, e.audio, remote.Audio.Protocol, strconv.Itoa(int(remote.Audio.PayloadType)), remote.Audio.CryptoTag, remote.Audio.RTCPMux)
		} else {
			proto := remote.Audio.Protocol
			if proto == "" {
				proto = "RTP/SAVP"
			}
			fmts := strings.Join(remote.Audio.Formats, " ")
			if fmts == "" {
				fmts = "96"
			}
			fmt.Fprintf(&b, "m=audio 0 %s %s\r\n", proto, fmts)
		}
	}
	if remote.Video != nil {
		if remote.Video.usable() && e.video != nil {
			writeVideoSection(&b, e.video, remote.Video.Protocol, strconv.Itoa(int(remote.Video.PayloadType)), remote.Video.CryptoTag, remote.Video.RTCPMux)
		} else {
			proto := remote.Video.Protocol
			if proto == "" {
				proto = "RTP/SAVP"
			}
			fmts := strings.Join(remote.Video.Formats, " ")
			if fmts == "" {
				fmts = "98"
			}
			fmt.Fprintf(&b, "m=video 0 %s %s\r\n", proto, fmts)
		}
	}
	return b.String()
}

func writeAudioSection(b *strings.Builder, leg *mediaLeg, proto, pt string, tag int, mux bool) {
	if proto == "" {
		proto = "RTP/SAVP"
	}
	if pt == "" {
		pt = "96"
	}
	switch pt {
	case "0":
		fmt.Fprintf(b, "m=audio %d %s 0\r\na=rtpmap:0 PCMU/8000\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n",
			leg.port(), proto, tag, profile, base64.StdEncoding.EncodeToString(leg.key))
	case "8":
		fmt.Fprintf(b, "m=audio %d %s 8\r\na=rtpmap:8 PCMA/8000\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n",
			leg.port(), proto, tag, profile, base64.StdEncoding.EncodeToString(leg.key))
	default:
		fmt.Fprintf(b, "m=audio %d %s %s\r\na=rtpmap:%s opus/48000/2\r\na=fmtp:%s useinbandfec=1\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n",
			leg.port(), proto, pt, pt, pt, tag, profile, base64.StdEncoding.EncodeToString(leg.key))
	}
	if mux {
		b.WriteString("a=rtcp-mux\r\n")
	}
}

func writeVideoSection(b *strings.Builder, leg *mediaLeg, proto, pt string, tag int, mux bool) {
	if proto == "" {
		proto = "RTP/SAVP"
	}
	if pt == "" {
		pt = "98"
	}
	fmt.Fprintf(b, "m=video %d %s %s\r\nb=AS:4000\r\na=rtpmap:%s VP8/90000\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n",
		leg.port(), proto, pt, pt, tag, profile, base64.StdEncoding.EncodeToString(leg.key))
	if mux {
		b.WriteString("a=rtcp-mux\r\n")
	}
}

func derive(key []byte, session, label string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("AliceRTC-SRTP-v1\x00" + session + "\x00" + label))
	return h.Sum(nil)
}

// Stream requires a fresh server call ID and a separate pairing key.
func (e *Endpoint) Stream(ctx context.Context, remote Remote, key []byte, sessionID string, caller bool) (net.Conn, error) {
	if e.configured || len(key) != 32 || len(sessionID) < 16 || len(sessionID) > 128 {
		return nil, errors.New("invalid call transport configuration")
	}
	var activeRemote *MediaSpec
	var companionAudio *MediaSpec
	if e.video != nil && remote.Video.usable() {
		e.active = e.video
		activeRemote = remote.Video
		if e.audio != nil && remote.Audio.usable() {
			companionAudio = remote.Audio
		}
	} else if e.audio != nil && remote.Audio.usable() {
		e.active = e.audio
		activeRemote = remote.Audio
	} else if remote.Address != nil && len(remote.Key) == 30 && e.active != nil {
		activeRemote = &MediaSpec{
			Kind:        "audio",
			Port:        remote.Address.Port,
			Address:     remote.Address,
			Key:         remote.Key,
			CryptoTag:   remote.CryptoTag,
			RTCPMux:     remote.RTCPMux,
			PayloadType: remote.PayloadType,
		}
	} else {
		return nil, errors.New("no compatible SRTP media stream")
	}

	e.configured = true
	e.active.remote = activeRemote.Address
	if activeRemote.PayloadType != 0 {
		e.active.payloadType = activeRemote.PayloadType
	}
	var err error
	e.active.in, err = srtp.CreateContext(activeRemote.Key[:16], activeRemote.Key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80, srtp.SRTPReplayProtection(1024))
	if err != nil {
		return nil, err
	}

	if companionAudio != nil {
		e.audio.remote = companionAudio.Address
		if companionAudio.PayloadType != 0 {
			e.audio.payloadType = companionAudio.PayloadType
		}
		e.audio.in, err = srtp.CreateContext(companionAudio.Key[:16], companionAudio.Key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80, srtp.SRTPReplayProtection(1024))
		if err == nil {
			go e.keepaliveCompanionAudio()
		}
	}

	outgoing, incoming := "caller-to-callee", "callee-to-caller"
	if !caller {
		outgoing, incoming = incoming, outgoing
	}
	e.seal, err = chacha20poly1305.NewX(derive(key, sessionID, outgoing))
	if err != nil {
		return nil, err
	}
	e.open, err = chacha20poly1305.NewX(derive(key, sessionID, incoming))
	if err != nil {
		return nil, err
	}
	conv := binary.LittleEndian.Uint32(derive(key, sessionID, "conversation")[:4])
	if conv == 0 {
		conv = 1
	}
	conn, err := kcp.NewConn4(conv, e.active.remote, nil, 0, 0, true, e)
	if err != nil {
		return nil, err
	}
	conn.SetStreamMode(true)
	conn.SetNoDelay(1, 20, 2, 1)
	conn.SetWindowSize(e.tuning.Window, e.tuning.Window)
	conn.SetACKNoDelay(true)
	conn.SetMtu(e.tuning.MTU)
	go func() {
		select {
		case <-ctx.Done():
			e.Close()
		case <-e.done:
		}
	}()
	go e.keepalive()
	deadline := time.Now().Add(6 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline)
	var challenge [32]byte
	if caller {
		copy(challenge[:16], []byte("ALICE-CALL-v1"))
		if _, err = rand.Read(challenge[16:]); err == nil {
			err = writeFull(conn, challenge[:])
		}
		var answer [32]byte
		if err == nil {
			_, err = io.ReadFull(conn, answer[:])
		}
		if err == nil && !bytes.Equal(answer[:], challenge[:]) {
			err = errors.New("peer confirmation mismatch")
		}
	} else {
		_, err = io.ReadFull(conn, challenge[:])
		if err == nil && !bytes.Equal(challenge[:16], append([]byte("ALICE-CALL-v1"), 0, 0, 0)) {
			err = errors.New("peer protocol mismatch")
		}
		if err == nil {
			err = writeFull(conn, challenge[:])
		}
	}
	if err != nil {
		if e.tuning.DebugSDP {
			fmt.Printf("STREAM_HANDSHAKE_FAIL caller=%v media=%s local=%d remote=%v tx=%d rx=%d auth=%d rej=%d err=%v\n",
				caller, e.ActiveKind(), e.active.port(), e.active.remote,
				e.Tx.Load(), e.Rx.Load(), e.Authenticated.Load(), e.Rejected.Load(), err)
		}
		conn.Close()
		return nil, errors.New("authenticated call handshake failed")
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}

func (e *Endpoint) ActiveKind() string {
	if e.active == e.video {
		return "video"
	}
	return "audio"
}

func (e *Endpoint) Tuning() Tuning {
	return e.tuning
}

func (e *Endpoint) keepaliveCompanionAudio() {
	go func() {
		buf := make([]byte, 2048)
		for {
			if _, _, err := e.audio.socket.ReadFromUDP(buf); err != nil {
				return
			}
		}
	}()
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-e.done:
			return
		case <-t.C:
			e.audio.writeMu.Lock()
			_ = e.audio.sendLocked(e.done, []byte{0xf8, 0xff, 0xfe}, nil)
			e.audio.writeMu.Unlock()
		}
	}
}

func writeFull(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

func (e *Endpoint) keepalive() {
	t := time.NewTicker(40 * time.Millisecond)
	defer t.Stop()
	dummy := []byte{0xf8, 0xff, 0xfe}
	if e.active == e.video {
		// Minimal VP8 keyframe-header-like keepalive payload when carrying tunnel on m=video.
		dummy = []byte{0x10, 0x00, 0x00, 0x9d, 0x01, 0x2a, 0x00, 0x01, 0x00, 0x01}
	}
	for {
		select {
		case <-e.done:
			return
		case <-t.C:
			e.active.writeMu.Lock()
			if time.Since(e.active.lastWrite) > 60*time.Millisecond {
				_ = e.active.sendLocked(e.done, dummy, &e.Tx)
			}
			e.active.writeMu.Unlock()
		}
	}
}

func (e *Endpoint) WriteTo(p []byte, addr net.Addr) (int, error) {
	if len(p) > 1350 || e.active == nil || e.active.remote == nil || addr.String() != e.active.remote.String() {
		return 0, errors.New("invalid call packet destination or size")
	}
	e.active.writeMu.Lock()
	defer e.active.writeMu.Unlock()
	var nonce [24]byte
	copy(nonce[:16], e.noncePrefix[:])
	binary.BigEndian.PutUint64(nonce[16:], e.nonceCounter)
	e.nonceCounter++
	payload := append(append([]byte{}, prefix...), nonce[:]...)
	payload = e.seal.Seal(payload, nonce[:], p, prefix)
	if err := e.active.sendLocked(e.done, payload, &e.Tx); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (e *Endpoint) ReadFrom(p []byte) (int, net.Addr, error) {
	buffer := make([]byte, 4096)
	for {
		n, source, err := e.active.socket.ReadFromUDP(buffer)
		if err != nil {
			return 0, nil, err
		}
		if !source.IP.Equal(e.active.remote.IP) {
			continue
		}
		e.Rx.Add(1)
		raw, err := e.active.in.DecryptRTP(nil, buffer[:n], nil)
		if err != nil {
			if e.tuning.DebugSDP && e.Rx.Load() <= 3 {
				fmt.Printf("SRTP_DECRYPT_FAIL rx=%d len=%d err=%v\n", e.Rx.Load(), n, err)
			}
			if e.Authenticated.Load() == 0 && e.NonTunnelAudio.Add(1) >= 12 {
				return 0, nil, errors.New("media relay transcoding or SRTP mismatch")
			}
			continue
		}
		var packet rtp.Packet
		if err := packet.Unmarshal(raw); err != nil {
			if e.tuning.DebugSDP && e.Rx.Load() <= 3 {
				fmt.Printf("RTP_UNMARSHAL_FAIL rx=%d len=%d err=%v\n", e.Rx.Load(), len(raw), err)
			}
			continue
		}
		b := packet.Payload
		if len(b) < 3+24+16 || !bytes.Equal(b[:3], prefix) {
			if e.tuning.DebugSDP && e.Rx.Load() <= 3 {
				fmt.Printf("RTP_NON_TUNNEL rx=%d pt=%d len=%d\n", e.Rx.Load(), packet.PayloadType, len(b))
			}
			if len(b) >= 12 && e.Authenticated.Load() == 0 && e.NonTunnelAudio.Add(1) >= 12 {
				return 0, nil, errors.New("media relay transcoding detected")
			}
			continue
		}
		plain, err := e.open.Open(nil, b[3:27], b[27:], prefix)
		if err != nil {
			e.Rejected.Add(1)
			if e.Authenticated.Load() == 0 && e.NonTunnelAudio.Add(1) >= 12 {
				return 0, nil, errors.New("peer authentication mismatch")
			}
			continue
		}
		if len(plain) > len(p) {
			return 0, nil, io.ErrShortBuffer
		}
		copy(p, plain)
		e.Authenticated.Add(1)
		return len(plain), e.active.remote, nil
	}
}

func (e *Endpoint) Close() error {
	var err error
	e.closeOnce.Do(func() {
		close(e.done)
		if e.audio != nil {
			err = e.audio.socket.Close()
		}
		if e.video != nil {
			if e2 := e.video.socket.Close(); err == nil {
				err = e2
			}
		}
	})
	return err
}

func (e *Endpoint) LocalAddr() net.Addr {
	return e.active.socket.LocalAddr()
}

func (e *Endpoint) SetDeadline(t time.Time) error {
	return e.active.socket.SetDeadline(t)
}

func (e *Endpoint) SetReadDeadline(t time.Time) error {
	return e.active.socket.SetReadDeadline(t)
}

func (e *Endpoint) SetWriteDeadline(t time.Time) error {
	return e.active.socket.SetWriteDeadline(t)
}

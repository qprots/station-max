package callmedia

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"time"
)

func TestParseAndAnswerSDPVariants(t *testing.T) {
	t.Run("audio only", func(t *testing.T) {
		ep, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaAudio})
		if err != nil {
			t.Fatal(err)
		}
		defer ep.Close()
		sdp := ep.SDP(1, true)
		remote, err := ParseSDP(sdp)
		if err != nil {
			t.Fatalf("ParseSDP: %v", err)
		}
		if remote.Audio == nil || remote.Video != nil || remote.PayloadType != 96 {
			t.Fatalf("unexpected remote: %+v", remote)
		}
	})

	t.Run("video only", func(t *testing.T) {
		ep, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaVideo})
		if err != nil {
			t.Fatal(err)
		}
		defer ep.Close()
		sdp := ep.SDP(2, true)
		if !strings.Contains(sdp, "m=video ") || strings.Contains(sdp, "m=audio ") {
			t.Fatalf("unexpected video SDP:\n%s", sdp)
		}
		remote, err := ParseSDP(sdp)
		if err != nil {
			t.Fatalf("ParseSDP: %v", err)
		}
		if remote.Video == nil || remote.Audio != nil || remote.PayloadType != 98 {
			t.Fatalf("unexpected remote: %+v", remote)
		}
	})

	t.Run("audio+video with zeroed video fallback", func(t *testing.T) {
		ep, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaAudioVideo})
		if err != nil {
			t.Fatal(err)
		}
		defer ep.Close()
		offer := ep.SDP(1, true)
		// Simulate SBC setting video port to 0.
		zeroed := strings.Replace(offer, "m=video "+strings.Split(strings.Split(offer, "m=video ")[1], " ")[0], "m=video 0", 1)
		remote, err := ParseSDP(zeroed)
		if err != nil {
			t.Fatalf("ParseSDP zeroed video: %v", err)
		}
		if !remote.Audio.usable() || remote.Video == nil || remote.Video.usable() {
			t.Fatalf("expected usable audio and unusable video: audio=%+v video=%+v", remote.Audio, remote.Video)
		}
		ansEp, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaAudio})
		if err != nil {
			t.Fatal(err)
		}
		defer ansEp.Close()
		ans := ansEp.AnswerSDP(remote)
		if !strings.Contains(ans, "m=video 0 ") || !strings.Contains(ans, "m=audio ") {
			t.Fatalf("AnswerSDP should keep m=video 0:\n%s", ans)
		}
	})

	t.Run("SAVPF support and redaction", func(t *testing.T) {
		ep, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaVideo})
		if err != nil {
			t.Fatal(err)
		}
		defer ep.Close()
		sdp := strings.ReplaceAll(ep.SDP(3, true), "RTP/SAVP", "RTP/SAVPF")
		remote, err := ParseSDP(sdp)
		if err != nil || !remote.Video.usable() || remote.Video.Protocol != "RTP/SAVPF" {
			t.Fatalf("expected RTP/SAVPF video to parse, got err=%v remote=%+v", err, remote)
		}
		redacted := RedactSDP(sdp)
		if !strings.Contains(redacted, "inline:<REDACTED>") {
			t.Fatalf("RedactSDP failed:\n%s", redacted)
		}
	})
}

func TestLoopbackStreamOverVideoAndAV(t *testing.T) {
	for _, mode := range []MediaMode{MediaVideo, MediaAudioVideo} {
		t.Run(string(mode), func(t *testing.T) {
			tuning := Tuning{
				Media:  mode,
				Pacing: 0,
				MTU:    1200,
				Window: 256,
			}
			callerEp, err := NewWithTuning("127.0.0.1", tuning)
			if err != nil {
				t.Fatal(err)
			}
			defer callerEp.Close()

			offerRemote, err := ParseSDP(callerEp.SDP(1, true))
			if err != nil {
				t.Fatal(err)
			}

			calleeEp, err := NewWithTuning("127.0.0.1", tuning)
			if err != nil {
				t.Fatal(err)
			}
			defer calleeEp.Close()

			answerRemote, err := ParseSDP(calleeEp.AnswerSDP(offerRemote))
			if err != nil {
				t.Fatal(err)
			}

			key := make([]byte, 32)
			_, _ = rand.Read(key)
			sessionID := "0123456789abcdef0123456789abcdef"

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			calleeConnCh := make(chan io.ReadWriteCloser, 1)
			calleeErrCh := make(chan error, 1)
			go func() {
				c, e := calleeEp.Stream(ctx, offerRemote, key, sessionID, false)
				calleeConnCh <- c
				calleeErrCh <- e
			}()

			callerConn, err := callerEp.Stream(ctx, answerRemote, key, sessionID, true)
			if err != nil {
				t.Fatalf("caller Stream: %v", err)
			}
			defer callerConn.Close()
			if callerEp.ActiveKind() != "video" {
				t.Fatalf("expected active kind video, got %s", callerEp.ActiveKind())
			}

			if err := <-calleeErrCh; err != nil {
				t.Fatalf("callee Stream: %v", err)
			}
			calleeConn := <-calleeConnCh
			defer calleeConn.Close()

			payload := make([]byte, 64*1024)
			for i := range payload {
				payload[i] = byte(i * 31)
			}
			errCh := make(chan error, 1)
			go func() {
				var sz [4]byte
				binary.BigEndian.PutUint32(sz[:], uint32(len(payload)))
				if _, e := callerConn.Write(sz[:]); e != nil {
					errCh <- e
					return
				}
				_, e := callerConn.Write(payload)
				errCh <- e
			}()

			var sz [4]byte
			if _, err := io.ReadFull(calleeConn, sz[:]); err != nil {
				t.Fatalf("read size: %v", err)
			}
			got := make([]byte, binary.BigEndian.Uint32(sz[:]))
			if _, err := io.ReadFull(calleeConn, got); err != nil {
				t.Fatalf("read payload: %v", err)
			}
			if err := <-errCh; err != nil {
				t.Fatalf("write payload: %v", err)
			}
			if !bytes.Equal(got, payload) {
				t.Fatal("payload mismatch over SRTP video stream")
			}
		})
	}
}

func TestFastFailOnTranscodedAudio(t *testing.T) {
	ep, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaAudio})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()

	peer, err := NewWithTuning("127.0.0.1", Tuning{Media: MediaAudio})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	offerRemote, err := ParseSDP(ep.SDP(1, true))
	if err != nil {
		t.Fatal(err)
	}
	answerRemote, err := ParseSDP(peer.AnswerSDP(offerRemote))
	if err != nil {
		t.Fatal(err)
	}

	peer.audio.remote = offerRemote.Address
	go func() {
		dummy := make([]byte, 48)
		for i := 0; i < 16; i++ {
			peer.audio.writeMu.Lock()
			_ = peer.audio.sendLocked(peer.done, dummy, &peer.Tx)
			peer.audio.writeMu.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
	}()

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	_, err = ep.Stream(ctx, answerRemote, key, "0123456789abcdef0123456789abcdef", true)
	if err == nil {
		t.Fatal("expected handshake failure on transcoded audio")
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("expected fast fail (<1.5s), took %v", elapsed)
	}
}

func TestParseSDPPicksOpusOverPCMUFirst(t *testing.T) {
	sdp := strings.Join([]string{
		"v=0",
		"o=- 1 1 IN IP4 37.140.180.171",
		"s=-",
		"c=IN IP4 37.140.180.171",
		"t=0 0",
		"m=audio 46404 RTP/SAVP 0 8 96 100",
		"a=rtpmap:0 PCMU/8000",
		"a=rtpmap:8 PCMA/8000",
		"a=rtpmap:96 OPUS/48000/2",
		"a=rtpmap:100 telephone-event/48000",
		"a=crypto:7 AES_CM_128_HMAC_SHA1_80 inline:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"",
	}, "\r\n")
	remote, err := ParseSDP(sdp)
	if err != nil {
		t.Fatalf("ParseSDP: %v", err)
	}
	if remote.Audio == nil || remote.Audio.PayloadType != 96 {
		t.Fatalf("expected Opus PT 96 even when PCMU 0 is listed first, got %+v", remote.Audio)
	}
	ep, err := NewWithTuning("192.168.20.158", Tuning{Media: MediaAudio})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	ans := ep.AnswerSDP(remote)
	if !strings.Contains(ans, "m=audio ") || !strings.Contains(ans, " RTP/SAVP 96\r\n") {
		t.Fatalf("AnswerSDP should answer with PT 96, got:\n%s", ans)
	}
	if !remote.Audio.HasOpus() {
		t.Fatal("expected HasOpus() == true")
	}
	pcmuOnly, err := ParseSDP(strings.ReplaceAll(sdp, "a=rtpmap:96 OPUS/48000/2\r\n", ""))
	if err != nil {
		t.Fatalf("ParseSDP PCMU only: %v", err)
	}
	if pcmuOnly.Audio.HasOpus() {
		t.Fatal("expected HasOpus() == false when only PCMU/PCMA offered")
	}
}

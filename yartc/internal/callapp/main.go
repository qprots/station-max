package callapp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"yartc/internal/callauth"
	"yartc/internal/callmedia"
	"yartc/internal/callsip"
	"yartc/internal/proxy"
)

type config struct {
	SIP        callsip.Credentials `json:"sip"`
	PairingKey string              `json:"pairing_key"`
	CAFile     string              `json:"ca_file,omitempty"`
	Listen     string              `json:"listen,omitempty"`
	ReplayFile string              `json:"replay_file,omitempty"`
	Outbound   proxy.ExitConfig    `json:"outbound,omitempty"`
	Cloud      json.RawMessage     `json:"cloud,omitempty"`
	Speaker    string              `json:"speaker,omitempty"`
}

func Run(parent context.Context, args []string) error {
	fs := flag.NewFlagSet("yartc", flag.ContinueOnError)
	role := fs.String("role", "caller", "caller or exit")
	file := fs.String("config", "", "private local configuration")
	routeFile := fs.String("route-file", "", "private fresh ATS directive for an existing own call")
	expectedFile := fs.String("expected-call-file", "", "lab only: accept only this pre-agreed own call ID")
	seconds := fs.Int("seconds", 600, "bounded execution lifetime")
	once := fs.Bool("once", false, "exit after the first authorized call")
	dropUID := fs.Int("drop-uid", 0, "root manager only: drop to a dedicated UID before opening sockets")
	readyFile := fs.String("ready-file", "", "optional readiness marker")
	mediaFlag := fs.String("media", "", "media mode override: audio, video, or av")
	pacingMS := fs.Int("pacing-ms", -1, "RTP pacing interval in milliseconds (0 disables)")
	mtuFlag := fs.Int("mtu", 0, "KCP MTU override (300..1300)")
	wndFlag := fs.Int("wnd", 0, "KCP window size override (16..2048)")
	debugSDP := fs.Bool("debug-sdp", false, "log redacted SDP offers and answers")
	if err := fs.Parse(args); err != nil {
		return err
	}
	tuning := callmedia.TuningFromEnv()
	if *mediaFlag != "" {
		switch strings.ToLower(strings.TrimSpace(*mediaFlag)) {
		case "audio":
			tuning.Media = callmedia.MediaAudio
		case "video":
			tuning.Media = callmedia.MediaVideo
		case "av":
			tuning.Media = callmedia.MediaAudioVideo
		default:
			return errors.New("invalid --media mode (expected audio, video, or av)")
		}
	}
	if *pacingMS >= 0 {
		tuning.Pacing = time.Duration(*pacingMS) * time.Millisecond
	}
	if *mtuFlag > 0 {
		tuning.MTU = *mtuFlag
	}
	if *wndFlag > 0 {
		tuning.Window = *wndFlag
	}
	if *debugSDP {
		tuning.DebugSDP = true
	}
	if *file == "" || (*role != "caller" && *role != "exit") || *seconds < 1 || *seconds > 86400 {
		return errors.New("invalid call parameters")
	}
	b, err := os.ReadFile(*file)
	if cached, ok := parent.Value(configKey{}).([]byte); ok {
		b = cached
		err = nil
	}
	if err != nil || len(b) > 65536 {
		return errors.New("private configuration unavailable")
	}
	var cfg config
	if json.Unmarshal(b, &cfg) != nil {
		return errors.New("invalid private configuration")
	}
	key, err := base64.StdEncoding.DecodeString(cfg.PairingKey)
	if err != nil || len(key) != 32 {
		return errors.New("invalid pairing key")
	}
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:1088"
	}
	if cfg.ReplayFile == "" {
		cfg.ReplayFile = filepath.Join(filepath.Dir(*file), "accepted-calls.private.json")
	}
	if *dropUID != 0 {
		if *role != "exit" {
			return errors.New("privilege drop is restricted to the exit")
		}
		if err = DropPrivileges(*dropUID); err != nil {
			return err
		}
	}
	var tlsConfig *tls.Config
	if cfg.CAFile != "" {
		b, err = os.ReadFile(cfg.CAFile)
		if err != nil {
			return errors.New("local CA bundle unavailable")
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(b) {
			return errors.New("local CA bundle invalid")
		}
		tlsConfig = &tls.Config{RootCAs: pool}
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(*seconds)*time.Second)
	defer cancel()
	client, err := callsip.Dial(ctx, cfg.SIP, tlsConfig)
	if err != nil {
		return err
	}
	defer client.Shutdown()
	emit(parent, "SIP_REGISTERED")
	if *role == "caller" {
		var route callsip.Route
		if *routeFile != "" {
			b, err = os.ReadFile(*routeFile)
			if err != nil || len(b) > 16384 || json.Unmarshal(b, &route) != nil {
				return errors.New("fresh own call route unavailable")
			}
		} else {
			route, err = createOwnRoute(ctx, cfg, key)
			if err != nil {
				return err
			}
			emit(parent, "OWN_CALL_ROUTE_READY")
		}
		ep, err := newEndpoint(tuning)
		if err != nil {
			return err
		}
		defer ep.Close()
		offer := ep.SDP(1, true)
		if tuning.DebugSDP {
			fmt.Println("OFFER_SDP_LOCAL:\n" + callmedia.RedactSDP(offer))
		}
		dialog, answer, err := client.Invite(ctx, route, []byte(offer))
		if err != nil {
			return err
		}
		if tuning.DebugSDP {
			fmt.Println("ANSWER_SDP_REMOTE:\n" + callmedia.RedactSDP(string(answer)))
		}
		remote, err := callmedia.ParseSDP(string(answer))
		if err != nil {
			return err
		}
		emit(parent, "OWN_CALL_ESTABLISHED")
		return serveMedia(ctx, client, dialog, ep, remote, key, route.CallID, true, cfg.Listen, *readyFile, cfg.Outbound)
	}
	if *readyFile != "" {
		if err = os.WriteFile(*readyFile, []byte("registered"), 0600); err != nil {
			return err
		}
		defer os.Remove(*readyFile)
	}
	guard := callauth.ReplayGuard{Path: cfg.ReplayFile}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	emit(ctx, "EXIT_READY")
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-client.Done():
			return errors.New("SIP connection closed")
		case <-ticker.C:
			if err = client.Register(ctx, 60); err != nil {
				return err
			}
		case message := <-client.Requests():
			if message.Method == "OPTIONS" {
				_ = client.Response(message, 200, "OK", "", nil)
				continue
			}
			if message.Method != "INVITE" {
				continue
			}
			id := message.Header("x-call-id")
			allowed := false
			if *expectedFile != "" {
				var route callsip.Route
				b, e := os.ReadFile(*expectedFile)
				allowed = e == nil && len(b) < 16384 && json.Unmarshal(b, &route) == nil && id == route.CallID && id != ""
			} else {
				allowed = guard.Accept(key, id, time.Now())
			}
			if !allowed {
				_ = client.Response(message, 486, "Busy Here", "", nil)
				continue
			}
			if tuning.DebugSDP {
				fmt.Println("OFFER_SDP_REMOTE:\n" + callmedia.RedactSDP(string(message.Body)))
			}
			remote, e := callmedia.ParseSDP(string(message.Body))
			if e != nil {
				_ = client.Response(message, 488, "Not Acceptable Here", "", nil)
				continue
			}
			exitTuning := exitTuningForOffer(tuning, remote)
			if exitTuning.Media == callmedia.MediaAudio && (remote.Audio == nil || !remote.Audio.HasOpus()) {
				if tuning.DebugSDP {
					fmt.Println("EXIT_CALL_REJECTED no opus codec in offer (488)")
				}
				_ = client.Response(message, 488, "Not Acceptable Here", "", nil)
				continue
			}
			ep, e := newEndpoint(exitTuning)
			if e != nil {
				return e
			}
			answer := ep.AnswerSDP(remote)
			if tuning.DebugSDP {
				fmt.Println("ANSWER_SDP_LOCAL:\n" + callmedia.RedactSDP(answer))
			}
			dialog, e := client.Accept(message, []byte(answer))
			if e != nil {
				ep.Close()
				return e
			}
			if tuning.DebugSDP {
				fmt.Printf("EXIT_CALL_ACCEPTED id=%q remote=%v\n", id, remote.Address)
			}
			emit(ctx, "OWN_PROXY_CALL_ACCEPTED")
			e = serveMedia(ctx, client, dialog, ep, remote, key, id, false, cfg.Listen, "", cfg.Outbound)
			ep.Close()
			if tuning.DebugSDP && e != nil {
				fmt.Printf("EXIT_CALL_ENDED err=%v\n", e)
			}
			if e != nil && ctx.Err() == nil {
				emit(ctx, "CALL_SESSION_ENDED")
			}
			if *once {
				return nil
			}
		}
	}
}
func exitTuningForOffer(base callmedia.Tuning, remote callmedia.Remote) callmedia.Tuning {
	out := base
	hasAudio := remote.Audio != nil && remote.Audio.Port > 0
	hasVideo := remote.Video != nil && remote.Video.Port > 0
	switch {
	case hasAudio && hasVideo:
		out.Media = callmedia.MediaAudioVideo
	case hasVideo:
		out.Media = callmedia.MediaVideo
	default:
		out.Media = callmedia.MediaAudio
	}
	return out
}

func newEndpoint(tuning callmedia.Tuning) (*callmedia.Endpoint, error) {
	route, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil, errors.New("local route unavailable")
	}
	ip := route.LocalAddr().(*net.UDPAddr).IP.String()
	route.Close()
	return callmedia.NewWithTuning(ip, tuning)
}
func serveMedia(parent context.Context, client *callsip.Client, dialog *callsip.Dialog, ep *callmedia.Endpoint, remote callmedia.Remote, key []byte, id string, caller bool, listen, ready string, outbound proxy.ExitConfig) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		if e := dialog.Hangup(cleanup); e == nil {
			emit(ctx, "CALL_CLOSED")
		}
		ep.Close()
	}()
	go func() {
		err := dialog.Serve(ctx)
		if ep != nil && ep.Tuning().DebugSDP && ctx.Err() == nil {
			fmt.Printf("DIALOG_ENDED caller=%v err=%v\n", caller, err)
		}
		cancel()
	}()
	stream, err := ep.Stream(ctx, remote, key, id, caller)
	if err != nil {
		return err
	}
	defer stream.Close()
	session, err := proxy.Session(stream, caller)
	if err != nil {
		return err
	}
	defer session.Close()
	emit(ctx, "CALL_TRANSPORT_AUTHENTICATED")
	emit(ctx, "CALL_MEDIA", ep.ActiveKind())
	if !caller {
		return proxy.ServeExitWith(ctx, session, outbound)
	}
	host, _, err := net.SplitHostPort(listen)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("SOCKS must listen on loopback")
	}
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	if ready != "" {
		if err = os.WriteFile(ready, []byte(listener.Addr().String()), 0600); err != nil {
			return err
		}
		defer os.Remove(ready)
	}
	emit(ctx, "SOCKS_PROXY_READY", listener.Addr().String())
	return proxy.ServeSOCKS(ctx, listener, session)
}

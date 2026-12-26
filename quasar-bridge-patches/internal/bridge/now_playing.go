package bridge

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	response "github.com/freequasar/quasar-go-genproto/proto/alice/protos/api/alicekit/events/alice_response"
)

// nowPlayingPath is read by station-ledd as the LED visualizer title.
// The Yandex io.sdk MediaSession leaves title/artist empty, while the
// audio_play directive contains metadata.title and metadata.subtitle.
var nowPlayingPath = "/data/adb/ledd/now_playing"

func nowPlayingDisplay(title, subtitle string) string {
	title = strings.TrimSpace(title)
	subtitle = strings.TrimSpace(subtitle)
	if title == "" && subtitle == "" {
		return ""
	}
	if title == "" {
		return subtitle
	}
	if subtitle == "" {
		return title
	}
	if strings.Contains(strings.ToLower(title), strings.ToLower(subtitle)) {
		return title
	}
	return title + " - " + subtitle
}

func writeNowPlayingFile(display string) {
	display = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(display, "\n", " "), "\r", " "))
	dir := filepath.Dir(nowPlayingPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		slog.Warn("now_playing_mkdir_failed", "error", err)
		return
	}
	tmp := nowPlayingPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(display+"\n"), 0644); err != nil {
		slog.Warn("now_playing_write_failed", "error", err)
		return
	}
	_ = os.Chmod(tmp, 0644)
	if err := os.Rename(tmp, nowPlayingPath); err != nil {
		slog.Warn("now_playing_rename_failed", "error", err)
	}
}

func updateNowPlayingFromMeta(title, subtitle string) {
	display := nowPlayingDisplay(title, subtitle)
	if display == "" {
		return
	}
	writeNowPlayingFile(display)
	slog.Info("now_playing", "display", display, "title", strings.TrimSpace(title), "subtitle", strings.TrimSpace(subtitle))
}

// ObserveNowPlaying updates the LED now-playing file from audio_play metadata
// in a server Alice response. It also clears the title on explicit stop /
// clear_queue responses.
func ObserveNowPlaying(r *response.TAliceResponseProto) {
	if r == nil || r.GetResponse() == nil {
		return
	}
	stop := false
	for _, d := range r.GetResponse().GetDirectives() {
		if d == nil {
			continue
		}
		if isAudioPlayDirective(d) {
			payload, _, ok := inspectDirectivePayloadMap(d)
			if !ok {
				continue
			}
			meta, _ := payload["metadata"].(map[string]any)
			title, _ := meta["title"].(string)
			subtitle, _ := meta["subtitle"].(string)
			if strings.TrimSpace(title) != "" || strings.TrimSpace(subtitle) != "" {
				updateNowPlayingFromMeta(title, subtitle)
				return
			}
		}
		if isAudioSessionStopDirective(d) {
			stop = true
		}
	}
	if stop {
		writeNowPlayingFile("")
		slog.Info("now_playing_cleared")
	}
}

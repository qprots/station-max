package bridge

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	response "github.com/freequasar/quasar-go-genproto/proto/alice/protos/api/alicekit/events/alice_response"
)

// nowPlayingPath is read by station-ledd as the LED visualizer title.
// The Yandex io.sdk MediaSession leaves title/artist empty, while the
// audio_play directive contains metadata.title and metadata.subtitle.
var nowPlayingPath = "/data/adb/ledd/now_playing"
var nowPlayingDurationPath = "/data/adb/ledd/now_playing_duration"
var nowPlayingCoverPath = "/data/adb/ledd/now_playing_cover"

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

func writeNowPlayingDuration(durationMS int64) {
	content := ""
	if durationMS > 0 {
		content = strconv.FormatInt(durationMS, 10) + "\n"
	}
	dir := filepath.Dir(nowPlayingDurationPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		slog.Warn("now_playing_duration_mkdir_failed", "error", err)
		return
	}
	tmp := nowPlayingDurationPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		slog.Warn("now_playing_duration_write_failed", "error", err)
		return
	}
	_ = os.Chmod(tmp, 0644)
	if err := os.Rename(tmp, nowPlayingDurationPath); err != nil {
		slog.Warn("now_playing_duration_rename_failed", "error", err)
	}
}

func writeNowPlayingCover(coverURL string) {
	coverURL = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(coverURL, "\n", " "), "\r", " "))
	content := ""
	if coverURL != "" {
		content = coverURL + "\n"
	}
	dir := filepath.Dir(nowPlayingCoverPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		slog.Warn("now_playing_cover_mkdir_failed", "error", err)
		return
	}
	tmp := nowPlayingCoverPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		slog.Warn("now_playing_cover_write_failed", "error", err)
		return
	}
	_ = os.Chmod(tmp, 0644)
	if err := os.Rename(tmp, nowPlayingCoverPath); err != nil {
		slog.Warn("now_playing_cover_rename_failed", "error", err)
	}
}

func updateNowPlayingFull(title, subtitle string, durationMS int64, coverURL string) {
	display := nowPlayingDisplay(title, subtitle)
	if display == "" {
		return
	}
	coverURL = strings.TrimSpace(coverURL)
	writeNowPlayingFile(display)
	writeNowPlayingDuration(durationMS)
	writeNowPlayingCover(coverURL)
	slog.Info("now_playing", "display", display, "title", strings.TrimSpace(title), "subtitle", strings.TrimSpace(subtitle), "duration_ms", durationMS, "has_cover", coverURL != "")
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
			coverURL, _ := meta["art_image_url"].(string)
			if strings.TrimSpace(title) != "" || strings.TrimSpace(subtitle) != "" {
				var durationMS int64
				if stream, ok := payload["stream"].(map[string]any); ok {
					switch v := stream["duration_ms"].(type) {
					case float64:
						durationMS = int64(v)
					case int64:
						durationMS = v
					case int:
						durationMS = int64(v)
					case string:
						if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
							durationMS = n
						}
					}
				}
				updateNowPlayingFull(title, subtitle, durationMS, coverURL)
				return
			}
		}
		if isAudioSessionStopDirective(d) {
			stop = true
		}
	}
	if stop {
		writeNowPlayingFile("")
		writeNowPlayingDuration(0)
		writeNowPlayingCover("")
		slog.Info("now_playing_cleared")
	}
}

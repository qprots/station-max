package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParsePlayerDescription(t *testing.T) {
	cases := []struct {
		desc                 string
		title, artist, album string
	}{
		{"Track, Artist, Album", "Track", "Artist", "Album"},
		{"Track, Artist, null", "Track", "Artist", ""},
		{"Track, null, null", "Track", "", ""},
		{"null, null, null", "", "", ""},
		{"Single Title", "Single Title", "", ""},
	}
	for _, tc := range cases {
		title, artist, album := parsePlayerDescription(tc.desc)
		if title != tc.title || artist != tc.artist || album != tc.album {
			t.Errorf("parsePlayerDescription(%q) = %q,%q,%q; want %q,%q,%q", tc.desc, title, artist, album, tc.title, tc.artist, tc.album)
		}
	}
}

func TestParseNowPlayingDisplay(t *testing.T) {
	title, artist := parseNowPlayingDisplay("Somebody's Watching Me - Chico Rose")
	if title != "Somebody's Watching Me" || artist != "Chico Rose" {
		t.Fatalf("got %q / %q", title, artist)
	}
	title, artist = parseNowPlayingDisplay("Single")
	if title != "Single" || artist != "" {
		t.Fatalf("got %q / %q", title, artist)
	}
}

func TestParseAudioPlaybackPackage(t *testing.T) {
	dump := "Audio playback (lastly played comes first)\n  uid=10016 packages=com.yandex.io.sdk \n"
	if got := parseAudioPlaybackPackage(dump); got != "com.yandex.io.sdk" {
		t.Fatalf("audio top = %q", got)
	}
}

func TestParseMediaSessionsYandexFallback(t *testing.T) {
	dir := t.TempDir()
	oldNP, oldDur, oldCover := nowPlayingPath, nowPlayingDurPath, nowPlayingCoverPath
	nowPlayingPath = filepath.Join(dir, "now_playing")
	nowPlayingDurPath = filepath.Join(dir, "now_playing_duration")
	nowPlayingCoverPath = filepath.Join(dir, "now_playing_cover")
	defer func() {
		nowPlayingPath, nowPlayingDurPath, nowPlayingCoverPath = oldNP, oldDur, oldCover
	}()
	if err := os.WriteFile(nowPlayingPath, []byte("Wonderful Life - Hurts\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nowPlayingDurPath, []byte("305200\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nowPlayingCoverPath, []byte("//avatars.mds.yandex.net/cover.jpg\n"), 0644); err != nil {
		t.Fatal(err)
	}
	dump := `  Sessions Stack - have 3 sessions:
    DefaultMediaSession com.yandex.io.sdk/DefaultMediaSession (userId=0)
      package=com.yandex.io.sdk
      active=true
      state=PlaybackState {state=3, position=100000, buffered position=0, speed=1.0, updated=5000, actions=2, custom actions=[], active item id=-1, error=null}
      metadata:size=5, description=null, null, null

    A2dpMediaBrowserService com.android.bluetooth/A2dpMediaBrowserService (userId=0)
      package=com.android.bluetooth
      active=true
      state=null
      metadata:size=0, description=null
`
	sessions := parseMediaSessions(dump, 8000)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %#v", sessions)
	}
	s := sessions[0]
	if s.Package != playerYandexPkg || !s.Playing || s.PositionMS != 103000 {
		t.Fatalf("yandex session = %#v", s)
	}
	if s.Title != "Wonderful Life" || s.Artist != "Hurts" || s.DurationMS != 305200 {
		t.Fatalf("fallback metadata = %#v", s)
	}
	if s.CoverURL != "https://avatars.mds.yandex.net/cover.jpg" {
		t.Fatalf("fallback cover = %q", s.CoverURL)
	}
	if s.App != "Яндекс Музыка / Алиса" || s.State != "playing" {
		t.Fatalf("display fields = %#v", s)
	}
}

func TestParseMediaSessionsTrendyFallback(t *testing.T) {
	dir := t.TempDir()
	old := trendyPlaybackPath
	trendyPlaybackPath = filepath.Join(dir, "playback.json")
	defer func() { trendyPlaybackPath = old }()
	if err := os.WriteFile(trendyPlaybackPath, []byte(`{"index":0,"tracks":[{"title":"Fallback Track","artist":"Fallback Artist","duration":201,"cover":"https://cdn.example/cover.jpg"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	dump := `  Sessions Stack - have 1 sessions:
    MediaSession com.promodj.trendy/PlayerService (userId=0)
      package=com.promodj.trendy
      active=true
      state=PlaybackState {state=2, position=42000, buffered position=0, speed=1.0, updated=9000, actions=0, custom actions=[], active item id=-1, error=null}
      metadata:size=0, description=null
`
	sessions := parseMediaSessions(dump, 20000)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %#v", sessions)
	}
	s := sessions[0]
	if s.Title != "Fallback Track" || s.Artist != "Fallback Artist" || s.DurationMS != 201000 || s.CoverURL != "https://cdn.example/cover.jpg" {
		t.Fatalf("trendy fallback = %#v", s)
	}
	if s.PositionMS != 42000 {
		t.Fatalf("paused position must not extrapolate: %d", s.PositionMS)
	}
}

func TestSelectPlayerSession(t *testing.T) {
	sessions := []playerSessionInfo{
		{Package: "paused", StateCode: 2},
		{Package: "playing", StateCode: 3, Playing: true},
		{Package: "audio", StateCode: 2},
		{Package: "button", StateCode: 1, MediaButton: true},
	}
	if got := selectPlayerSession(sessions, "audio"); got != 2 {
		t.Fatalf("audio top pick = %d", got)
	}
	if got := selectPlayerSession(sessions, ""); got != 1 {
		t.Fatalf("playing pick = %d", got)
	}
	if got := selectPlayerSession([]playerSessionInfo{{Package: "x", StateCode: 1, MediaButton: true}}, ""); got != 0 {
		t.Fatalf("media button pick = %d", got)
	}
	if got := selectPlayerSession(nil, ""); got != -1 {
		t.Fatalf("empty pick = %d", got)
	}
}

func TestPlayerActionApplied(t *testing.T) {
	playing := playerStatus{HasSession: true, Package: playerYandexPkg, StateCode: 3, Playing: true}
	paused := playerStatus{HasSession: true, Package: playerYandexPkg, StateCode: 2, Playing: false}
	if !playerActionApplied("pause", playing, paused) || playerActionApplied("pause", playing, playing) {
		t.Fatal("pause predicate mismatch")
	}
	if !playerActionApplied("play", paused, playing) || playerActionApplied("play", paused, paused) {
		t.Fatal("play predicate mismatch")
	}
	if playerActionApplied("toggle", playing, playing) || !playerActionApplied("toggle", playing, paused) {
		t.Fatal("toggle predicate mismatch")
	}
	if !playerActionApplied("stop", playing, playerStatus{HasSession: true, StateCode: 1}) {
		t.Fatal("stop predicate mismatch")
	}
}

func TestParseStreamMusicVolume(t *testing.T) {
	dump := `- STREAM_MUSIC:
   Muted: false
   Min: 0
   Max: 100
   Current: 1 (earpiece): 60, 2 (speaker): 59, 8 (headphone): 59, 400 (hdmi): 59, 40000000 (default): 60
   Devices: speaker
- STREAM_ALARM:
   Max: 7
`
	level, max, ok := parseStreamMusicVolume(dump)
	if !ok || level != 59 || max != 100 {
		t.Fatalf("got level=%d max=%d ok=%v", level, max, ok)
	}
	if _, _, ok := parseStreamMusicVolume("- STREAM_ALARM:\n   Current: 2 (speaker): 5\n"); ok {
		t.Fatal("alarm stream must not match")
	}
}

func TestNormalizePlayerCoverURL(t *testing.T) {
	cases := map[string]string{
		"https://avatars.mds.yandex.net/cover.jpg":                            "https://avatars.mds.yandex.net/cover.jpg",
		"//avatars.mds.yandex.net/cover.jpg":                                  "https://avatars.mds.yandex.net/cover.jpg",
		"avatars.yandex.net/get-music-content/103235/f76c2f52.a.6905464-1/%%": "https://avatars.yandex.net/get-music-content/103235/f76c2f52.a.6905464-1/400x400",
		"  http://example.test/a.png\n":                                       "http://example.test/a.png",
		"javascript:alert(1)":                                                 "",
		"data:image/png;base64,AAAA":                                          "",
		"/relative/cover.jpg":                                                 "",
		"":                                                                    "",
	}
	for raw, want := range cases {
		if got := normalizePlayerCoverURL(raw); got != want {
			t.Errorf("normalizePlayerCoverURL(%q) = %q; want %q", raw, got, want)
		}
	}
}

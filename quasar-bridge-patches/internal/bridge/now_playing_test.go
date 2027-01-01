package bridge

import (
	"os"
	"path/filepath"
	"testing"

	directives "github.com/freequasar/quasar-go-genproto/proto/alice/protos/api/alicekit/directives"
	response "github.com/freequasar/quasar-go-genproto/proto/alice/protos/api/alicekit/events/alice_response"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestNowPlayingDisplay(t *testing.T) {
	cases := []struct {
		title, subtitle, want string
	}{
		{"Название", "Исполнитель", "Название - Исполнитель"},
		{"Название", "", "Название"},
		{"", "Исполнитель", "Исполнитель"},
		{"Исполнитель — Название", "Исполнитель", "Исполнитель — Название"},
		{"  ", " ", ""},
	}
	for _, c := range cases {
		if got := nowPlayingDisplay(c.title, c.subtitle); got != c.want {
			t.Fatalf("nowPlayingDisplay(%q,%q)=%q want %q", c.title, c.subtitle, got, c.want)
		}
	}
}

func TestObserveNowPlaying(t *testing.T) {
	old := nowPlayingPath
	oldDur := nowPlayingDurationPath
	oldCover := nowPlayingCoverPath
	dir := t.TempDir()
	nowPlayingPath = filepath.Join(dir, "now_playing")
	nowPlayingDurationPath = filepath.Join(dir, "now_playing_duration")
	nowPlayingCoverPath = filepath.Join(dir, "now_playing_cover")
	defer func() {
		nowPlayingPath = old
		nowPlayingDurationPath = oldDur
		nowPlayingCoverPath = oldCover
	}()

	payload, err := structpb.NewStruct(map[string]any{
		"metadata": map[string]any{
			"title":         "Трек",
			"subtitle":      "Артист",
			"art_image_url": "https://avatars.mds.yandex.net/cover.jpg",
		},
		"stream": map[string]any{"duration_ms": 123456},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := &response.TAliceResponseProto{Response: &response.TAliceResponseProto_TResponse{
		Directives: []*directives.TDirective{{
			Name:        "audio_play",
			PayloadType: &directives.TDirective_Payload{Payload: payload},
		}},
	}}
	ObserveNowPlaying(resp)
	data, err := os.ReadFile(nowPlayingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Трек - Артист\n" {
		t.Fatalf("now playing file = %q", data)
	}
	dur, err := os.ReadFile(nowPlayingDurationPath)
	if err != nil || string(dur) != "123456\n" {
		t.Fatalf("now playing duration = %q err=%v", dur, err)
	}
	cover, err := os.ReadFile(nowPlayingCoverPath)
	if err != nil || string(cover) != "https://avatars.mds.yandex.net/cover.jpg\n" {
		t.Fatalf("now playing cover = %q err=%v", cover, err)
	}

	// A new track without artwork must clear the previous cover.
	payloadNoCover, err := structpb.NewStruct(map[string]any{
		"metadata": map[string]any{"title": "Другой трек", "subtitle": "Другой артист"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ObserveNowPlaying(&response.TAliceResponseProto{Response: &response.TAliceResponseProto_TResponse{
		Directives: []*directives.TDirective{{
			Name:        "audio_play",
			PayloadType: &directives.TDirective_Payload{Payload: payloadNoCover},
		}},
	}})
	cover, err = os.ReadFile(nowPlayingCoverPath)
	if err != nil || string(cover) != "" {
		t.Fatalf("cover after track without artwork = %q err=%v", cover, err)
	}
	// Restore the cover-bearing directive so the stop check covers clearing it.
	ObserveNowPlaying(resp)

	stop := &response.TAliceResponseProto{Response: &response.TAliceResponseProto_TResponse{
		Directives: []*directives.TDirective{{Name: "clear_queue"}},
	}}
	ObserveNowPlaying(stop)
	data, err = os.ReadFile(nowPlayingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "\n" {
		t.Fatalf("cleared now playing file = %q", data)
	}
	dur, err = os.ReadFile(nowPlayingDurationPath)
	if err != nil || string(dur) != "" {
		t.Fatalf("cleared now playing duration = %q err=%v", dur, err)
	}
	cover, err = os.ReadFile(nowPlayingCoverPath)
	if err != nil || string(cover) != "" {
		t.Fatalf("cleared now playing cover = %q err=%v", cover, err)
	}
}

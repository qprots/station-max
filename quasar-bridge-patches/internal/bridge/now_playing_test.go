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
	nowPlayingPath = filepath.Join(t.TempDir(), "now_playing")
	defer func() { nowPlayingPath = old }()

	payload, err := structpb.NewStruct(map[string]any{
		"metadata": map[string]any{"title": "Трек", "subtitle": "Артист"},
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
}

package bridge

import "testing"

func TestLampaVoiceCommand(t *testing.T) {
	yes := []string{"открой лампу", "Алиса, открой лампу", "запусти лампу", "открой приложение лампу", "покажи лампу тв", "открой LAMPA", "открой приложение лампа"}
	for _, s := range yes {
		app, ok := SmartTubeAppCommand(s)
		if !ok || app != "lampa" {
			t.Fatalf("expected lampa for %q, got %q ok=%v", s, app, ok)
		}
	}
	no := []string{"включи лампу", "выключи лампу", "включи свет", "открой зону", "открой медиа"}
	for _, s := range no {
		app, ok := SmartTubeAppCommand(s)
		if ok && app == "lampa" {
			t.Fatalf("unexpected lampa for %q", s)
		}
	}
	if app, ok := SmartTubeAppCommand("открой зону"); !ok || app != "zona" {
		t.Fatalf("zona regression: %q %v", app, ok)
	}
}

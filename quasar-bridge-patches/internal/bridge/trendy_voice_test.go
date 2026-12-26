package bridge

import "testing"

func TestTrendyGenreCommand(t *testing.T) {
	yes := []string{
		"включи тренды драм",
		"Алиса, включи тренды техно",
		"включи тренды басс",
		"включи тренды драм, техно, басс",
		"включи техно в тренди",
		"включи на trendy бас",
		"тренды транса",
		"включи промодж хаус",
	}
	for _, s := range yes {
		if _, ok := TrendyGenreCommand(s); !ok {
			t.Fatalf("expected Trendy genre command for %q", s)
		}
	}
	no := []string{
		"включи техно",
		"включи музыку",
		"включи тренды",
		"открой Trendy",
		"тренды",
		"включи лампу",
	}
	for _, s := range no {
		if q, ok := TrendyGenreCommand(s); ok {
			t.Fatalf("unexpected Trendy genre command for %q: %q", s, q)
		}
	}
}

func TestTrendyStopCommand(t *testing.T) {
	if got := SmartTubeMediaCommand("стоп"); got != "stop" {
		t.Fatalf("стоп -> %q, want stop", got)
	}
	if got := SmartTubeMediaCommand("пауза"); got != "pause" {
		t.Fatalf("пауза -> %q, want pause", got)
	}
}

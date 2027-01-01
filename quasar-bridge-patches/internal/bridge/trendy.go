package bridge

import (
	"context"
	"strings"
)

// TrendyPlaybackController is implemented by the station TV controller when
// the Trendy app is available. It is optional so existing SmartTube doubles
// and tests do not need to implement Trendy commands.
type TrendyPlaybackController interface {
	CanPlayTrendy(text string) (query string, ok bool)
	PlayTrendy(ctx context.Context, query string) (string, error)
}

var (
	trendyMarkers = []string{"тренд", "trendy", "промодж", "promodj"}
	trendyFiller  = map[string]bool{
		"алиса": true, "пожалуйста": true,
		"включи": true, "включить": true, "поставь": true, "поставить": true,
		"запусти": true, "запустить": true, "проиграй": true, "проиграть": true,
		"сыграй": true, "вруби": true, "открой": true, "открыть": true,
		"покажи": true, "найди": true, "поищи": true,
		"тренды": true, "тренд": true, "тренди": true, "трендик": true,
		"трендах": true, "trendy": true, "промодж": true, "promodj": true,
		"жанр": true, "жанры": true, "стиль": true, "стили": true,
		"музыка": true, "музыку": true, "музыки": true,
		"на": true, "в": true, "во": true, "из": true,
		"приложение": true, "приложении": true, "и": true,
		"the": true, "play": true, "genre": true, "style": true,
	}
)

// TrendyGenreCommand recognizes "включи тренды техно" / "включи драм в Trendy"
// and returns the original text for VoiceCommandReceiver's genre normalizer.
// It deliberately does not match a bare "тренды" or "открой Trendy".
func TrendyGenreCommand(text string) (string, bool) {
	norm := cleanText(text)
	if norm == "" {
		return "", false
	}
	hasMarker := false
	for _, marker := range trendyMarkers {
		if strings.Contains(norm, marker) {
			hasMarker = true
			break
		}
	}
	if !hasMarker {
		return "", false
	}
	rest := 0
	for _, token := range strings.Fields(norm) {
		if trendyFiller[token] {
			continue
		}
		rest++
	}
	if rest == 0 {
		return "", false
	}
	return text, true
}

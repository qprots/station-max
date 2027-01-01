package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	neturl "net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	playerYandexPkg = "com.yandex.io.sdk"
	playerTrendyPkg = "com.promodj.trendy"
)

var (
	nowPlayingPath      = "/data/adb/ledd/now_playing"
	nowPlayingDurPath   = "/data/adb/ledd/now_playing_duration"
	nowPlayingCoverPath = "/data/adb/ledd/now_playing_cover"
	trendyPlaybackPath  = "/data/data/com.promodj.trendy/files/playback.json"

	rePlayerMediaButton = regexp.MustCompile(`Media button session is ([^/\s]+)/`)
	rePlayerSessionHdr  = regexp.MustCompile(`^\s{4}\S.*\(userId=\d+\)\s*$`)
	rePlayerState       = regexp.MustCompile(`state=PlaybackState \{state=(-?\d+), position=(-?\d+), buffered position=(-?\d+), speed=([0-9.]+), updated=(\d+), actions=(-?\d+)`)
	rePlayerVolume      = regexp.MustCompile(`volume is (\d+) in range \[(\d+)\.\.(\d+)\]`)
	rePlayerAudioVol    = regexp.MustCompile(`\(([^)]+)\):\s*(\d+)`)
)

type playerSessionInfo struct {
	Package     string  `json:"package"`
	App         string  `json:"app"`
	Title       string  `json:"title,omitempty"`
	Artist      string  `json:"artist,omitempty"`
	Album       string  `json:"album,omitempty"`
	CoverURL    string  `json:"coverUrl,omitempty"`
	State       string  `json:"state"`
	StateCode   int     `json:"stateCode"`
	StateLabel  string  `json:"stateLabel"`
	Playing     bool    `json:"playing"`
	Active      bool    `json:"active"`
	MediaButton bool    `json:"mediaButton,omitempty"`
	Selected    bool    `json:"selected,omitempty"`
	PositionMS  int64   `json:"positionMs"`
	DurationMS  int64   `json:"durationMs"`
	Speed       float64 `json:"speed"`
	Actions     int64   `json:"-"`
}

type playerStatus struct {
	OK         bool                `json:"ok"`
	HasSession bool                `json:"hasSession"`
	Package    string              `json:"package,omitempty"`
	App        string              `json:"app,omitempty"`
	Title      string              `json:"title,omitempty"`
	Artist     string              `json:"artist,omitempty"`
	Album      string              `json:"album,omitempty"`
	CoverURL   string              `json:"coverUrl,omitempty"`
	State      string              `json:"state,omitempty"`
	StateCode  int                 `json:"stateCode"`
	StateLabel string              `json:"stateLabel,omitempty"`
	Playing    bool                `json:"playing"`
	PositionMS int64               `json:"positionMs"`
	DurationMS int64               `json:"durationMs"`
	Speed      float64             `json:"speed"`
	Volume     int                 `json:"volume"`
	VolumeMax  int                 `json:"volumeMax"`
	Sessions   []playerSessionInfo `json:"sessions,omitempty"`
	Error      string              `json:"error,omitempty"`
}

type playerActionRequest struct {
	Action     string `json:"action"`
	PositionMS int64  `json:"positionMs"`
	OffsetMS   int64  `json:"offsetMs"`
	Level      *int   `json:"level"`
}

func playerAppName(pkg string) string {
	switch pkg {
	case playerYandexPkg:
		return "Яндекс Музыка / Алиса"
	case playerTrendyPkg:
		return "Trendy"
	case "org.smarttube.beta":
		return "SmartTube"
	case "mobi.zona":
		return "Zona TV"
	case "com.lazycatsoftware.lmd":
		return "LazyMedia Deluxe"
	case "top.rootu.lampa":
		return "LAMPA"
	case "com.spotify.tv.android":
		return "Spotify"
	case "com.yandex.tv.alice":
		return "Яндекс ТВ"
	case "ru.kinopoisk.yandex.tv":
		return "Кинопоиск"
	case "com.android.bluetooth":
		return "Bluetooth"
	case "":
		return "—"
	default:
		return pkg
	}
}

func playerStateCode(code int) string {
	switch code {
	case 1:
		return "stopped"
	case 2:
		return "paused"
	case 3:
		return "playing"
	case 4, 5:
		return "seeking"
	case 6:
		return "buffering"
	case 7:
		return "error"
	case 8:
		return "connecting"
	case 9, 10, 11:
		return "skipping"
	default:
		return "none"
	}
}

func playerStateLabel(code int) string {
	switch code {
	case 1:
		return "Остановлено"
	case 2:
		return "Пауза"
	case 3:
		return "Играет"
	case 4:
		return "Перемотка вперёд"
	case 5:
		return "Перемотка назад"
	case 6:
		return "Буферизация"
	case 7:
		return "Ошибка"
	case 8:
		return "Подключение"
	case 9, 10, 11:
		return "Переключение"
	default:
		return "Нет данных"
	}
}

func cleanPlayerField(s string) string {
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "null") || strings.EqualFold(s, "<null>") {
		return ""
	}
	return s
}

func parsePlayerDescription(desc string) (title, artist, album string) {
	desc = strings.TrimSpace(desc)
	for strings.HasSuffix(desc, ", null") {
		desc = strings.TrimSuffix(desc, ", null")
	}
	if desc == "" || strings.EqualFold(desc, "null") {
		return "", "", ""
	}
	parts := strings.SplitN(desc, ", ", 3)
	if len(parts) > 0 {
		title = cleanPlayerField(parts[0])
	}
	if len(parts) > 1 {
		artist = cleanPlayerField(parts[1])
	}
	if len(parts) > 2 {
		album = cleanPlayerField(parts[2])
	}
	return title, artist, album
}

func parseAudioPlaybackPackage(dump string) string {
	lines := strings.Split(dump, "\n")
	inSection := false
	for _, line := range lines {
		if strings.Contains(line, "Audio playback (lastly played comes first)") {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		trim := strings.TrimSpace(line)
		if trim == "" {
			break
		}
		if idx := strings.Index(trim, "packages="); idx >= 0 {
			rest := strings.TrimSpace(trim[idx+len("packages="):])
			if fields := strings.Fields(rest); len(fields) > 0 {
				return strings.Trim(fields[0], ",")
			}
		}
	}
	return ""
}

func readSmallText(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func parseNowPlayingDisplay(text string) (title, artist string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ""
	}
	if idx := strings.LastIndex(text, " - "); idx > 0 {
		title = strings.TrimSpace(text[:idx])
		artist = strings.TrimSpace(text[idx+3:])
		return title, artist
	}
	return text, ""
}

func readNowPlayingDurationMS() int64 {
	s := readSmallText(nowPlayingDurPath)
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func normalizePlayerCoverURL(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r", ""), "\n", ""))
	if raw == "" {
		return ""
	}
	// Yandex Music returns size-less avatar paths such as
	// "avatars.yandex.net/get-music-content/.../%%" without a scheme.
	raw = strings.ReplaceAll(raw, "%%", "400x400")
	lower := strings.ToLower(raw)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	} else if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		if u, err := neturl.Parse(raw); err != nil || u.Scheme != "" {
			return ""
		}
		raw = "https://" + raw
	}
	u, err := neturl.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

func readNowPlayingCoverURL() string {
	return normalizePlayerCoverURL(readSmallText(nowPlayingCoverPath))
}

func readTrendyPlaybackFallback() (title, artist string, durMS int64, coverURL string) {
	b, err := os.ReadFile(trendyPlaybackPath)
	if err != nil {
		return "", "", 0, ""
	}
	var snap struct {
		Index  int `json:"index"`
		Tracks []struct {
			Title      string `json:"title"`
			Artist     string `json:"artist"`
			Duration   int    `json:"duration"`
			Cover      string `json:"cover"`
			CoverLarge string `json:"coverLarge"`
		} `json:"tracks"`
	}
	if json.Unmarshal(b, &snap) != nil || snap.Index < 0 || snap.Index >= len(snap.Tracks) {
		return "", "", 0, ""
	}
	tr := snap.Tracks[snap.Index]
	cover := strings.TrimSpace(tr.CoverLarge)
	if cover == "" {
		cover = strings.TrimSpace(tr.Cover)
	}
	return strings.TrimSpace(tr.Title), strings.TrimSpace(tr.Artist), int64(tr.Duration) * 1000, normalizePlayerCoverURL(cover)
}

func parseMediaSessions(dump string, uptimeMS int64) []playerSessionInfo {
	mediaButtonPkg := ""
	if m := rePlayerMediaButton.FindStringSubmatch(dump); len(m) > 1 {
		mediaButtonPkg = strings.TrimSpace(m[1])
	}
	var sessions []playerSessionInfo
	var cur *playerSessionInfo
	flush := func() {
		if cur != nil && cur.Package != "" {
			sessions = append(sessions, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(dump, "\n") {
		if rePlayerSessionHdr.MatchString(line) {
			flush()
			cur = &playerSessionInfo{Speed: 1}
			continue
		}
		if cur == nil {
			continue
		}
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "package=") {
			cur.Package = strings.TrimSpace(strings.TrimPrefix(trim, "package="))
		} else if trim == "active=true" {
			cur.Active = true
		} else if strings.HasPrefix(trim, "state=PlaybackState {") {
			if m := rePlayerState.FindStringSubmatch(trim); len(m) > 0 {
				cur.StateCode, _ = strconv.Atoi(m[1])
				pos, _ := strconv.ParseInt(m[2], 10, 64)
				cur.Speed, _ = strconv.ParseFloat(m[4], 64)
				updated, _ := strconv.ParseInt(m[5], 10, 64)
				cur.Actions, _ = strconv.ParseInt(m[6], 10, 64)
				cur.PositionMS = pos
				if cur.StateCode == 3 && cur.Speed > 0 && updated > 0 && uptimeMS > updated {
					cur.PositionMS = pos + int64(math.Round(float64(uptimeMS-updated)*cur.Speed))
				}
				if cur.PositionMS < 0 {
					cur.PositionMS = 0
				}
			}
		} else if strings.Contains(trim, "metadata:") {
			if idx := strings.Index(trim, "description="); idx >= 0 {
				desc := trim[idx+len("description="):]
				cur.Title, cur.Artist, cur.Album = parsePlayerDescription(desc)
			}
		}
	}
	flush()

	out := make([]playerSessionInfo, 0, len(sessions))
	for _, s := range sessions {
		if s.Package == "com.android.bluetooth" || s.StateCode == 0 {
			continue
		}
		s.App = playerAppName(s.Package)
		s.MediaButton = s.Package == mediaButtonPkg
		s.State = playerStateCode(s.StateCode)
		s.StateLabel = playerStateLabel(s.StateCode)
		s.Playing = s.StateCode == 3 || s.StateCode == 6
		if s.Package == playerYandexPkg {
			if s.Title == "" {
				t, a := parseNowPlayingDisplay(readSmallText(nowPlayingPath))
				s.Title, s.Artist = t, a
			}
			if s.DurationMS <= 0 {
				s.DurationMS = readNowPlayingDurationMS()
			}
			if s.CoverURL == "" {
				s.CoverURL = readNowPlayingCoverURL()
			}
		}
		if s.Package == playerTrendyPkg {
			t, a, d, c := readTrendyPlaybackFallback()
			if s.Title == "" {
				s.Title = t
			}
			if s.Artist == "" {
				s.Artist = a
			}
			if s.DurationMS <= 0 {
				s.DurationMS = d
			}
			if s.CoverURL == "" {
				s.CoverURL = c
			}
		}
		out = append(out, s)
	}
	return out
}

func readUptimeMS() int64 {
	txt := strings.TrimSpace(fileString("/proc/uptime"))
	if txt == "" {
		return 0
	}
	fields := strings.Fields(txt)
	if len(fields) == 0 {
		return 0
	}
	sec, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || sec <= 0 {
		return 0
	}
	return int64(math.Round(sec * 1000))
}

// parseStreamMusicVolume extracts the active device volume of STREAM_MUSIC
// from `dumpsys audio`. It is ~10x faster than `media volume --get` (which
// starts a Java process on every panel poll).
func parseStreamMusicVolume(dump string) (level, max int, ok bool) {
	max = 100
	inMusic := false
	currentLine := ""
	devices := ""
	for _, line := range strings.Split(dump, "\n") {
		trim := strings.TrimSpace(line)
		if !inMusic {
			if trim == "- STREAM_MUSIC:" {
				inMusic = true
			}
			continue
		}
		if strings.HasPrefix(trim, "- STREAM_") {
			break
		}
		if strings.HasPrefix(trim, "Max:") {
			if v, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(trim, "Max:"))); err == nil && v > 0 {
				max = v
			}
		} else if strings.HasPrefix(trim, "Current:") {
			currentLine = strings.TrimSpace(strings.TrimPrefix(trim, "Current:"))
		} else if strings.HasPrefix(trim, "Devices:") {
			devices = strings.TrimSpace(strings.TrimPrefix(trim, "Devices:"))
		}
	}
	if currentLine == "" {
		return 0, 100, false
	}
	volumes := map[string]int{}
	first := -1
	for _, m := range rePlayerAudioVol.FindAllStringSubmatch(currentLine, -1) {
		v, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		name := strings.TrimSpace(m[1])
		volumes[name] = v
		if first < 0 {
			first = v
		}
	}
	for _, dev := range strings.Split(devices, ",") {
		name := strings.TrimSpace(dev)
		if v, exists := volumes[name]; exists {
			return v, max, true
		}
	}
	if v, exists := volumes["default"]; exists {
		return v, max, true
	}
	if first >= 0 {
		return first, max, true
	}
	return 0, max, false
}

func readPlayerVolume() (level, max int) {
	level, max = 0, 100
	out, _ := runCmd(3*time.Second, "dumpsys audio 2>/dev/null")
	if l, m, ok := parseStreamMusicVolume(out); ok {
		if m > 0 {
			max = m
		}
		return l, max
	}
	out, _ = runCmd(3*time.Second, "media volume --stream 3 --get")
	if m := rePlayerVolume.FindStringSubmatch(out); len(m) > 3 {
		if v, err := strconv.Atoi(m[1]); err == nil {
			level = v
		}
		if v, err := strconv.Atoi(m[3]); err == nil && v > 0 {
			max = v
		}
	}
	return level, max
}

func selectPlayerSession(sessions []playerSessionInfo, audioTop string) int {
	if len(sessions) == 0 {
		return -1
	}
	// 1. Actual Android audio playback top package (lastly played comes first).
	if audioTop != "" {
		for i := range sessions {
			if sessions[i].Package == audioTop {
				return i
			}
		}
	}
	// 2. Playing/buffering session.
	for i := range sessions {
		if sessions[i].Playing {
			return i
		}
	}
	// 3. Media-button session.
	for i := range sessions {
		if sessions[i].MediaButton {
			return i
		}
	}
	// 4. Paused session.
	for i := range sessions {
		if sessions[i].StateCode == 2 {
			return i
		}
	}
	// 5. Fall back to the first real session.
	return 0
}

func buildPlayerStatusFromDump(dump string, uptimeMS int64) playerStatus {
	sessions := parseMediaSessions(dump, uptimeMS)
	audioTop := parseAudioPlaybackPackage(dump)
	st := playerStatus{OK: true}
	if len(sessions) == 0 {
		return st
	}
	pick := selectPlayerSession(sessions, audioTop)
	sessions[pick].Selected = true
	sel := sessions[pick]
	st.HasSession = true
	st.Package = sel.Package
	st.App = sel.App
	st.Title = sel.Title
	st.Artist = sel.Artist
	st.Album = sel.Album
	st.CoverURL = sel.CoverURL
	st.State = sel.State
	st.StateCode = sel.StateCode
	st.StateLabel = sel.StateLabel
	st.Playing = sel.Playing
	st.PositionMS = sel.PositionMS
	st.DurationMS = sel.DurationMS
	st.Speed = sel.Speed
	st.Sessions = sessions
	return st
}

func readPlayerStatusCore() (playerStatus, error) {
	dump, err := runCmd(4*time.Second, "dumpsys media_session 2>/dev/null")
	if err != nil && strings.TrimSpace(dump) == "" {
		return playerStatus{OK: true, Error: err.Error()}, err
	}
	return buildPlayerStatusFromDump(dump, readUptimeMS()), nil
}

func getPlayerStatus() playerStatus {
	st, _ := readPlayerStatusCore()
	st.Volume, st.VolumeMax = readPlayerVolume()
	if st.VolumeMax <= 0 {
		st.VolumeMax = 100
	}
	return st
}

var playerKeyCodes = map[string]string{
	"play":       "126",
	"pause":      "127",
	"play_pause": "85",
	"next":       "87",
	"prev":       "88",
	"stop":       "86",
	"rew":        "89",
	"ff":         "90",
}

func playerIsTrendy(pkg string) bool {
	return pkg == playerTrendyPkg
}

func runTrendyBroadcast(name, extra string) error {
	cmd := "am broadcast -n com.promodj.trendy/.VoiceCommandReceiver -a com.promodj.trendy.action." + name
	if extra != "" {
		cmd += " " + extra
	}
	out, err := runCmd(5*time.Second, cmd)
	if err != nil || !strings.Contains(out, "result=0") {
		msg := strings.TrimSpace(out)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		if msg == "" {
			msg = "Trendy не принял команду"
		}
		return errors.New(msg)
	}
	return nil
}

func dispatchPlayerKey(code string, times int) error {
	if times <= 0 {
		return nil
	}
	if times > 60 {
		times = 60
	}
	args := make([]string, 0, 2+times)
	args = append(args, "input", "keyevent")
	for i := 0; i < times; i++ {
		args = append(args, code)
	}
	out, err := runCmd(8*time.Second, strings.Join(args, " "))
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func setPlayerMusicVolume(level int) error {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	out, err := runCmd(4*time.Second, fmt.Sprintf("media volume --stream 3 --set %d", level))
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func clampPlayerSeekTarget(st playerStatus, target int64) int64 {
	if target < 0 {
		target = 0
	}
	if st.DurationMS > 0 && target > st.DurationMS {
		target = st.DurationMS
	}
	return target
}

func playerActionApplied(action string, before, after playerStatus) bool {
	switch action {
	case "play":
		return after.HasSession && after.Playing
	case "pause":
		return !after.HasSession || !after.Playing
	case "play_pause", "toggle":
		return after.HasSession != before.HasSession || after.Playing != before.Playing || after.Package != before.Package || after.StateCode != before.StateCode
	case "stop":
		return !after.HasSession || !after.Playing || after.StateCode == 1
	}
	return true
}

// waitForPlayerAction polls the media session after a transport command: Android
// updates the session state asynchronously (often 0.5-1 s after input keyevent),
// so returning the immediate status would show a stale play/pause state.
func waitForPlayerAction(before playerStatus, action string) playerStatus {
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(180 * time.Millisecond)
		after, err := readPlayerStatusCore()
		if err != nil {
			break
		}
		if playerActionApplied(action, before, after) {
			break
		}
	}
	return getPlayerStatus()
}

func handlePlayerAction(req playerActionRequest) (playerStatus, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		return playerStatus{}, errors.New("пустое действие")
	}
	if action == "volume" {
		if req.Level == nil {
			return playerStatus{}, errors.New("не указан уровень громкости")
		}
		if err := setPlayerMusicVolume(*req.Level); err != nil {
			return playerStatus{}, err
		}
		time.Sleep(120 * time.Millisecond)
		return getPlayerStatus(), nil
	}
	st := getPlayerStatus()
	if action == "refresh" {
		return st, nil
	}
	pkg := st.Package
	if pkg == "" {
		return playerStatus{}, errors.New("нет активного плеера")
	}
	trendy := playerIsTrendy(pkg)
	if action == "play" && st.Playing {
		return st, nil
	}
	if action == "pause" && !st.Playing {
		return st, nil
	}
	switch action {
	case "play":
		if trendy {
			if err := runTrendyBroadcast("RESUME", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["play_pause"], 1); err != nil {
			return playerStatus{}, err
		}
	case "pause":
		if trendy {
			if err := runTrendyBroadcast("PAUSE", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["pause"], 1); err != nil {
			return playerStatus{}, err
		}
	case "play_pause", "toggle":
		if trendy {
			if err := runTrendyBroadcast("TOGGLE", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["play_pause"], 1); err != nil {
			return playerStatus{}, err
		}
	case "next":
		if trendy {
			if err := runTrendyBroadcast("NEXT", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["next"], 1); err != nil {
			return playerStatus{}, err
		}
	case "prev", "previous":
		if trendy {
			if err := runTrendyBroadcast("PREV", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["prev"], 1); err != nil {
			return playerStatus{}, err
		}
	case "stop":
		if trendy {
			if err := runTrendyBroadcast("STOP", ""); err != nil {
				return playerStatus{}, err
			}
		} else if err := dispatchPlayerKey(playerKeyCodes["stop"], 1); err != nil {
			return playerStatus{}, err
		}
	case "seek", "seek_by":
		target := req.PositionMS
		if action == "seek_by" {
			target = st.PositionMS + req.OffsetMS
		}
		target = clampPlayerSeekTarget(st, target)
		if trendy {
			if err := runTrendyBroadcast("SEEK", fmt.Sprintf("--ei seek_ms %d", target)); err != nil {
				return playerStatus{}, err
			}
		} else {
			delta := target - st.PositionMS
			if action == "seek_by" && req.OffsetMS != 0 {
				delta = req.OffsetMS
			}
			steps := int(math.Round(float64(delta) / 10000.0))
			if steps == 0 && delta != 0 {
				if delta > 0 {
					steps = 1
				} else {
					steps = -1
				}
			}
			if steps > 0 {
				if err := dispatchPlayerKey(playerKeyCodes["ff"], steps); err != nil {
					return playerStatus{}, err
				}
			} else if steps < 0 {
				if err := dispatchPlayerKey(playerKeyCodes["rew"], -steps); err != nil {
					return playerStatus{}, err
				}
			}
		}
	default:
		return playerStatus{}, fmt.Errorf("неизвестное действие: %s", req.Action)
	}
	switch action {
	case "play", "pause", "play_pause", "toggle", "stop":
		return waitForPlayerAction(st, action), nil
	}
	time.Sleep(250 * time.Millisecond)
	return getPlayerStatus(), nil
}

func apiPlayer(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, getPlayerStatus())
	case http.MethodPost:
		var req playerActionRequest
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		st, err := handlePlayerAction(req)
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(w, st)
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

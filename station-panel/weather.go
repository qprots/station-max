package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"time"
)

const weatherCachePath = "/data/station-panel/weather.json"

type weatherInfo struct {
	Temp    int   `json:"temp"`
	Code    int   `json:"code"`
	IsDay   bool  `json:"is_day"`
	Updated int64 `json:"updated"`
}

var weatherHTTP = &http.Client{Timeout: 8 * time.Second}

func readWeatherCache() (weatherInfo, bool) {
	var w weatherInfo
	b, err := os.ReadFile(weatherCachePath)
	if err != nil || json.Unmarshal(b, &w) != nil || w.Updated == 0 {
		return w, false
	}
	return w, true
}

func writeWeatherCache(w weatherInfo) {
	b, _ := json.MarshalIndent(w, "", "  ")
	tmp := weatherCachePath + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0644) == nil {
		_ = os.Rename(tmp, weatherCachePath)
	}
}

func fetchWeather(cityLat, cityLon float64) (weatherInfo, error) {
	url := "https://api.open-meteo.com/v1/forecast?latitude=" + formatFloat(cityLat) +
		"&longitude=" + formatFloat(cityLon) +
		"&current=temperature_2m,weather_code,is_day&timezone=auto"
	resp, err := weatherHTTP.Get(url)
	if err != nil {
		return weatherInfo{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var j struct {
		Current struct {
			Temp  float64 `json:"temperature_2m"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		} `json:"current"`
	}
	if err := json.Unmarshal(b, &j); err != nil {
		return weatherInfo{}, err
	}
	return weatherInfo{
		Temp:    int(math.Round(j.Current.Temp)),
		Code:    j.Current.Code,
		IsDay:   j.Current.IsDay == 1,
		Updated: time.Now().Unix(),
	}, nil
}

func formatFloat(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func pushWeatherToLedd(w weatherInfo) {
	if !leddAlive() {
		return
	}
	_, _ = leddControl(map[string]interface{}{
		"weatherValid":    true,
		"weatherTemp":     w.Temp,
		"weatherCode":     w.Code,
		"weatherIsDay":    w.IsDay,
		"weatherAutoPeek": true,
	})
}

// startWeatherUpdater keeps the LED "weather" clock mode working after the
// Weather is fetched by the panel; the old assistant is disabled.
func startWeatherUpdater() {
	// Yekaterinburg (matches the station's default weather city).
	const lat, lon = 56.8389, 60.6057
	w, ok := readWeatherCache()
	if ok {
		pushWeatherToLedd(w)
	}
	lastPush := time.Now()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		if !ok || now.Sub(time.Unix(w.Updated, 0)) > 10*time.Minute {
			if nw, err := fetchWeather(lat, lon); err == nil {
				w = nw
				ok = true
				writeWeatherCache(w)
				pushWeatherToLedd(w)
				lastPush = now
				continue
			}
		}
		if ok && now.Sub(lastPush) >= 60*time.Second {
			pushWeatherToLedd(w)
			lastPush = now
		}
	}
}

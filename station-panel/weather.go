package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const weatherAutoRefreshSeconds = 6 * 3600

type weatherInfo struct {
	Temp    int    `json:"temp"`
	Code    int    `json:"code"`
	IsDay   bool   `json:"is_day"`
	Updated int64  `json:"updated"`
	City    string `json:"city,omitempty"`
	Source  string `json:"source,omitempty"`
}

type weatherCity struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

type weatherLocation struct {
	Mode        string  `json:"mode"` // "auto" or "manual"
	City        string  `json:"city"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	AutoCity    string  `json:"auto_city,omitempty"`
	AutoLat     float64 `json:"auto_lat,omitempty"`
	AutoLon     float64 `json:"auto_lon,omitempty"`
	AutoUpdated int64   `json:"auto_updated,omitempty"`
}

var weatherCatalog = []weatherCity{
	{"Алматы", 43.2389, 76.8897},
	{"Астана", 51.1694, 71.4491},
	{"Астрахань", 46.3497, 48.0408},
	{"Баку", 40.4093, 49.8671},
	{"Барнаул", 53.3548, 83.7698},
	{"Белгород", 50.5977, 36.5858},
	{"Бишкек", 42.8746, 74.5698},
	{"Брянск", 53.2436, 34.3634},
	{"Владивосток", 43.1155, 131.8855},
	{"Владикавказ", 43.0367, 44.6678},
	{"Волгоград", 48.7080, 44.5133},
	{"Воронеж", 51.6720, 39.1843},
	{"Екатеринбург", 56.8389, 60.6057},
	{"Ереван", 40.1792, 44.4991},
	{"Иваново", 57.0004, 40.9739},
	{"Ижевск", 56.8527, 53.2115},
	{"Иркутск", 52.2864, 104.2807},
	{"Казань", 55.7963, 49.1088},
	{"Калининград", 54.7104, 20.4522},
	{"Кемерово", 55.3536, 86.0870},
	{"Краснодар", 45.0355, 38.9753},
	{"Красноярск", 56.0153, 92.8932},
	{"Курск", 51.7304, 36.1926},
	{"Липецк", 52.6031, 39.5708},
	{"Махачкала", 42.9764, 47.5024},
	{"Минск", 53.9006, 27.5590},
	{"Москва", 55.7558, 37.6173},
	{"Мурманск", 68.9585, 33.0827},
	{"Нижний Новгород", 56.3269, 44.0059},
	{"Новосибирск", 55.0084, 82.9357},
	{"Норильск", 69.3535, 88.2027},
	{"Омск", 54.9885, 73.3242},
	{"Оренбург", 51.7682, 55.0969},
	{"Пенза", 53.2007, 45.0046},
	{"Пермь", 58.0105, 56.2502},
	{"Ростов-на-Дону", 47.2357, 39.7015},
	{"Рязань", 54.6269, 39.6916},
	{"Самара", 53.1959, 50.1002},
	{"Санкт-Петербург", 59.9343, 30.3351},
	{"Саратов", 51.5336, 46.0343},
	{"Сочи", 43.5855, 39.7231},
	{"Ставрополь", 45.0428, 41.9734},
	{"Сургут", 61.2540, 73.3962},
	{"Ташкент", 41.2995, 69.2401},
	{"Тбилиси", 41.7151, 44.8271},
	{"Тольятти", 53.5078, 49.4204},
	{"Томск", 56.4846, 84.9476},
	{"Тула", 54.1961, 37.6182},
	{"Тюмень", 57.1522, 65.5272},
	{"Ульяновск", 54.3142, 48.4031},
	{"Уфа", 54.7388, 55.9721},
	{"Хабаровск", 48.4827, 135.0838},
	{"Чебоксары", 56.1439, 47.2489},
	{"Челябинск", 55.1644, 61.4368},
	{"Чита", 52.0340, 113.4994},
	{"Якутск", 62.0355, 129.6755},
	{"Ярославль", 57.6261, 39.8845},
}

var weatherCityAliases = map[string]string{
	"мск":    "Москва",
	"спб":    "Санкт-Петербург",
	"питер":  "Санкт-Петербург",
	"екб":    "Екатеринбург",
	"нн":     "Нижний Новгород",
	"ростов": "Ростов-на-Дону",
}

var weatherHTTP = &http.Client{Timeout: 8 * time.Second}
var weatherGeoHTTP = &http.Client{Timeout: 6 * time.Second}

var (
	weatherMu     sync.Mutex
	weatherOpMu   sync.Mutex
	weatherRT     weatherRuntime
	weatherLoaded bool
)

type weatherRuntime struct {
	loc        weatherLocation
	w          weatherInfo
	wOK        bool
	lastErr    string
	lastGeoTry int64
}

func weatherCacheFile() string {
	return filepath.Join(*dataDir, "weather.json")
}

func weatherLocationFile() string {
	return filepath.Join(*dataDir, "weather_location.json")
}

func defaultWeatherLocation() weatherLocation {
	return weatherLocation{
		Mode: "auto",
		City: "Екатеринбург",
		Lat:  56.8389,
		Lon:  60.6057,
	}
}

func validWeatherCoords(lat, lon float64) bool {
	if math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) {
		return false
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return false
	}
	return lat != 0 || lon != 0
}

func readWeatherCache() (weatherInfo, bool) {
	var w weatherInfo
	b, err := os.ReadFile(weatherCacheFile())
	if err != nil || json.Unmarshal(b, &w) != nil || w.Updated == 0 {
		return w, false
	}
	return w, true
}

func writeWeatherJSON(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeWeatherCache(w weatherInfo) {
	_ = writeWeatherJSON(weatherCacheFile(), w)
}

func readWeatherLocation() (weatherLocation, bool) {
	var loc weatherLocation
	b, err := os.ReadFile(weatherLocationFile())
	if err != nil || json.Unmarshal(b, &loc) != nil {
		return loc, false
	}
	if loc.Mode != "auto" && loc.Mode != "manual" {
		loc.Mode = "auto"
	}
	return loc, true
}

func writeWeatherLocation(loc weatherLocation) {
	_ = writeWeatherJSON(weatherLocationFile(), loc)
}

func getJSON(client *http.Client, rawurl string, out interface{}) error {
	req, err := http.NewRequest(http.MethodGet, rawurl, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "station-panel/1.0 (https://github.com/kostya4000/station-max)")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return err
	}
	return nil
}

func fetchWeatherOpenMeteo(city string, lat, lon float64) (weatherInfo, error) {
	rawurl := "https://api.open-meteo.com/v1/forecast?latitude=" + formatFloat(lat) +
		"&longitude=" + formatFloat(lon) +
		"&current=temperature_2m,weather_code,is_day&timezone=auto"
	var j struct {
		Error   bool   `json:"error"`
		Reason  string `json:"reason"`
		Current struct {
			Temp  float64 `json:"temperature_2m"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		} `json:"current"`
	}
	if err := getJSON(weatherHTTP, rawurl, &j); err != nil {
		return weatherInfo{}, err
	}
	if j.Error {
		if j.Reason == "" {
			j.Reason = "unknown error"
		}
		return weatherInfo{}, errors.New(j.Reason)
	}
	return weatherInfo{
		Temp:    int(math.Round(j.Current.Temp)),
		Code:    j.Current.Code,
		IsDay:   j.Current.IsDay == 1,
		Updated: time.Now().Unix(),
		City:    city,
		Source:  "open-meteo",
	}, nil
}

// yrSymbolToWMO maps yr.no (MET Norway) symbol_code values to the WMO codes
// used by station-ledd weather animations.
func yrSymbolToWMO(symbol string) (int, bool) {
	raw := strings.ToLower(strings.TrimSpace(symbol))
	base := raw
	for _, suffix := range []string{"_day", "_night", "_polartwilight"} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
			break
		}
	}
	isDay := !strings.Contains(raw, "_night")
	switch {
	case strings.Contains(base, "thunder"):
		return 95, isDay
	case base == "clearsky":
		return 0, isDay
	case base == "fair":
		return 1, isDay
	case base == "partlycloudy":
		return 2, isDay
	case base == "cloudy":
		return 3, isDay
	case base == "fog":
		return 45, isDay
	case base == "lightrain":
		return 61, isDay
	case base == "rain":
		return 63, isDay
	case base == "heavyrain":
		return 65, isDay
	case base == "lightrainshowers":
		return 80, isDay
	case base == "rainshowers":
		return 81, isDay
	case base == "heavyrainshowers":
		return 82, isDay
	case strings.Contains(base, "sleet") && strings.Contains(base, "light"):
		return 66, isDay
	case strings.Contains(base, "sleet"):
		return 67, isDay
	case base == "lightsnowshowers":
		return 85, isDay
	case base == "snowshowers":
		return 86, isDay
	case base == "lightsnow":
		return 71, isDay
	case base == "heavysnow":
		return 75, isDay
	case base == "snow":
		return 73, isDay
	case strings.Contains(base, "snow") && strings.Contains(base, "heavy"):
		return 75, isDay
	case strings.Contains(base, "snow"):
		return 73, isDay
	case strings.Contains(base, "rain"):
		return 63, isDay
	default:
		return 3, isDay
	}
}

func fetchWeatherYRNo(city string, lat, lon float64) (weatherInfo, error) {
	rawurl := fmt.Sprintf("https://www.yr.no/api/v0/locations/%.3f,%.3f/forecast/currenthour", lat, lon)
	var j struct {
		Status struct {
			Code string `json:"code"`
		} `json:"status"`
		Temperature *struct {
			Value float64 `json:"value"`
		} `json:"temperature"`
		SymbolCode struct {
			Next1Hour   string `json:"next1Hour"`
			Next6Hours  string `json:"next6Hours"`
			Next12Hours string `json:"next12Hours"`
		} `json:"symbolCode"`
	}
	if err := getJSON(weatherHTTP, rawurl, &j); err != nil {
		return weatherInfo{}, err
	}
	if j.Status.Code != "" && j.Status.Code != "Ok" {
		return weatherInfo{}, fmt.Errorf("status %s", j.Status.Code)
	}
	if j.Temperature == nil {
		return weatherInfo{}, errors.New("нет температуры в ответе")
	}
	sym := j.SymbolCode.Next1Hour
	if sym == "" {
		sym = j.SymbolCode.Next6Hours
	}
	if sym == "" {
		sym = j.SymbolCode.Next12Hours
	}
	if sym == "" {
		return weatherInfo{}, errors.New("нет кода погоды в ответе")
	}
	code, isDay := yrSymbolToWMO(sym)
	return weatherInfo{
		Temp:    int(math.Round(j.Temperature.Value)),
		Code:    code,
		IsDay:   isDay,
		Updated: time.Now().Unix(),
		City:    city,
		Source:  "yr.no",
	}, nil
}

func fetchWeather(city string, lat, lon float64) (weatherInfo, error) {
	w, errPrimary := fetchWeatherOpenMeteo(city, lat, lon)
	if errPrimary == nil {
		return w, nil
	}
	w, errFallback := fetchWeatherYRNo(city, lat, lon)
	if errFallback == nil {
		return w, nil
	}
	return weatherInfo{}, fmt.Errorf("open-meteo: %v; yr.no: %v", errPrimary, errFallback)
}

func formatFloat(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func normalizeCityName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "ё", "е")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func lookupWeatherCatalog(name string) (weatherCity, bool) {
	n := normalizeCityName(name)
	if n == "" {
		return weatherCity{}, false
	}
	if alias, ok := weatherCityAliases[n]; ok {
		n = normalizeCityName(alias)
	}
	for _, c := range weatherCatalog {
		if normalizeCityName(c.Name) == n {
			return c, true
		}
	}
	return weatherCity{}, false
}

func geocodeWeatherCity(name string) (weatherCity, error) {
	rawurl := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(name) +
		"&count=1&language=ru&format=json"
	var j struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := getJSON(weatherHTTP, rawurl, &j); err != nil {
		return weatherCity{}, err
	}
	if len(j.Results) == 0 {
		return weatherCity{}, fmt.Errorf("город не найден: %s", name)
	}
	r := j.Results[0]
	if !validWeatherCoords(r.Latitude, r.Longitude) {
		return weatherCity{}, fmt.Errorf("не удалось определить координаты города: %s", name)
	}
	cityName := strings.TrimSpace(r.Name)
	if cityName == "" {
		cityName = strings.TrimSpace(name)
	}
	return weatherCity{Name: cityName, Lat: r.Latitude, Lon: r.Longitude}, nil
}

func resolveWeatherCity(name string) (weatherCity, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return weatherCity{}, errors.New("укажите город")
	}
	if c, ok := lookupWeatherCatalog(n); ok {
		return c, nil
	}
	return geocodeWeatherCity(n)
}

func detectLocationByIP() (weatherCity, error) {
	// Primary provider: ipwho.is (no API key, returns Russian city names with lang=ru).
	var who struct {
		Success   bool    `json:"success"`
		Message   string  `json:"message"`
		City      string  `json:"city"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	whoErr := getJSON(weatherGeoHTTP, "https://ipwho.is/?lang=ru", &who)
	if whoErr == nil && who.Success && strings.TrimSpace(who.City) != "" &&
		validWeatherCoords(who.Latitude, who.Longitude) {
		return weatherCity{Name: strings.TrimSpace(who.City), Lat: who.Latitude, Lon: who.Longitude}, nil
	}
	if whoErr == nil {
		if who.Message != "" {
			whoErr = errors.New(who.Message)
		} else {
			whoErr = errors.New("не удалось определить местоположение")
		}
	}

	// Fallback provider: ipapi.co.
	var ipapi struct {
		Error     bool    `json:"error"`
		Reason    string  `json:"reason"`
		City      string  `json:"city"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	apiErr := getJSON(weatherGeoHTTP, "https://ipapi.co/json/", &ipapi)
	if apiErr == nil && !ipapi.Error && strings.TrimSpace(ipapi.City) != "" &&
		validWeatherCoords(ipapi.Latitude, ipapi.Longitude) {
		return weatherCity{Name: strings.TrimSpace(ipapi.City), Lat: ipapi.Latitude, Lon: ipapi.Longitude}, nil
	}
	if apiErr == nil {
		if ipapi.Reason != "" {
			apiErr = errors.New(ipapi.Reason)
		} else {
			apiErr = errors.New("не удалось определить местоположение")
		}
	}
	return weatherCity{}, fmt.Errorf("ipwho.is: %v; ipapi.co: %v", whoErr, apiErr)
}

func initWeatherState() {
	if weatherLoaded {
		return
	}
	w, wok := readWeatherCache()
	if wok && w.City == "" {
		// Earlier panel versions always fetched Yekaterinburg and did not store city.
		w.City = "Екатеринбург"
	}
	loc, lok := readWeatherLocation()
	if !lok {
		loc = defaultWeatherLocation()
	}
	if loc.Mode != "manual" {
		loc.Mode = "auto"
	}
	if loc.Mode == "auto" && loc.AutoCity != "" && validWeatherCoords(loc.AutoLat, loc.AutoLon) {
		loc.City = loc.AutoCity
		loc.Lat = loc.AutoLat
		loc.Lon = loc.AutoLon
	}
	if loc.Mode == "manual" && (strings.TrimSpace(loc.City) == "" || !validWeatherCoords(loc.Lat, loc.Lon)) {
		loc = defaultWeatherLocation()
	}
	if loc.Mode == "auto" && !validWeatherCoords(loc.Lat, loc.Lon) {
		d := defaultWeatherLocation()
		loc.City, loc.Lat, loc.Lon = d.City, d.Lat, d.Lon
	}
	weatherMu.Lock()
	weatherRT.loc = loc
	weatherRT.w = w
	weatherRT.wOK = wok
	weatherLoaded = true
	weatherMu.Unlock()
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

func weatherPushCached() {
	weatherMu.Lock()
	w, ok := weatherRT.w, weatherRT.wOK
	locCity := weatherRT.loc.City
	weatherMu.Unlock()
	if ok && w.City == locCity {
		pushWeatherToLedd(w)
	}
}

// weatherRefreshLocked resolves the location when needed and refreshes weather.
// Caller must hold weatherOpMu.
func weatherRefreshLocked(forceGeo, forceFetch bool) {
	weatherMu.Lock()
	loc := weatherRT.loc
	cache := weatherRT.w
	cacheOK := weatherRT.wOK
	lastGeoTry := weatherRT.lastGeoTry
	weatherMu.Unlock()

	now := time.Now()
	var errs []string

	if loc.Mode == "auto" {
		geoDue := forceGeo || loc.AutoCity == "" || !validWeatherCoords(loc.AutoLat, loc.AutoLon) ||
			loc.AutoUpdated == 0 || now.Unix()-loc.AutoUpdated >= weatherAutoRefreshSeconds
		if geoDue && !forceGeo && lastGeoTry > 0 && now.Unix()-lastGeoTry < 15*60 {
			geoDue = false
		}
		if geoDue {
			weatherMu.Lock()
			weatherRT.lastGeoTry = now.Unix()
			weatherMu.Unlock()
			c, err := detectLocationByIP()
			if err == nil {
				changed := loc.City != c.Name || math.Abs(loc.Lat-c.Lat) > 0.01 || math.Abs(loc.Lon-c.Lon) > 0.01
				loc.City = c.Name
				loc.Lat = c.Lat
				loc.Lon = c.Lon
				loc.AutoCity = c.Name
				loc.AutoLat = c.Lat
				loc.AutoLon = c.Lon
				loc.AutoUpdated = now.Unix()
				weatherMu.Lock()
				weatherRT.loc = loc
				weatherMu.Unlock()
				writeWeatherLocation(loc)
				if changed {
					forceFetch = true
				}
			} else {
				errs = append(errs, fmt.Sprintf("не удалось определить город по IP (%s), используется %s", err.Error(), loc.City))
				weatherMu.Lock()
				weatherRT.loc = loc
				weatherMu.Unlock()
			}
		}
	}

	stale := !cacheOK || cache.Updated == 0 || now.Sub(time.Unix(cache.Updated, 0)) > 10*time.Minute
	cityMismatch := cache.City != loc.City
	if forceFetch || stale || cityMismatch {
		w, err := fetchWeather(loc.City, loc.Lat, loc.Lon)
		if err == nil {
			writeWeatherCache(w)
			weatherMu.Lock()
			weatherRT.w = w
			weatherRT.wOK = true
			weatherMu.Unlock()
			cache = w
			cacheOK = true
		} else {
			errs = append(errs, "не удалось получить погоду: "+err.Error())
		}
	}

	weatherMu.Lock()
	weatherRT.lastErr = strings.Join(errs, "; ")
	cached := weatherRT.w
	hasCache := weatherRT.wOK && cached.City == loc.City
	weatherMu.Unlock()
	if hasCache {
		pushWeatherToLedd(cached)
	}
}

func weatherRefreshNow(forceGeo, forceFetch bool) {
	weatherOpMu.Lock()
	defer weatherOpMu.Unlock()
	weatherRefreshLocked(forceGeo, forceFetch)
}

func weatherUseAuto() {
	weatherOpMu.Lock()
	defer weatherOpMu.Unlock()

	weatherMu.Lock()
	loc := weatherRT.loc
	loc.Mode = "auto"
	if loc.AutoCity != "" && validWeatherCoords(loc.AutoLat, loc.AutoLon) {
		loc.City = loc.AutoCity
		loc.Lat = loc.AutoLat
		loc.Lon = loc.AutoLon
	} else {
		d := defaultWeatherLocation()
		loc.City, loc.Lat, loc.Lon = d.City, d.Lat, d.Lon
	}
	weatherRT.loc = loc
	weatherMu.Unlock()
	writeWeatherLocation(loc)
	weatherRefreshLocked(true, false)
}

func weatherUseCity(name string) error {
	c, err := resolveWeatherCity(name)
	if err != nil {
		return err
	}
	weatherOpMu.Lock()
	defer weatherOpMu.Unlock()

	weatherMu.Lock()
	loc := weatherRT.loc
	loc.Mode = "manual"
	loc.City = c.Name
	loc.Lat = c.Lat
	loc.Lon = c.Lon
	weatherRT.loc = loc
	weatherMu.Unlock()
	writeWeatherLocation(loc)
	weatherRefreshLocked(false, true)
	return nil
}

func weatherAPIState() map[string]interface{} {
	weatherMu.Lock()
	loc := weatherRT.loc
	w := weatherRT.w
	wok := weatherRT.wOK && w.City == loc.City
	lastErr := weatherRT.lastErr
	weatherMu.Unlock()
	if !wok {
		w = weatherInfo{City: loc.City}
	}

	return map[string]interface{}{
		"ok":          true,
		"mode":        loc.Mode,
		"city":        loc.City,
		"lat":         loc.Lat,
		"lon":         loc.Lon,
		"autoCity":    loc.AutoCity,
		"autoUpdated": loc.AutoUpdated,
		"hasWeather":  wok,
		"temp":        w.Temp,
		"code":        w.Code,
		"isDay":       w.IsDay,
		"updated":     w.Updated,
		"source":      w.Source,
		"lastError":   lastErr,
		"cities":      weatherCatalog,
	}
}

func apiWeather(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, weatherAPIState())
	case http.MethodPost:
		var req struct {
			Mode   string `json:"mode"`
			City   string `json:"city"`
			Action string `json:"action"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		switch {
		case req.Mode == "auto" || req.Action == "auto":
			weatherUseAuto()
		case req.Mode == "manual":
			if err := weatherUseCity(req.City); err != nil {
				jsonErr(w, http.StatusBadRequest, err.Error())
				return
			}
		case req.Action == "refresh":
			weatherRefreshNow(true, true)
		default:
			jsonErr(w, http.StatusBadRequest, "bad request")
			return
		}
		jsonOK(w, weatherAPIState())
	default:
		jsonErr(w, http.StatusMethodNotAllowed, "GET or POST only")
	}
}

// startWeatherUpdater keeps the LED "weather" clock mode supplied with fresh
// weather for the selected city (or the IP-detected city in auto mode).
func startWeatherUpdater() {
	initWeatherState()
	weatherPushCached()
	weatherRefreshNow(true, false)
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		weatherRefreshNow(false, false)
	}
}

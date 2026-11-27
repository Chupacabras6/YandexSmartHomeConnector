// Package twfake - поддельная гирлянда Twinkly для тестов: вход по
// challenge, summary, фильмы и команды так, как их отвечает настоящая
// гирлянда на прошивке 2.11.0: ошибки - текстом «Invalid Token» с HTTP 200.
package twfake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// Garland - поддельная гирлянда.
type Garland struct {
	srv *httptest.Server

	mu               sync.Mutex
	logins           int
	tokens           map[string]bool
	name             string
	productCode      string
	mac              string
	leds             int
	mode             string
	brightness       int
	brightnessOn     bool
	red, green, blue int
	hue, sat, val    int
	movies           []Movie
	currentMovie     int
	playingID        string
	playingName      string
	// RejectTokens - все токены недействительны: проверка, что клиент не
	// зацикливается на входе. Тест может менять через SetRejectTokens.
	rejectTokens bool
	// commands - принятые команды: путь и тело.
	commands []string
}

// Movie - фильм поддельной гирлянды.
type Movie struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	UniqueID string `json:"unique_id"`
}

// New запускает поддельную гирлянду со сведениями настоящей «Елки».
func New() *Garland {
	g := &Garland{
		tokens:       map[string]bool{},
		name:         "Елка",
		productCode:  "PGT750STP",
		mac:          "ec:62:60:2d:2e:0d",
		leds:         540,
		mode:         "movie",
		brightness:   29,
		brightnessOn: true,
		hue:          235, sat: 255, val: 200,
		red: 0, green: 17, blue: 200,
		movies: []Movie{
			{ID: 0, Name: "Molten Rainbow", UniqueID: "ABB1CCE1-B29B-4EE9-AFDD-4452EC46CDE9"},
			{ID: 1, Name: "Змейка", UniqueID: "6993DA61-0BC8-431E-A366-936FFEA4095A"},
		},
		currentMovie: 0,
		playingID:    "ABB1CCE1-B29B-4EE9-AFDD-4452EC46CDE9",
		playingName:  "Molten Rainbow",
	}
	g.srv = httptest.NewServer(http.HandlerFunc(g.handle))
	return g
}

// Host - адрес для NewClient и Probe: host:port без схемы.
func (g *Garland) Host() string { return strings.TrimPrefix(g.srv.URL, "http://") }

// Close останавливает поддельную гирлянду.
func (g *Garland) Close() { g.srv.Close() }

// ExpireTokens делает выданные токены недействительными, как после истечения
// четырёх часов.
func (g *Garland) ExpireTokens() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens = map[string]bool{}
}

// SetRejectTokens включает или выключает отказ всем токенам.
func (g *Garland) SetRejectTokens(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rejectTokens = on
}

// SetBrightnessOn включает или выключает фильтр яркости.
func (g *Garland) SetBrightnessOn(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.brightnessOn = on
}

// Logins - сколько раз вошли.
func (g *Garland) Logins() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.logins
}

// Mode - текущий режим.
func (g *Garland) Mode() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.mode
}

// Brightness - яркость и признак включённого фильтра.
func (g *Garland) Brightness() (int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.brightness, g.brightnessOn
}

// Color - заданный цвет RGB.
func (g *Garland) Color() (int, int, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.red, g.green, g.blue
}

// CurrentMovie - номер текущего фильма режима movie.
func (g *Garland) CurrentMovie() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.currentMovie
}

// Commands - принятые команды: путь и тело.
func (g *Garland) Commands() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.commands...)
}

func (g *Garland) write(w http.ResponseWriter, v any) {
	data, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// auth проверяет токен. Неверный получает ответ настоящей гирлянды: HTTP 200
// с телом «Invalid Token».
func (g *Garland) auth(w http.ResponseWriter, r *http.Request) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.rejectTokens || !g.tokens[r.Header.Get("X-Auth-Token")] {
		w.Write([]byte("Invalid Token"))
		return false
	}
	return true
}

func (g *Garland) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/xled/v1/gestalt" {
		g.mu.Lock()
		g.write(w, map[string]any{
			"product_name": "Twinkly", "hardware_version": "200",
			"product_code": g.productCode, "fw_family": "L",
			"device_name": g.name, "mac": g.mac,
			"max_supported_led": 765, "number_of_led": g.leds,
			"led_profile": "RGB", "code": 1000,
		})
		g.mu.Unlock()
		return
	}
	if r.URL.Path == "/xled/v1/login" {
		g.mu.Lock()
		g.logins++
		token := fmt.Sprintf("token-%d", g.logins)
		g.tokens[token] = true
		g.mu.Unlock()
		g.write(w, map[string]any{
			"authentication_token":            token,
			"authentication_token_expires_in": 14400,
			"challenge-response":              "762f1571c65169ab886583e44303ea5d88959813",
			"code":                            1000,
		})
		return
	}
	if !g.auth(w, r) {
		return
	}
	switch r.URL.Path {
	case "/xled/v1/verify":
		g.write(w, map[string]any{"code": 1000})
	case "/xled/v1/summary":
		g.mu.Lock()
		mode := "disabled"
		if g.brightnessOn {
			mode = "enabled"
		}
		g.write(w, map[string]any{
			"led_mode": map[string]any{"mode": g.mode, "detect_mode": 0, "shop_mode": 0,
				"movie": map[string]any{"id": g.currentMovie, "unique_id": g.playingID,
					"name": g.playingName, "duration": 330}},
			"timer": map[string]any{"time_now": 21751, "time_on": -1, "time_off": -1, "tz": ""},
			"filters": []map[string]any{
				{"filter": "brightness", "config": map[string]any{
					"value": g.brightness, "mode": mode}},
				{"filter": "hue", "config": map[string]any{"value": 0, "mode": "disabled"}},
				{"filter": "saturation", "config": map[string]any{"value": 0, "mode": "disabled"}},
			},
			"color": map[string]any{"hue": g.hue, "saturation": g.sat, "value": g.val,
				"red": g.red, "green": g.green, "blue": g.blue},
			"code": 1000,
		})
		g.mu.Unlock()
	case "/xled/v1/movies":
		g.mu.Lock()
		g.write(w, map[string]any{"movies": g.movies, "available_frames": 1307,
			"max_capacity": 2487, "max": 55, "code": 1000})
		g.mu.Unlock()
	case "/xled/v1/movies/current":
		if r.Method == http.MethodGet {
			g.mu.Lock()
			for _, m := range g.movies {
				if m.ID == g.currentMovie {
					g.write(w, map[string]any{"id": m.ID, "unique_id": m.UniqueID,
						"name": m.Name, "code": 1000})
					break
				}
			}
			g.mu.Unlock()
			return
		}
		var in struct {
			ID int `json:"id"`
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &in)
		g.mu.Lock()
		g.commands = append(g.commands, "movies/current "+string(data))
		for _, m := range g.movies {
			if m.ID == in.ID {
				g.currentMovie = in.ID
				g.playingID, g.playingName = m.UniqueID, m.Name
				break
			}
		}
		g.mu.Unlock()
		g.write(w, map[string]any{"code": 1000})
	case "/xled/v1/led/mode":
		var in struct {
			Mode string `json:"mode"`
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &in)
		g.mu.Lock()
		g.commands = append(g.commands, "led/mode "+string(data))
		g.mode = in.Mode
		g.mu.Unlock()
		g.write(w, map[string]any{"code": 1000})
	case "/xled/v1/led/out/brightness":
		var in struct {
			Value int    `json:"value"`
			Mode  string `json:"mode"`
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &in)
		g.mu.Lock()
		g.commands = append(g.commands, "led/out/brightness "+string(data))
		g.brightness, g.brightnessOn = in.Value, in.Mode == "enabled"
		g.mu.Unlock()
		g.write(w, map[string]any{"code": 1000})
	case "/xled/v1/led/color":
		var in struct {
			Red, Green, Blue int
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &in)
		g.mu.Lock()
		g.commands = append(g.commands, "led/color "+string(data))
		g.red, g.green, g.blue = in.Red, in.Green, in.Blue
		g.mu.Unlock()
		g.write(w, map[string]any{"code": 1000})
	default:
		w.Write([]byte("This URI does not exist"))
	}
}

// Package twinkly - гирлянды Twinkly в домашней сети, без облака. Гирлянда
// слушает HTTP на порту 80 (API xled): вход по challenge, токен живёт 4 часа,
// продления нет. Push у гирлянды нет: состояние шлюз опрашивает по summary.
//
// Проверено на прошивке 2.11.0: ошибка «Invalid Token» приходит телом с
// HTTP 200, поэтому клиент смотрит и код ответа, и тело.
package twinkly

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SourceName - источник в метриках.
const SourceName = "twinkly"

const (
	// requestTimeout - предел запроса к гирлянде.
	requestTimeout = 5 * time.Second
	// probeTimeout - предел проверки адреса при поиске в сети.
	probeTimeout = 2 * time.Second
	// maxBody - предел ответа гирлянды.
	maxBody = 1 << 20
	// tokenMargin - за сколько до истечения токена шлюз входит заново.
	tokenMargin = time.Minute
	// tokenTTL - срок токена по умолчанию, если гирлянда его не сообщила.
	tokenTTL = 4 * time.Hour
)

// Режимы гирлянды, команда led/mode.
const (
	ModeOff      = "off"
	ModeMovie    = "movie"
	ModeColor    = "color"
	ModePlaylist = "playlist"
)

// errToken - гирлянда отклонила токен: вход повторяется.
var errToken = errors.New("гирлянда Twinkly отклонила токен")

// Client - клиент HTTP API гирлянды.
type Client struct {
	http *http.Client
	// base - адрес API без слеша в конце; тесты подставляют свой.
	base string

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewClient - клиент гирлянды по адресу host: имя или IP, порт по желанию.
func NewClient(host string) *Client {
	return &Client{http: &http.Client{Timeout: requestTimeout},
		base: "http://" + host + "/xled/v1"}
}

// login входит в гирлянду: challenge, затем verify. Секрета нет: любой
// challenge принимается. Входы идут по одному: пока один ждал, другой мог
// уже войти.
func (c *Client) login(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return nil
	}
	challenge := make([]byte, 32)
	if _, err := rand.Read(challenge); err != nil {
		return err
	}
	data, err := c.do(ctx, http.MethodPost, "/login", "",
		map[string]string{"challenge": base64.StdEncoding.EncodeToString(challenge)})
	if err != nil {
		return err
	}
	var in struct {
		Token             string `json:"authentication_token"`
		ExpiresIn         int    `json:"authentication_token_expires_in"`
		ChallengeResponse string `json:"challenge-response"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("ответ login гирлянды не разобран: %w", err)
	}
	if in.Token == "" || in.ChallengeResponse == "" {
		return errors.New("гирлянда Twinkly не выдала токен")
	}
	if _, err := c.do(ctx, http.MethodPost, "/verify", in.Token,
		map[string]string{"challenge-response": in.ChallengeResponse}); err != nil {
		return err
	}
	ttl := time.Duration(in.ExpiresIn) * time.Second
	if ttl <= tokenMargin {
		ttl = tokenTTL
	}
	c.token = in.Token
	c.expires = time.Now().Add(ttl - tokenMargin)
	return nil
}

// do - один запрос к гирлянде. Токен пустой у gestalt и login.
func (c *Client) do(ctx context.Context, method, path, token string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Auth-Token", token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBody {
		return nil, fmt.Errorf("ответ гирлянды больше %d байт", maxBody)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errToken
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("гирлянда Twinkly ответила HTTP %d", resp.StatusCode)
	}
	// На прошивке 2.11 ошибки приходят с HTTP 200: «Invalid Token» текстом.
	var head struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		if bytes.Contains(data, []byte("Invalid Token")) {
			return nil, errToken
		}
		return nil, fmt.Errorf("ответ гирлянды Twinkly не разобран: %q", string(data[:min(len(data), 64)]))
	}
	if head.Code != 1000 {
		return nil, fmt.Errorf("гирлянда Twinkly ответила кодом %d", head.Code)
	}
	return data, nil
}

// call выполняет запрос с токеном. Токен, отклонённый гирляндой, заменяется
// новым входом, и запрос повторяется один раз.
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	for attempt := 0; ; attempt++ {
		if err := c.login(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		token := c.token
		c.mu.Unlock()
		data, err := c.do(ctx, method, path, token, body)
		if errors.Is(err, errToken) && attempt == 0 {
			c.mu.Lock()
			if c.token == token {
				c.token = ""
			}
			c.mu.Unlock()
			continue
		}
		if err != nil {
			return err
		}
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("ответ гирлянды Twinkly не разобран: %w", err)
		}
		return nil
	}
}

// MovieRef - фильм в ответе гирлянды: режим movie и играющий пункт плейлиста.
type MovieRef struct {
	ID       int    `json:"id"`
	UniqueID string `json:"unique_id"`
	Name     string `json:"name"`
}

// Filter - фильтр яркости, тона или насыщенности из summary.
type Filter struct {
	Filter string `json:"filter"`
	Config struct {
		Value int    `json:"value"`
		Mode  string `json:"mode"`
	} `json:"config"`
}

// Color - цвет гирлянды: HSV 0-255 и RGB 0-255.
type Color struct {
	Hue        int `json:"hue"`
	Saturation int `json:"saturation"`
	Value      int `json:"value"`
	Red        int `json:"red"`
	Green      int `json:"green"`
	Blue       int `json:"blue"`
}

// Summary - состояние гирлянды одним запросом.
type Summary struct {
	LedMode struct {
		Mode  string    `json:"mode"`
		Movie *MovieRef `json:"movie"`
	} `json:"led_mode"`
	Filters []Filter `json:"filters"`
	Color   Color    `json:"color"`
}

// Brightness - яркость 0-100 из фильтра яркости. Фильтр выключен - полная
// яркость; без фильтра - тоже: старые прошивки его не присылают.
func (s *Summary) Brightness() int {
	for _, f := range s.Filters {
		if f.Filter == "brightness" {
			if f.Config.Mode != "enabled" {
				return 100
			}
			return min(100, max(0, f.Config.Value))
		}
	}
	return 100
}

// Summary - состояние гирлянды: режим, играющий фильм, яркость и цвет.
func (c *Client) Summary(ctx context.Context) (*Summary, error) {
	var s Summary
	if err := c.call(ctx, http.MethodGet, "/summary", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Movie - фильм, записанный на гирлянду.
type Movie struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	UniqueID string `json:"unique_id"`
}

// Movies - список фильмов гирлянды с именами и unique_id.
func (c *Client) Movies(ctx context.Context) ([]Movie, error) {
	var in struct {
		Movies []Movie `json:"movies"`
	}
	if err := c.call(ctx, http.MethodGet, "/movies", nil, &in); err != nil {
		return nil, err
	}
	return in.Movies, nil
}

// SetMode переключает режим: off, movie, color или playlist.
func (c *Client) SetMode(ctx context.Context, mode string) error {
	switch mode {
	case ModeOff, ModeMovie, ModeColor, ModePlaylist:
	default:
		return fmt.Errorf("режим гирлянды %q", mode)
	}
	return c.call(ctx, http.MethodPost, "/led/mode", map[string]string{"mode": mode}, nil)
}

// SetBrightness задаёт яркость 0-100: фильтр яркости включён.
func (c *Client) SetBrightness(ctx context.Context, value int) error {
	if value < 0 || value > 100 {
		return fmt.Errorf("яркость гирлянды %d", value)
	}
	return c.call(ctx, http.MethodPost, "/led/out/brightness",
		map[string]any{"value": value, "mode": "enabled"}, nil)
}

// SetColor задаёт цвет RGB и включает режим color: гирлянда светит одним
// цветом. Прошивка 2.7.1 и новее.
func (c *Client) SetColor(ctx context.Context, red, green, blue int) error {
	for _, v := range []int{red, green, blue} {
		if v < 0 || v > 255 {
			return fmt.Errorf("цвет гирлянды %d,%d,%d", red, green, blue)
		}
	}
	body := map[string]int{"red": red, "green": green, "blue": blue}
	if err := c.call(ctx, http.MethodPost, "/led/color", body, nil); err != nil {
		return err
	}
	return c.SetMode(ctx, ModeColor)
}

// SetMovie выбирает текущий фильм режима movie по номеру и включает его.
// На прошивке 2.11 адрес - /xled/v1/movies/current; led/movies/current из
// старой документации не существует.
func (c *Client) SetMovie(ctx context.Context, id int) error {
	if id < 0 {
		return fmt.Errorf("номер фильма гирлянды %d", id)
	}
	if err := c.call(ctx, http.MethodPost, "/movies/current", map[string]int{"id": id}, nil); err != nil {
		return err
	}
	return c.SetMode(ctx, ModeMovie)
}

// Gestalt - сведения гирлянды без входа: имя, модель, MAC и число LED.
func (c *Client) Gestalt(ctx context.Context) (Info, error) {
	data, err := c.do(ctx, http.MethodGet, "/gestalt", "", nil)
	if err != nil {
		return Info{}, err
	}
	var in struct {
		ProductCode string `json:"product_code"`
		DeviceName  string `json:"device_name"`
		MAC         string `json:"mac"`
		LEDs        int    `json:"number_of_led"`
		LEDProfile  string `json:"led_profile"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return Info{}, err
	}
	return Info{Name: in.DeviceName, Model: in.ProductCode, MAC: strings.ToUpper(in.MAC),
		LEDs: in.LEDs, RGB: in.LEDProfile == "RGB"}, nil
}

// Info - что гирлянда сообщает о себе без входа: gestalt.
type Info struct {
	Name, Model, MAC string
	// LEDs - число светодиодов в фильмах; RGB - гирлянда цветная.
	LEDs int
	RGB  bool
}

// Probe проверяет, что по адресу host - гирлянда Twinkly: она отвечает на
// GET /xled/v1/gestalt без входа.
func Probe(ctx context.Context, client *http.Client, host string) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+host+"/xled/v1/gestalt", nil)
	if err != nil {
		return Info{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return Info{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Info{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var in struct {
		ProductName string `json:"product_name"`
		ProductCode string `json:"product_code"`
		DeviceName  string `json:"device_name"`
		MAC         string `json:"mac"`
		LEDs        int    `json:"number_of_led"`
		LEDProfile  string `json:"led_profile"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&in); err != nil {
		return Info{}, err
	}
	if in.ProductName != "Twinkly" {
		return Info{}, errors.New("не гирлянда Twinkly")
	}
	return Info{Name: in.DeviceName, Model: in.ProductCode, MAC: strings.ToUpper(in.MAC),
		LEDs: in.LEDs, RGB: in.LEDProfile == "RGB"}, nil
}

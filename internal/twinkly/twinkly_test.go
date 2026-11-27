package twinkly_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hcgateway/internal/twinkly"
	"hcgateway/internal/twinkly/twfake"
)

func TestProbe(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	info, err := twinkly.Probe(context.Background(), http.DefaultClient, g.Host())
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Елка" || info.Model != "PGT750STP" {
		t.Errorf("info = %+v", info)
	}
	if info.MAC != "EC:62:60:2D:2E:0D" {
		t.Errorf("MAC = %q", info.MAC)
	}
	if info.LEDs != 540 || !info.RGB {
		t.Errorf("LEDs = %d, RGB = %v", info.LEDs, info.RGB)
	}
}

func TestProbeNotTwinkly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"product_name":"Other","code":1000}`))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if _, err := twinkly.Probe(context.Background(), http.DefaultClient, host); err == nil {
		t.Fatal("ждали ошибку")
	}
}

func TestSummary(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	c := twinkly.NewClient(g.Host())
	s, err := c.Summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.LedMode.Mode != twinkly.ModeMovie {
		t.Errorf("mode = %q", s.LedMode.Mode)
	}
	if s.Brightness() != 29 {
		t.Errorf("brightness = %d", s.Brightness())
	}
	if s.Color.Red != 0 || s.Color.Green != 17 || s.Color.Blue != 200 {
		t.Errorf("color = %+v", s.Color)
	}
	if s.LedMode.Movie == nil || s.LedMode.Movie.UniqueID != "ABB1CCE1-B29B-4EE9-AFDD-4452EC46CDE9" {
		t.Errorf("movie = %+v", s.LedMode.Movie)
	}
}

func TestSummaryBrightnessDisabled(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	g.SetBrightnessOn(false)
	c := twinkly.NewClient(g.Host())
	s, err := c.Summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Brightness() != 100 {
		t.Errorf("brightness = %d, ждали 100", s.Brightness())
	}
}

func TestMovies(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	c := twinkly.NewClient(g.Host())
	movies, err := c.Movies(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(movies) != 2 || movies[1].Name != "Змейка" {
		t.Errorf("movies = %+v", movies)
	}
}

func TestCommands(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	c := twinkly.NewClient(g.Host())
	ctx := context.Background()
	if err := c.SetMode(ctx, twinkly.ModeOff); err != nil {
		t.Fatal(err)
	}
	if g.Mode() != twinkly.ModeOff {
		t.Errorf("mode = %q", g.Mode())
	}
	if err := c.SetBrightness(ctx, 50); err != nil {
		t.Fatal(err)
	}
	if v, on := g.Brightness(); v != 50 || !on {
		t.Errorf("brightness = %d on=%v", v, on)
	}
	if err := c.SetColor(ctx, 255, 0, 0); err != nil {
		t.Fatal(err)
	}
	if r, gr, b := g.Color(); r != 255 || gr != 0 || b != 0 {
		t.Errorf("color = %d,%d,%d", r, gr, b)
	}
	if g.Mode() != twinkly.ModeColor {
		t.Errorf("после цвета mode = %q, ждали color", g.Mode())
	}
	if err := c.SetMovie(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if g.CurrentMovie() != 1 || g.Mode() != twinkly.ModeMovie {
		t.Errorf("movie = %d mode = %q", g.CurrentMovie(), g.Mode())
	}
	if err := c.SetBrightness(ctx, 101); err == nil {
		t.Error("яркость 101: ждали ошибку")
	}
	if err := c.SetMode(ctx, "demo"); err == nil {
		t.Error("режим demo: ждали ошибку")
	}
}

// TestRelogin - токен истёк: клиент входит заново, запрос проходит.
func TestRelogin(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	c := twinkly.NewClient(g.Host())
	ctx := context.Background()
	if _, err := c.Summary(ctx); err != nil {
		t.Fatal(err)
	}
	g.ExpireTokens()
	if _, err := c.Summary(ctx); err != nil {
		t.Fatal(err)
	}
	if g.Logins() != 2 {
		t.Errorf("входов = %d, ждали 2", g.Logins())
	}
}

// TestReloginOnce - токен отклоняют всегда: клиент не зацикливается. Вход
// не проходит уже на verify, поэтому попытка входа одна.
func TestReloginOnce(t *testing.T) {
	g := twfake.New()
	defer g.Close()
	g.SetRejectTokens(true)
	c := twinkly.NewClient(g.Host())
	_, err := c.Summary(context.Background())
	if err == nil {
		t.Fatal("ждали ошибку")
	}
	if g.Logins() != 1 {
		t.Errorf("входов = %d, ждали 1: вход не прошёл", g.Logins())
	}
}

// TestUnreachable - гирлянды нет: ошибка, а не зависание.
func TestUnreachable(t *testing.T) {
	g := twfake.New()
	host := g.Host()
	g.Close()
	c := twinkly.NewClient(host)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.Summary(ctx); err == nil {
		t.Fatal("ждали ошибку")
	}
}

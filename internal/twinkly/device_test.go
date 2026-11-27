package twinkly

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"hcgateway/internal/alice"
	"hcgateway/internal/twinkly/twfake"
)

func newDevice(t *testing.T) (*Device, *twfake.Garland) {
	t.Helper()
	g := twfake.New()
	t.Cleanup(g.Close)
	d := &Device{ID: "elka", Name: "Ёлка", Room: "Гостиная", Host: g.Host(),
		Movies: map[string]string{"ABB1CCE1-B29B-4EE9-AFDD-4452EC46CDE9": "party"},
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil))}
	return d, g
}

// pollOnce - один опрос гирлянды.
func (d *Device) pollOnce(ctx context.Context) {
	d.poll(ctx, func([]alice.DeviceState) {}, true)
}

func TestDevicePoll(t *testing.T) {
	d, _ := newDevice(t)
	if st := d.States(); st[0].ErrorCode != alice.CodeUnreachable {
		t.Fatalf("до опроса: %+v", st)
	}
	d.pollOnce(context.Background())
	st := d.States()[0]
	if st.ErrorCode != "" {
		t.Fatalf("states = %+v", st)
	}
	for _, c := range st.Capabilities {
		switch c.Type {
		case alice.CapOnOff:
			if c.State.(alice.StateValue).Value != true {
				t.Errorf("on = %v", c.State.(alice.StateValue).Value)
			}
		case alice.CapRange:
			if c.State.(alice.StateValue).Value != float64(29) {
				t.Errorf("brightness = %v", c.State.(alice.StateValue).Value)
			}
		case alice.CapColor:
			// Играющий фильм сопоставлен сцене party: Алиса видит её.
			if c.State.(alice.StateValue).Instance != "scene" || c.State.(alice.StateValue).Value != "party" {
				t.Errorf("color = %v %v", c.State.(alice.StateValue).Instance, c.State.(alice.StateValue).Value)
			}
		}
	}
	info := d.Info()[0]
	if info.Type != alice.TypeLight {
		t.Errorf("type = %v", info.Type)
	}
	var scenes []alice.SceneItem
	for _, c := range info.Capabilities {
		if c.Type == alice.CapColor {
			p := c.Parameters.(alice.ColorParams)
			scenes = p.ColorScene.Scenes
		}
	}
	if len(scenes) != 1 || scenes[0].ID != "party" {
		t.Errorf("scenes = %+v", scenes)
	}
	if d.MAC() != "EC:62:60:2D:2E:0D" || d.Model() != "PGT750STP" {
		t.Errorf("MAC = %q model = %q: gestalt не получен", d.MAC(), d.Model())
	}
}

func TestDeviceActPower(t *testing.T) {
	d, g := newDevice(t)
	ctx := context.Background()
	d.pollOnce(ctx)
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapOnOff,
		State: alice.ActionState{Instance: "on", Value: false}}); code != "" {
		t.Fatal(code)
	}
	if g.Mode() != ModeOff {
		t.Errorf("mode = %q", g.Mode())
	}
	// «Включи» возвращает последний режим - movie.
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapOnOff,
		State: alice.ActionState{Instance: "on", Value: true}}); code != "" {
		t.Fatal(code)
	}
	if g.Mode() != ModeMovie {
		t.Errorf("mode = %q", g.Mode())
	}
	if code := d.Act(ctx, "other", &alice.Action{Type: alice.CapOnOff,
		State: alice.ActionState{Instance: "on", Value: true}}); code != alice.CodeInvalidAction {
		t.Errorf("чужой id: %q", code)
	}
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapOnOff,
		State: alice.ActionState{Instance: "on", Value: "да"}}); code != alice.CodeInvalidValue {
		t.Errorf("плохое значение: %q", code)
	}
}

func TestDeviceActBrightness(t *testing.T) {
	d, g := newDevice(t)
	ctx := context.Background()
	d.pollOnce(ctx)
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapRange,
		State: alice.ActionState{Instance: "brightness", Value: float64(50)}}); code != "" {
		t.Fatal(code)
	}
	if v, _ := g.Brightness(); v != 50 {
		t.Errorf("brightness = %d", v)
	}
	// «Сделай ярче» отсчитывается от известного состояния: 50 + 10.
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapRange,
		State: alice.ActionState{Instance: "brightness", Value: float64(10), Relative: true}}); code != "" {
		t.Fatal(code)
	}
	if v, _ := g.Brightness(); v != 60 {
		t.Errorf("brightness = %d, ждали 60", v)
	}
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapRange,
		State: alice.ActionState{Instance: "brightness", Value: float64(200)}}); code != alice.CodeInvalidValue {
		t.Errorf("200: %q", code)
	}
}

func TestDeviceActColor(t *testing.T) {
	d, g := newDevice(t)
	ctx := context.Background()
	d.pollOnce(ctx)
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapColor,
		State: alice.ActionState{Instance: "rgb", Value: float64(0xFF0000)}}); code != "" {
		t.Fatal(code)
	}
	if r, gr, b := g.Color(); r != 255 || gr != 0 || b != 0 {
		t.Errorf("color = %d,%d,%d", r, gr, b)
	}
	if g.Mode() != ModeColor {
		t.Errorf("mode = %q", g.Mode())
	}
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapColor,
		State: alice.ActionState{Instance: "rgb", Value: float64(-1)}}); code != alice.CodeInvalidValue {
		t.Errorf("-1: %q", code)
	}
}

func TestDeviceActScene(t *testing.T) {
	d, g := newDevice(t)
	ctx := context.Background()
	d.pollOnce(ctx)
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapColor,
		State: alice.ActionState{Instance: "scene", Value: "party"}}); code != "" {
		t.Fatal(code)
	}
	if g.CurrentMovie() != 0 || g.Mode() != ModeMovie {
		t.Errorf("movie = %d mode = %q", g.CurrentMovie(), g.Mode())
	}
	// Сцене сопоставлен фильм, которого на гирлянде нет: отказ.
	d.Movies["6993DA61-0BC8-431E-A366-936FFEA4095A"] = "candle"
	d.movies = d.movies[:1]
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapColor,
		State: alice.ActionState{Instance: "scene", Value: "candle"}}); code != alice.CodeInvalidValue {
		t.Errorf("candle без фильма: %q", code)
	}
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapColor,
		State: alice.ActionState{Instance: "scene", Value: "unknown"}}); code != alice.CodeInvalidValue {
		t.Errorf("unknown: %q", code)
	}
}

func TestDeviceOffline(t *testing.T) {
	d, g := newDevice(t)
	ctx := context.Background()
	d.pollOnce(ctx)
	g.Close()
	d.pollOnce(ctx)
	if st := d.States(); st[0].ErrorCode != alice.CodeUnreachable {
		t.Errorf("states = %+v", st)
	}
	if _, ok := d.Values(); ok {
		t.Error("Values у прибора без связи")
	}
	if code := d.Act(ctx, "elka", &alice.Action{Type: alice.CapOnOff,
		State: alice.ActionState{Instance: "on", Value: false}}); code != alice.CodeUnreachable {
		t.Errorf("команда без связи: %q", code)
	}
}

func TestDeviceRun(t *testing.T) {
	d, _ := newDevice(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		d.Run(ctx, func([]alice.DeviceState) {})
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if d.Garland() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("гирлянда не на связи")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}

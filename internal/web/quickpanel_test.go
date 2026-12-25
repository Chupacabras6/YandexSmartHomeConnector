package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"hcgateway/internal/alice"
	"hcgateway/internal/appliance"
)

// quickDevice - прибор с заданным описанием умений и без состояний.
type quickDevice struct {
	info []alice.DeviceInfo
}

func (d quickDevice) IDs() []string                                     { return nil }
func (d quickDevice) Info() []alice.DeviceInfo                          { return d.info }
func (d quickDevice) States() []alice.DeviceState                       { return nil }
func (d quickDevice) Act(context.Context, string, *alice.Action) string { return "" }
func (d quickDevice) Run(context.Context, alice.Changed)                {}

// Быстрые команды берут только режимы и числа: питание, переключатели и цвет в панель не
// попадают. Сначала идут режимы, затем числа, внутри групп порядок умений сохраняется.
func TestQuickCommands(t *testing.T) {
	dev := quickDevice{info: []alice.DeviceInfo{{ID: "d", Capabilities: []alice.Capability{
		{Type: alice.CapOnOff},
		{Type: alice.CapRange, Parameters: alice.RangeParams{Instance: "brightness"}},
		{Type: alice.CapMode, Parameters: alice.ModeParams{Instance: "program", Modes: alice.Items([]string{"baking", "pizza"})}},
		{Type: alice.CapToggle, Parameters: alice.InstanceParams{Instance: "pause"}},
		{Type: alice.CapRange, Parameters: alice.RangeParams{Instance: "temperature"}},
		{Type: alice.CapColor, Parameters: alice.ColorParams{}},
		{Type: alice.CapMode, Parameters: alice.ModeParams{Instance: "cooking", Modes: alice.Items([]string{"eco"})}},
	}}}}
	got := quickCommands(dev, "d")
	want := []struct {
		typ, instance string
	}{
		{alice.CapMode, "program"},
		{alice.CapMode, "cooking"},
		{alice.CapRange, "brightness"},
		{alice.CapRange, "temperature"},
	}
	if len(got) != len(want) {
		t.Fatalf("быстрых команд: %+v, нужно %+v", got, want)
	}
	for i, cv := range got {
		if cv.Type != want[i].typ || cv.Instance != want[i].instance {
			t.Errorf("команда %d: %+v, нужно %s/%s", i, cv, want[i].typ, want[i].instance)
		}
	}
}

// quickCommandJSON отправляет команду как скрипт панели: Accept: application/json и токен формы.
func quickCommandJSON(t *testing.T, f *fixture, form url.Values) (int, map[string]any) {
	t.Helper()
	form.Set("csrf", f.csrf)
	req, err := http.NewRequest(http.MethodPost, f.hs.URL+"/devices/oven/command", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	resp, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("ответ не JSON: %d %s", resp.StatusCode, body)
	}
	return resp.StatusCode, out
}

// Панель быстрых команд на плитке содержит режим и температуру, подписи полей, Escape-кнопку
// и статус ответа, а кнопка питания и её форма остаются на плитке отдельно.
func TestQuickPanel(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	status, body := f.get("/")
	if status != http.StatusOK {
		t.Fatalf("список приборов: %d", status)
	}
	for _, want := range []string{
		`<button class="switch" name="value" value="true" role="switch" aria-checked="false">`,
		`<div class="tile-actions"><button type="button" class="icon-link quick-open" data-quick-open aria-haspopup="dialog" aria-controls="quick-oven" aria-expanded="false" aria-label="Быстрые команды" title="Быстрые команды">`,
		`<dialog class="quick-panel" id="quick-oven" aria-labelledby="quick-title-oven" data-quick-panel>`,
		`<h2 id="quick-title-oven">Быстрые команды <span class="muted" translate="no">Духовка</span></h2>`,
		`data-quick-close aria-label="Закрыть"`,
		`<input type="hidden" name="type" value="devices.capabilities.mode">`,
		`<input type="hidden" name="instance" value="program">`,
		`<label class="quick-name" id="quick-oven-0-label" for="quick-oven-0-value">`,
		`<select id="quick-oven-0-value" name="value">`,
		`<input type="hidden" name="type" value="devices.capabilities.range">`,
		`<input type="hidden" name="instance" value="temperature">`,
		`<input id="quick-oven-1-value" name="value" value="180" inputmode="decimal" required> <span class="quick-unit">°C</span>`,
		`class="quick-hint muted">от 30 до 275, шаг 5</span>`,
		`data-quick-result role="status" aria-live="polite" hidden`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("в разметке нет %s", want)
		}
	}
	if got := strings.Count(body, `class="quick-cmd" data-quick-command`); got != 2 {
		t.Errorf("форм быстрых команд: %d, нужно 2", got)
	}
	if got := strings.Count(body, `data-quick-result role="status" aria-live="polite" hidden`); got != 2 {
		t.Errorf("статусов ответа: %d, нужно 2", got)
	}

	// Режим выполняется сразу, а число - у работающей духовки. Панель шлёт те же команды,
	// что и страница прибора, и получает JSON с итогом для строки рядом с полем.
	status, out := quickCommandJSON(t, f, url.Values{"type": {"devices.capabilities.mode"},
		"instance": {"program"}, "value": {"pizza"}})
	if status != http.StatusOK || out["ok"] != true || out["text"] != "Команда выполнена." {
		t.Fatalf("режим из панели: %d %v", status, out)
	}
	if _, _, to := f.post("/devices/oven/command", url.Values{"type": {"devices.capabilities.on_off"},
		"instance": {"on"}, "value": {"true"}, "from": {"list"}}); to != "/#d-oven" {
		t.Fatalf("включение духовки: переход %s", to)
	}
	status, out = quickCommandJSON(t, f, url.Values{"type": {"devices.capabilities.range"},
		"instance": {"temperature"}, "value": {"200"}})
	if status != http.StatusOK || out["ok"] != true || out["text"] != "Команда выполнена." {
		t.Fatalf("температура из панели: %d %v", status, out)
	}
	if hc, ok := f.gw.HomeConnect("oven"); !ok {
		t.Fatal("духовка не найдена")
	} else if got := hc.Appliance.State().Values[appliance.OptionSetpointTemperature]; got != 200.0 {
		t.Fatalf("температура после команды: %v, нужно 200", got)
	}
}

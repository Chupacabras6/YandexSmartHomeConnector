package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"hcgateway/internal/appliance"
	"hcgateway/internal/i18n"
	"hcgateway/internal/profile"
)

// Заголовки разделов редактора показывают число сопоставлений и откуда раздел взят,
// разделы свёрнуты, а режимы собраны в одну таблицу с одной настройкой на группу.
func TestEditorAccordionAndModes(t *testing.T) {
	p := &profile.Profile{
		OnOff: "power",
		Modes: []profile.Mode{{Instance: "fan_speed", Option: "Dev.Option.Ventilation",
			Values: map[string]string{"Level01": "one"}}},
	}
	desc := appliance.Description{Options: map[string]appliance.Option{
		"Dev.Option.Ventilation": {Values: []string{"Level01", "Level02"}},
	}}
	f := newFixture(t, demoConfig)
	device := &editTarget{builtin: &profile.Profile{OnOff: "none"}, forDevice: p, device: true, desc: desc}
	v := buildEditor(device, "", "", nil, "", "")
	if got := v.Sections["on_off"].Origin; got != "задано для прибора" {
		t.Errorf("происхождение раздела прибора: %q", got)
	}
	if got := v.Sections["on_off"].CountLabel; got != "1 сопоставление" {
		t.Errorf("сопоставлений в on_off: %q", got)
	}
	if got := v.Sections["modes"].CountLabel; got != "1 сопоставление" {
		t.Errorf("сопоставлений в modes: %q", got)
	}
	typeTarget := &editTarget{builtin: &profile.Profile{OnOff: "none"}, forType: p, desc: desc}
	tv := buildEditor(typeTarget, "", "", nil, "", "")
	if got := tv.Sections["on_off"].Origin; got != "профиль типа" {
		t.Errorf("происхождение раздела типа: %q", got)
	}
	if !v.ModeExtras {
		t.Error("режим с option должен получить свёрнутый блок «Дополнительно»")
	}

	var buf bytes.Buffer
	if err := f.ui.pages["device"].ExecuteTemplate(&buf, "content", &page{Title: "Прибор", Data: &deviceView{Editor: v}}); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	for _, want := range []string{
		`<details class="field editor-section" id="modes">`,
		`data-section-title>Режимы</span>`,
		`<span class="section-count">1 сопоставление</span>`,
		`<span class="section-edits" data-section-edits hidden></span>`,
		`<tbody data-mode="0">`,
		`name="m.0.source" value="Dev.Option.Ventilation"`,
		`name="m.new.k"`,
		`<details class="mode-extra"><summary>Дополнительно</summary>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("нет разметки %q", want)
		}
	}
	for _, unwanted := range []string{
		`<select name="m.0.source"`,
		`name="m.new.source"`,
		`<details class="mode-extra" open`,
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("лишняя разметка %q", unwanted)
		}
	}
}

// Источник нового режима определяется по ключу из описания прибора; старые формы с явным
// source читаются как раньше.
func TestModeSourceFromDescription(t *testing.T) {
	desc := appliance.Description{
		Programs: []string{"Dev.Program.Bake"},
		Options: map[string]appliance.Option{
			"Dev.Option.Ventilation": {Values: []string{"Level01", "Level02"}},
			"Dev.Option.Other":       {Values: []string{"Level02"}},
		},
	}
	tests := []struct {
		name string
		form url.Values
		want profile.Mode
	}{
		{"значение перечисления", url.Values{
			"m.new.instance": {"fan_speed"}, "m.new.k": {"Level01"}, "m.new.v": {"one"},
		}, profile.Mode{Instance: "fan_speed", Option: "Dev.Option.Ventilation", Values: map[string]string{"Level01": "one"}}},
		{"программа прибора", url.Values{
			"m.new.instance": {"program"}, "m.new.k": {"Dev.Program.Bake"}, "m.new.v": {"baking"},
		}, profile.Mode{Instance: "program", Programs: map[string]string{"Dev.Program.Bake": "baking"}}},
		{"старый source", url.Values{
			"m.new.instance": {"fan_speed"}, "m.new.source": {"Dev.Option.Other"},
		}, profile.Mode{Instance: "fan_speed", Option: "Dev.Option.Other", Values: map[string]string{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := parseFieldDesc("modes", tt.form, &desc)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Modes) != 1 {
				t.Fatalf("режимы: %+v", p.Modes)
			}
			got := p.Modes[0]
			if got.Instance != tt.want.Instance || got.Option != tt.want.Option || (got.Programs != nil) != (tt.want.Programs != nil) {
				t.Fatalf("режим: %+v, нужно %+v", got, tt.want)
			}
			if tt.want.Programs != nil {
				if got.Programs["Dev.Program.Bake"] != "baking" {
					t.Fatalf("программы: %+v", got.Programs)
				}
			} else if tt.want.Option != "" && tt.want.Option != "Dev.Option.Other" && got.Values["Level01"] != "one" {
				t.Fatalf("значения: %+v", got.Values)
			}
		})
	}
}

// Подсказки берутся из описания: примеры для пустых имён, «нет у прибора», значения
// переключателей и событий. Сохранённые значения при этом не меняются.
func TestEditorHintsFromDescription(t *testing.T) {
	p := &profile.Profile{
		YandexType: "cooking", OnOff: "power",
		Power: &profile.Power{Setting: "Dev.Setting.Flag", On: "ON"},
		Ranges: []profile.Range{
			{Instance: "temperature", Option: "Dev.Option.Level"},
			{Instance: "temperature", Option: "Dev.Option.Absent"},
		},
		Toggles: []profile.Toggle{
			{Instance: "backlight", Setting: "Dev.Option.Color", On: "RED"},
			{Instance: "mute", Setting: "Dev.Option.Absent"},
		},
		Properties: []profile.Property{
			{Type: "float", Instance: "temperature", Status: "Dev.Option.Level"},
			{Type: "event", Instance: "open", Status: "Dev.Option.Door",
				Values: map[string]string{"Dev.Event.Door.Open": "opened"}},
		},
		Events: &profile.Events{Button: map[string]string{"Dev.Event.Done": "click"}},
	}
	desc := appliance.Description{
		Programs: []string{"Dev.Program.A"},
		Options: map[string]appliance.Option{
			"Dev.Option.Level": {Min: 0, Max: 100},
			"Dev.Option.Color": {Values: []string{"RED", "GREEN"}},
			"Dev.Option.Door":  {Values: []string{"OPEN", "CLOSED"}},
			"Dev.Setting.Flag": {Setting: true, Values: []string{"ON", "OFF"}},
		},
		Events: []string{"Dev.Event.Done", "Dev.Event.Other"},
	}
	v := buildEditor(&editTarget{builtin: p, desc: desc, values: []string{"Dev.Status.Level"},
		now: map[string]any{"Dev.Option.Level": 40.0}}, "", "", nil, "", "")

	if v.Ranges[0].Placeholder != "например Absent" {
		t.Errorf("пример параметра числа: %q", v.Ranges[0].Placeholder)
	}
	if v.Ranges[1].Missing != true || v.Ranges[0].Missing {
		t.Errorf("отметка «нет у прибора» у чисел: %+v", v.Ranges)
	}
	if v.Ranges[0].Hint != "сейчас 40 · от 0 до 100" {
		t.Errorf("подсказка «сейчас» у числа: %q", v.Ranges[0].Hint)
	}
	if !slicesEqual(v.Toggles[0].Values, []string{"RED", "GREEN"}) || v.Toggles[1].Missing != true {
		t.Errorf("значения переключателя из описания: %+v", v.Toggles)
	}
	if v.Toggles[0].On != "RED" {
		t.Errorf("сохранённое значение переключателя изменилось: %q", v.Toggles[0].On)
	}
	if got := v.Events[0].Label; got != "из описания прибора" {
		t.Errorf("событие из описания не подписано: %q", got)
	}
	if got := v.Buttons[len(v.Buttons)-1].Placeholder; !strings.HasPrefix(got, "например ") {
		t.Errorf("пример события: %q", got)
	}
	if len(v.FoodLevel) == 0 || !strings.HasPrefix(v.FoodLevel[len(v.FoodLevel)-1].Placeholder, "например ") {
		t.Errorf("пример события уровня: %+v", v.FoodLevel)
	}
	if !slicesEqual(v.Properties[1].DataValues, []string{"OPEN", "CLOSED"}) ||
		!strings.HasPrefix(v.Properties[1].Rows[len(v.Properties[1].Rows)-1].Placeholder, "например ") {
		t.Errorf("значения события свойства: %+v", v.Properties[1])
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Результат «Проверить» в JSON - короткая строка для места у строки; ошибка команды -
// код ошибки, ошибка введённого значения - её причина. Обычная форма по-прежнему
// переходит к разделу.
func TestProbeJSONResult(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	f.get("/devices/oven")
	post := func(form url.Values) (int, bool, string) {
		t.Helper()
		form.Set("csrf", f.csrf)
		form.Set("version", f.version)
		req, err := http.NewRequest(http.MethodPost, f.hs.URL+"/devices/oven/probe",
			strings.NewReader(form.Encode()))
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
		data, _ := io.ReadAll(resp.Body)
		var out struct {
			OK   bool   `json:"ok"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("ответ не JSON: %q", data)
		}
		return resp.StatusCode, out.OK, out.Text
	}
	if status, ok, text := post(url.Values{"probe": {"program|baking"}}); status != http.StatusOK || !ok ||
		!strings.HasPrefix(text, "Отправлено: ") {
		t.Fatalf("проверка режима: %d %v %q", status, ok, text)
	}
	if status, ok, text := post(url.Values{
		"probe": {"range|0"}, "r.0.instance": {"temperature"}, "r.0.unit": {"unit.temperature.celsius"},
		"probe_num_0": {"180"},
	}); status != http.StatusOK || !ok || text != "Отправлено: 180 °C" {
		t.Fatalf("проверка числа: %d %v %q", status, ok, text)
	}
	if status, ok, text := post(url.Values{"probe": {"program|nonsense"}}); status != http.StatusOK || ok ||
		text != "Ошибка: неверный режим" {
		t.Fatalf("неверный режим: %d %v %q", status, ok, text)
	}
}

// Счётчики черновика и поиска объявляются вспомогательным технологиям, а поля поиска
// получают подписи; англоязычные подписи динамических флажков есть в словаре.
func TestEditorLiveAndLabels(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	_, body := f.get("/devices/oven")
	for _, want := range []string{
		`<span data-draft-count role="status" aria-live="polite"></span>`,
		`<span class="muted" data-mapping-count role="status" aria-live="polite"></span>`,
		`aria-label="Поиск по ключу или умению..."`,
		`aria-label="Все разделы"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("нет разметки доступности: %q", want)
		}
	}
	for _, key := range []string{"Удалить режим", "Удалить сопоставление"} {
		if i18n.Translate(i18n.EN, key) == key {
			t.Errorf("нет английской подписи для %q", key)
		}
	}
}

// Для прибора без собственных сопоставлений вкладка начинается с короткого сценария.
func TestNewDeviceScenario(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	_, body := f.get("/devices/oven")
	for _, want := range []string{`id="start"`, "Предложить сопоставления.", "Проверить черновик.", "Сохранить всё."} {
		if !strings.Contains(body, want) {
			t.Errorf("нет сценария первого запуска: %q", want)
		}
	}
	form := url.Values{"op": {"save"}, "m.0.instance": {"program"},
		"m.0.k.0": {"Cooking.Oven.Program.HeatingMode.HotAir"}, "m.0.v.0": {"baking"}}
	if status, _, _ := f.post("/devices/oven/profile/modes", form); status != http.StatusSeeOther {
		t.Fatalf("сохранение профиля: %d", status)
	}
	if _, body := f.get("/devices/oven"); strings.Contains(body, `id="start"`) {
		t.Error("сценарий остался после сохранения собственного профиля")
	}
}

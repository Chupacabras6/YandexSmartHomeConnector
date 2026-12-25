package web

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"hcgateway/internal/alice"
	"hcgateway/internal/appliance"
	"hcgateway/internal/profile"
)

func TestCount(t *testing.T) {
	for n, want := range map[int]string{1: "1 значение", 3: "3 значения", 5: "5 значений", 11: "11 значений", 21: "21 значение",
		22: "22 значения", 112: "112 значений"} {
		if got := count(n, "значение", "значения", "значений"); got != want {
			t.Errorf("count(%d) = %q, нужно %q", n, got, want)
		}
	}
}

// Пустой раздел «Не сопоставлено» объясняет, что несопоставленных значений нет, и ведёт
// в редактор.
func TestUnmappedEmptyState(t *testing.T) {
	f := newFixture(t, demoConfig)
	var buf bytes.Buffer
	data := &deviceView{Editor: &editorView{}}
	if err := f.ui.pages["device"].ExecuteTemplate(&buf, "content", &page{Title: "Прибор", Data: data}); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	for _, want := range []string{`<section class="field" id="unmapped">`,
		`Значений, которые остались без сопоставления, сейчас нет. Они появятся здесь, когда прибор их пришлёт.`,
		`<a class="button" href="#map-editor">Открыть редактор</a>`} {
		if !strings.Contains(body, want) {
			t.Errorf("пустое «Не сопоставлено»: нет %s", want)
		}
	}
}

// Строки сводки несут точное поле редактора для перехода «Изменить», вид и instance
// умения для поиска, а также заголовок и число строк раздела.
func TestMapRowTargets(t *testing.T) {
	p := &profile.Profile{
		OnOff: "none",
		Power: &profile.Power{Setting: "key.set", On: "on", Off: "off", State: "key.state", Idle: []string{"idle"}, Allowed: "key.allowed"},
		Modes: []profile.Mode{
			{Instance: "program", Programs: map[string]string{"prog.a": "soup"}},
			{Instance: "oven_mode", Option: "key.opt", Values: map[string]string{"a": "b"}},
		},
		Ranges:     []profile.Range{{Instance: "temperature", Option: "key.range"}},
		Toggles:    []profile.Toggle{{Instance: "light", Setting: "key.toggle"}},
		Color:      &profile.Color{Setting: "color.set", Hue: "color.hue", Saturation: "color.sat", Temperature: "color.temp"},
		Properties: []profile.Property{{Type: "float", Instance: "remaining", Status: "key.stat"}},
		Events: &profile.Events{Button: map[string]string{"ev.btn": "single"}, FoodLevel: []string{"ev.food"},
			WaterLevelIfKnown: []string{"ev.water"}},
	}
	st := &appliance.State{Values: map[string]any{"key.toggle": true, "ev.water": "present"}}
	rows := mapRows(p, st, fakeDevice{})
	type want struct{ target, kind, instance string }
	byKey := map[string]mapRow{}
	var program mapRow
	for _, r := range rows {
		if r.Program {
			program = r
		} else {
			byKey[r.Key] = r
		}
	}
	wants := map[string]want{
		"key.set":     {"controls:power_setting power_on power_off on_off", alice.CapOnOff, "on"},
		"key.state":   {"controls:power_state power_idle on_off", alice.CapOnOff, "on"},
		"key.allowed": {"controls:power_allowed on_off", alice.CapOnOff, "on"},
		"key.opt":     {"m:1", alice.CapMode, "oven_mode"},
		"key.range":   {"r:0", alice.CapRange, "temperature"},
		"key.toggle":  {"t:0", alice.CapToggle, "light"},
		"color.set":   {"controls:color_setting", alice.CapColor, "hsv"},
		"color.hue":   {"controls:color_hue color_hue_max", alice.CapColor, "hsv"},
		"color.sat":   {"controls:color_saturation", alice.CapColor, "hsv"},
		"color.temp":  {"controls:color_temperature color_min_k color_max_k", alice.CapColor, "temperature_k"},
		"key.stat":    {"p:0", alice.PropFloat, "remaining"},
		"ev.btn":      {"event:ev.btn", alice.PropEvent, "button"},
		"ev.food":     {"food:ev.food", alice.PropEvent, "food_level"},
		"ev.water":    {"water:ev.water", alice.PropEvent, "water_level"},
	}
	for key, w := range wants {
		r, ok := byKey[key]
		if !ok {
			t.Errorf("в сводке нет строки %q", key)
			continue
		}
		if r.Target != w.target || r.Kind != w.kind || r.Instance != w.instance {
			t.Errorf("строка %q: target=%q kind=%q instance=%q, нужно %+v", key, r.Target, r.Kind, r.Instance, w)
		}
	}
	if program.Target != "m:0" || program.Kind != alice.CapMode || program.Instance != "program" {
		t.Errorf("строка программы прибора: %+v", program)
	}
	groups := map[string]struct {
		title string
		count int
	}{
		"on_off":     {"Что делает «включи»", 3},
		"modes":      {"Режимы", 2},
		"ranges":     {"Числовые параметры", 1},
		"toggles":    {"Переключатели", 1},
		"color":      {"Цвет", 4},
		"properties": {"Свойства", 1},
		"events":     {"События прибора", 3},
	}
	for _, r := range rows {
		g, ok := groups[r.Section]
		if !ok || r.SectionTitle != g.title || r.SectionCount != g.count {
			t.Errorf("раздел %q: заголовок %q, строк %d", r.Section, r.SectionTitle, r.SectionCount)
		}
	}
}

// Сводка на вкладке «Сопоставления»: функция прибора и её значение, пересчёт и умение Алисы.
// У полей редактора - значение сейчас и пределы, у показания - пересчёт значения сейчас.
func TestMapSummary(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	_, body := f.get("/devices/oven")
	for _, want := range []string{`id="summary"`, `<tbody id="mappings">`, `<td>программа прибора</td><td>не идёт</td>`,
		`data-group="on_off"`, `<span class="map-group-title">Что делает «включи»</span>`,
		`data-group="modes"`, `<span class="map-group-title">Режимы</span>`,
		`data-target="m:0"`, `data-target="r:0"`, `data-target="p:1"`,
		`<code title="Cooking.Oven.Status.CurrentCavityTemperature">CurrentCavityTemperature</code><span class="map-key">`,
		`<span class="tech map-key-text">Cooking.Oven.Status.CurrentCavityTemperature</span>`,
		`<button type="button" class="ghost map-copy" data-copy-key>Копировать имя</button>`,
		`<td>22</td>`, `<a href="#properties">Изменить</a>`, `data-mapping-reset`,
		`<datalist id="dl-numeric" data-keys>`, `<option value="Cooking.Oven.Option.SetpointTemperature" label="от 30 до 275">`,
		`<option value="Cooking.Oven.Status.CurrentCavityTemperature" label="сейчас 22" data-now="22">`,
		`<span class="hint" data-hint>сейчас 22</span>`, `<p class="hint" data-result data-raw="22">сейчас 22 → 22 °C</p>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("на странице прибора нет %s", want)
		}
	}
	// Работающая программа отмечена в таблице режима.
	form := url.Values{"type": {"devices.capabilities.on_off"}, "instance": {"on"}, "value": {"true"}}
	f.post("/devices/oven/command", form)
	if _, body = f.get("/devices/oven"); !strings.Contains(body, `<span class="chip run">сейчас</span>`) {
		t.Fatal("работающая программа не отмечена")
	}
}

// Предупреждения редактора: функция не того вида и функция, которую меняют два умения.
func TestEditorWarnings(t *testing.T) {
	tg := &editTarget{builtin: &profile.Profile{YandexType: "cooking", OnOff: "none",
		Ranges:     []profile.Range{{Instance: "temperature", Option: "flag"}, {Instance: "brightness", Option: "level"}},
		Toggles:    []profile.Toggle{{Instance: "backlight", Setting: "level"}, {Instance: "keep_warm", Setting: "mode"}},
		Properties: []profile.Property{{Type: "float", Instance: "temperature", Status: "mode"}}},
		desc: appliance.Description{Options: map[string]appliance.Option{"mode": {Values: []string{"A", "B", "C"}}, "level": {Min: 0, Max: 100}}},
		now:  map[string]any{"flag": true, "level": 40.0, "mode": "A"}}
	v := buildEditor(tg, "", "", nil, "", "")
	for i, want := range []string{"у функции значения да/нет: числу Алисы она не подходит", "эту функцию уже меняет Переключатель «Подсветка»"} {
		if !strings.Contains(v.Ranges[i].Warn, want) {
			t.Fatalf("число %d: %q, нужно %q", i, v.Ranges[i].Warn, want)
		}
	}
	if w := v.Toggles[0].Warn; !strings.Contains(w, "у функции число") || !strings.Contains(w, "Число «Яркость»") {
		t.Fatalf("переключатель на число: %q", w)
	}
	if w := v.Toggles[1].Warn; !strings.Contains(w, "задайте значения «включено» и «выключено»") {
		t.Fatalf("переключатель на список: %q", w)
	}
	if v.Properties[0].Fit != "у функции значения из списка: показанию Алисы она не подходит" {
		t.Fatalf("показание на список: %q", v.Properties[0].Fit)
	}
	if v.Ranges[1].Hint != "сейчас 40 · от 0 до 100" {
		t.Fatalf("подсказка: %q", v.Ranges[1].Hint)
	}
}

// Предпросмотр словами: что добавится, изменится и пропадёт; JSON - свёрнутым блоком.
func TestPreviewWords(t *testing.T) {
	cur := []alice.DeviceInfo{{ID: "oven", Name: "Духовка", Type: "devices.types.cooking", Capabilities: []alice.Capability{
		{Type: alice.CapOnOff},
		{Type: alice.CapRange, Parameters: alice.RangeParams{Instance: "temperature", Unit: "unit.temperature.celsius", Range: alice.RangeLimit{Min: 30, Max: 275, Precision: 5}}},
		{Type: alice.CapToggle, Parameters: alice.InstanceParams{Instance: "pause"}}}}}
	next := []alice.DeviceInfo{{ID: "oven", Name: "Духовка", Type: "devices.types.cooking.kettle", Capabilities: []alice.Capability{
		{Type: alice.CapOnOff},
		{Type: alice.CapRange, Parameters: alice.RangeParams{Instance: "temperature", Unit: "unit.temperature.celsius", Range: alice.RangeLimit{Min: 40, Max: 250, Precision: 5}}},
		{Type: alice.CapToggle, Parameters: alice.InstanceParams{Instance: "backlight"}}}}}
	v := previewOf(next, cur, "{}")
	got := map[string]string{}
	for _, it := range v.Devices[0].Items {
		got[it.Tech] = it.Change
	}
	if got["on_off"] != "" || got["range temperature"] != "изменится" || got["toggle backlight"] != "добавится" ||
		got["toggle pause"] != "пропадёт" || v.Devices[0].TypeChange != "изменится" {
		t.Fatalf("предпросмотр: %v, тип %q", got, v.Devices[0].TypeChange)
	}
	if previewOf(next, cur, "") != nil {
		t.Fatal("предпросмотр без JSON")
	}
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	f.get("/devices/oven")
	status, body, _ := f.post("/devices/oven/profile/yandex_type", url.Values{"yandex_type": {"cooking.kettle"}, "op": {"preview"}})
	if status != http.StatusOK || !strings.Contains(body, `<span class="chip warn">тип изменится</span>`) ||
		!strings.Contains(body, "<summary>JSON для Яндекса</summary>") || !strings.Contains(body, "не изменится") {
		t.Fatalf("предпросмотр на странице: %d", status)
	}
}

// Значение с другим именем видно в сводке, в редакторе и в таблице значений прибора.
func TestStatusOtherName(t *testing.T) {
	const status, other = "Cooking.Oven.Status.CurrentCavityTemperature", "Cooking.Oven.Status.Cavity.001.CurrentTemperature"
	p := profile.BuiltinProfile("Oven")
	st := &appliance.State{Values: map[string]any{other: 91.0}}
	found := false
	for _, r := range mapRows(p, st, fakeDevice{}) {
		if r.Key == status {
			found = true
			if r.Now != "91" {
				t.Errorf("сводка: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("в сводке нет температуры")
	}
	v := buildEditor(&editTarget{builtin: p, now: profile.WithStatusNames(st.Values)}, "", "", nil, "", "")
	for _, pv := range v.Properties {
		if pv.Status == status && pv.Hint != "сейчас 91" {
			t.Errorf("подсказка редактора: %q", pv.Hint)
		}
	}
	if got := mappings(p)[other]; !strings.Contains(got, "float temperature") {
		t.Errorf("таблица значений: %q", got)
	}
	// Подсветка камеры в сводке - только у прибора с такой настройкой.
	const light = "Cooking.Oven.Setting.Light.Cavity.001.Power"
	hasLight := func(values map[string]any) bool {
		return slices.ContainsFunc(mapRows(p, &appliance.State{Values: values}, fakeDevice{}), func(r mapRow) bool { return r.Key == light })
	}
	if hasLight(st.Values) || !hasLight(map[string]any{light: true}) {
		t.Error("подсветка камеры в сводке")
	}
}

// Составные значения - JSON, а не вид Go; незанятые избранные отделены от остальных значений.
func TestValueDisplay(t *testing.T) {
	for want, v := range map[string]any{
		`{"length":0,"list":[]}`:           map[string]any{"length": 0.0, "list": []any{}},
		`{"tz":"UTC0","tzName":"Etc/UTC"}`: map[string]any{"tz": "UTC0", "tzName": "Etc/UTC"},
		`[1,"a"]`:                          []any{1.0, "a"},
		"91":                               91.0,
		"строка":                           "строка",
		"true":                             true,
		"":                                 nil,
	} {
		if got := formatValue(v); got != want {
			t.Errorf("%v: %q, нужно %q", v, got, want)
		}
	}
	const prefix = "BSH.Common.Setting.Favorite."
	values := map[string]any{prefix + "001.Functionality": favoriteOff, prefix + "001.Name": "",
		prefix + "002.Functionality": "BSH.Common.EnumType.Favorite.Functionality.Program", prefix + "002.Name": "",
		prefix + "003.Name": "", "BSH.Common.Setting.Favorites.SortOrder": "x"}
	for key, want := range map[string]bool{prefix + "001.Functionality": true, prefix + "001.Name": true, prefix + "002.Name": false,
		prefix + "003.Name": false, "BSH.Common.Setting.Favorites.SortOrder": false, "other": false} {
		if got := emptyFavorite(values, key); got != want {
			t.Errorf("%s: %v", key, got)
		}
	}
}

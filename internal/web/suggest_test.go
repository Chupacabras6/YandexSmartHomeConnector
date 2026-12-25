package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"hcgateway/internal/appliance"
	"hcgateway/internal/i18n"
	"hcgateway/internal/profile"
)

func f64(v float64) *float64 { return &v }

func TestCorpusEntriesValues(t *testing.T) {
	p := &profile.Profile{
		Modes: []profile.Mode{{
			Instance: "program", Programs: map[string]string{"Dev.Program.Bake": "baking"},
		}, {
			Instance: "temp_mode", Option: "Dev.Option.TempMode",
			Values:     map[string]string{"Dev.Option.TempMode.A": "normal"},
			AlsoValues: map[string]string{"Dev.Option.TempMode.B": "eco"},
		}},
		Ranges: []profile.Range{{
			Instance: "temperature", Option: "Dev.Option.Setpoint", FallbackOption: "Dev.Option.Setpoint2",
			Unit: "celsius", Min: f64(30), Max: f64(275), Precision: f64(5),
		}},
		Toggles: []profile.Toggle{
			{Instance: "pause"},
			{Instance: "backlight", Setting: "Dev.Setting.Light", On: "ON", Off: "OFF"},
		},
		Color: &profile.Color{
			Setting: "Dev.Setting.Color", Hue: "Dev.Status.Hue",
			Saturation: "Dev.Status.Saturation", Temperature: "Dev.Setting.Temp",
		},
		Properties: []profile.Property{
			{Type: "float", Instance: "temperature", Status: "Dev.Status.Temp", Unit: "celsius",
				Min: f64(1), Max: f64(9), Volume: f64(1.7), Convert: profile.WeightToPercent},
			{Type: "event", Instance: "open", Status: "Dev.Status.Door",
				Values: map[string]string{"Dev.Event.Door.Open": "opened"}},
		},
		Events: &profile.Events{
			Button:            map[string]string{"Dev.Event.Done": "click"},
			FoodLevel:         []string{"Dev.Event.FoodLow"},
			WaterLevel:        []string{"Dev.Event.WaterLow"},
			WaterLevelIfKnown: []string{"Dev.Event.WaterEmpty"},
			Empty:             []string{"Dev.Event.WaterEmpty"},
		},
		OnOff: "power",
		Power: &profile.Power{Setting: "Dev.Setting.Power", On: "ON", Off: "OFF", State: "Dev.Status.Power",
			Idle: []string{"OFF"}, Allowed: "Dev.Status.Allowed"},
	}
	entries := map[string]corpusEntry{}
	for _, e := range corpusForProfile(p) {
		entries[e.Key] = e
	}
	get := func(key string) suggestItem {
		t.Helper()
		e, ok := entries[key]
		if !ok {
			t.Fatalf("нет записи для %q", key)
		}
		return e.Target
	}

	if got := get("Dev.Program.Bake"); got.Section != "modes" || got.Type != "mode" || got.Instance != "program" || got.Value != "baking" || got.Option != "" {
		t.Errorf("программа режима: %+v", got)
	}
	if got := get("Dev.Option.TempMode.A"); got.Section != "modes" || got.Instance != "temp_mode" || got.Value != "normal" || got.Option != "Dev.Option.TempMode" {
		t.Errorf("значение режима: %+v", got)
	}
	if got := get("Dev.Option.TempMode.B"); got.Instance != "temp_mode" || got.Value != "eco" || got.Option != "Dev.Option.TempMode" {
		t.Errorf("also значения режима: %+v", got)
	}
	if _, ok := entries["Dev.Option.TempMode"]; ok {
		t.Error("имя настройки режима не должно попадать в корпус как отдельное умение")
	}
	for _, key := range []string{"Dev.Option.Setpoint", "Dev.Option.Setpoint2"} {
		got := get(key)
		if got.Section != "ranges" || got.Type != "range" || got.Instance != "temperature" || got.Unit != "celsius" ||
			got.Min == nil || *got.Min != 30 || got.Max == nil || *got.Max != 275 || got.Precision == nil || *got.Precision != 5 {
			t.Errorf("диапазон %s: %+v", key, got)
		}
	}
	if got := get(appliance.CommandPause); got.Section != "toggles" || !got.Pause || got.Instance != "pause" || got.On != "" {
		t.Errorf("пауза: %+v", got)
	}
	if got := get("Dev.Setting.Light"); got.Section != "toggles" || got.Instance != "backlight" || got.On != "ON" || got.Off != "OFF" {
		t.Errorf("переключатель: %+v", got)
	}
	for key, field := range map[string]string{"Dev.Setting.Color": "color_setting", "Dev.Status.Hue": "color_hue",
		"Dev.Status.Saturation": "color_saturation", "Dev.Setting.Temp": "color_temperature"} {
		if got := get(key); got.Section != "color" || got.Field != field {
			t.Errorf("цвет %s: %+v", key, got)
		}
	}
	if got := get("Dev.Status.Temp"); got.Section != "properties" || got.PropertyType != "float" || got.Instance != "temperature" ||
		got.Unit != "celsius" || got.Convert != profile.WeightToPercent || got.Volume == nil || *got.Volume != 1.7 ||
		got.Min == nil || *got.Min != 1 || got.Max == nil || *got.Max != 9 {
		t.Errorf("числовое свойство: %+v", got)
	}
	if got := get("Dev.Status.Door"); got.Section != "properties" || got.PropertyType != "event" ||
		got.Values["Dev.Event.Door.Open"] != "opened" || got.Instance != "open" {
		t.Errorf("событийное свойство: %+v", got)
	}
	if got := get("Dev.Event.Done"); got.Section != "events" || got.Value != "click" || got.Field != "" {
		t.Errorf("кнопка события: %+v", got)
	}
	if got := get("Dev.Event.FoodLow"); got.Section != "events" || got.Field != "food" || got.Instance != "food_level" || got.Value != "low" {
		t.Errorf("уровень еды: %+v", got)
	}
	if got := get("Dev.Event.WaterLow"); got.Field != "water" || got.Instance != "water_level" || got.Value != "low" {
		t.Errorf("уровень воды: %+v", got)
	}
	if got := get("Dev.Event.WaterEmpty"); got.Field != "water" || got.Value != "empty" {
		t.Errorf("пустой уровень воды: %+v", got)
	}
	if got := get("Dev.Setting.Power"); got.Section != "on_off" || got.Value != "power" || got.Power == nil ||
		got.Power.On != "ON" || got.Power.Off != "OFF" || got.Power.State != "Dev.Status.Power" ||
		!slices.Equal(got.Power.Idle, []string{"OFF"}) || got.Power.Allowed != "Dev.Status.Allowed" {
		t.Errorf("питание через свойство: %+v", got)
	}
}

func TestCorpusProgramPower(t *testing.T) {
	entries := corpusForProfile(&profile.Profile{OnOff: "program"})
	if len(entries) != 1 || entries[0].Key != appliance.StatusOperationState ||
		entries[0].Target.Section != "on_off" || entries[0].Target.Value != "program" || entries[0].Target.Power != nil {
		t.Fatalf("питание программой: %+v", entries)
	}
	entries = corpusForProfile(&profile.Profile{OnOff: "power"})
	if len(entries) != 1 || entries[0].Key != appliance.SettingPowerState ||
		entries[0].Target.Value != "power" || entries[0].Target.Power != nil {
		t.Fatalf("питание настройкой по умолчанию: %+v", entries)
	}
}

func TestSuggestMatching(t *testing.T) {
	p := &profile.Profile{Modes: []profile.Mode{{
		Instance: "program", Programs: map[string]string{"Dev.Program.HotAir": "baking"},
	}}}
	idx := newSuggestIndex(corpusForProfile(p))

	tests := []struct {
		name  string
		names []string
		want  []string
	}{
		{"точное имя", []string{"Dev.Program.HotAir"}, []string{"baking"}},
		{"другой регистр", []string{"dev.program.hotair"}, []string{"baking"}},
		{"ключевое слово", []string{"Vendor.Oven.HotAir"}, []string{"baking"}},
		{"ключевое слово другим регистром", []string{"my.HOTAIR"}, []string{"baking"}},
		{"неизвестное имя", []string{"Vendor.Oven.Unknown"}, nil},
		{"повтор имени", []string{"Dev.Program.HotAir", "dev.program.hotair"}, []string{"baking"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := finishSuggestions(suggestFromIndex(idx, tc.names, nil))
			var values []string
			for _, it := range got {
				values = append(values, it.Value)
				if it.Name == "" || it.Section != "modes" || it.Type != "mode" {
					t.Errorf("цель: %+v", it)
				}
			}
			if !slices.Equal(values, tc.want) {
				t.Fatalf("значения=%v, ждали %v", values, tc.want)
			}
		})
	}
}

func TestSuggestAmbiguity(t *testing.T) {
	twoRanges := newSuggestIndex([]corpusEntry{
		{Key: "Dev.A.Option.Shared", Target: suggestItem{Section: "ranges", Type: "range", Instance: "temperature"}},
		{Key: "Dev.B.Option.Shared", Target: suggestItem{Section: "ranges", Type: "range", Instance: "brightness"}},
	})
	if got := suggestFromIndex(twoRanges, []string{"Vendor.Device.Shared"}, nil); len(got) != 0 {
		t.Fatalf("ключевое слово с двумя умениями дало предложение: %+v", got)
	}
	// Точное имя одного умения главнее неоднозначного ключевого слова.
	exactWins := newSuggestIndex([]corpusEntry{
		{Key: "Dev.A.Option.Shared", Target: suggestItem{Section: "ranges", Type: "range", Instance: "temperature"}},
		{Key: "Vendor.Device.Shared", Target: suggestItem{Section: "modes", Type: "mode", Instance: "program", Value: "baking"}},
		{Key: "Other.B.Option.Shared", Target: suggestItem{Section: "modes", Type: "mode", Instance: "program", Value: "eco"}},
	})
	got := suggestFromIndex(exactWins, []string{"vendor.device.shared"}, nil)
	if len(got) != 1 || got[0].Section != "modes" || got[0].Value != "baking" || got[0].Match != "exact" {
		t.Fatalf("точное совпадение не выбрано: %+v", got)
	}

	twoExact := newSuggestIndex([]corpusEntry{
		{Key: "Dev.Same.Name", Target: suggestItem{Section: "ranges", Type: "range", Instance: "temperature"}},
		{Key: "Dev.Same.Name", Target: suggestItem{Section: "ranges", Type: "range", Instance: "brightness"}},
	})
	if got := suggestFromIndex(twoExact, []string{"dev.same.name"}, nil); len(got) != 0 {
		t.Fatalf("точное имя с двумя умениями дало предложение: %+v", got)
	}

	// Два имени с одной целью - не неоднозначность.
	sameTarget := newSuggestIndex([]corpusEntry{
		{Key: "Dev.A.Option.Shared", Target: suggestItem{Section: "ranges", Type: "range", Instance: "temperature"}},
		{Key: "dev.b.option.shared", Target: suggestItem{Section: "ranges", Type: "range", Instance: "temperature"}},
	})
	got = suggestFromIndex(sameTarget, []string{"Vendor.Device.Shared"}, nil)
	if len(got) != 1 || got[0].Instance != "temperature" || got[0].Match != "keyword" {
		t.Fatalf("одна цель на два ключа: %+v", got)
	}
}

func TestSuggestTypeOnlyOwnAndCommon(t *testing.T) {
	washer := profile.BuiltinProfile("Washer")
	if washer == nil || len(washer.Modes) == 0 || len(washer.Modes[0].Programs) == 0 {
		t.Fatal("нет встроенного профиля стиральной машины")
	}
	var washerProgram string
	for k := range washer.Modes[0].Programs {
		washerProgram = k
		break
	}
	oven := profile.BuiltinProfile("Oven")
	// Чужая программа не должна предлагаться духовке, даже если имя известно стиральной машине.
	desc := appliance.Description{Type: "Oven", Programs: []string{washerProgram}}
	for _, it := range suggestFor(desc, oven, oven, nil) {
		if strings.EqualFold(it.Name, washerProgram) {
			t.Fatalf("духовке предложена программа стиральной машины: %+v", it)
		}
	}
	// Своя программа духовки предлагается.
	desc = appliance.Description{Type: "Oven", Programs: []string{"Cooking.Oven.Program.HeatingMode.HotAir"}}
	found := false
	for _, it := range suggestFor(desc, oven, oven, nil) {
		if it.Name == "Cooking.Oven.Program.HeatingMode.HotAir" && it.Section == "modes" && it.Value == "baking" {
			found = true
		}
	}
	if !found {
		t.Fatal("нет предложения для HotAir")
	}
	// Тип без встроенного профиля получает только общие имена BSH.Common.*.
	desc = appliance.Description{Type: "UnknownBrand", Options: map[string]appliance.Option{
		appliance.SettingPowerState: {Key: appliance.SettingPowerState},
		"Vendor.Unknown.Thing":      {Key: "Vendor.Unknown.Thing"},
	}}
	items := suggestFor(desc, nil, nil, nil)
	for _, it := range items {
		if it.Name == "Vendor.Unknown.Thing" {
			t.Fatalf("для незнакомого типа предложено неизвестное имя: %+v", it)
		}
	}
	found = false
	for _, it := range items {
		if it.Name == appliance.SettingPowerState && it.Section == "on_off" && it.Value == "power" {
			found = true
		}
	}
	if !found {
		t.Fatalf("нет общего имени BSH.Common.Setting.PowerState: %+v", items)
	}
}

func TestSuggestOnOffKeepsOvenProgram(t *testing.T) {
	oven := profile.BuiltinProfile("Oven")
	desc := appliance.Description{Type: "Oven", Options: map[string]appliance.Option{
		appliance.SettingPowerState: {Key: appliance.SettingPowerState},
	}}
	for _, it := range suggestFor(desc, oven, oven, nil) {
		if it.Section == "on_off" {
			t.Fatalf("духовке предложено включение %q вместо программы: %+v", it.Value, it)
		}
	}
}

func TestSuggestionConfigured(t *testing.T) {
	p := &profile.Profile{
		OnOff:          "power",
		DefaultProgram: "Cooking.Oven.Program.HeatingMode.HotAir",
		Power:          &profile.Power{Setting: "Dev.Setting.Power", On: "ON", Off: "OFF"},
		Modes: []profile.Mode{
			{Instance: "program", Programs: map[string]string{"Dev.Program.HotAir": "baking"}},
			{Instance: "temp_mode", Option: "Dev.Option.Temp", Values: map[string]string{"Dev.Option.Temp.A": "normal"},
				AlsoValues: map[string]string{"Dev.Option.Temp.B": "eco"}},
		},
		Ranges: []profile.Range{
			{Instance: "temperature", Option: "Dev.Option.Temp", FallbackOption: "Dev.Option.Temp2"},
		},
		Toggles: []profile.Toggle{
			{Instance: "pause"},
			{Instance: "backlight", Setting: "Dev.Setting.Light"},
		},
		Color: &profile.Color{Setting: "Dev.Setting.Color", Hue: "Dev.Status.Hue", Saturation: "Dev.Status.Sat", Temperature: "Dev.Setting.Temp"},
		Properties: []profile.Property{
			{Type: "float", Instance: "temperature", Status: "Dev.Status.Temp"},
			{Type: "event", Instance: "open", Status: "Dev.Status.Door"},
		},
		Events: &profile.Events{
			Button:     map[string]string{"Dev.Event.Done": "click", "*_COMPLETE": "double_click"},
			FoodLevel:  []string{"Dev.Event.FoodLow"},
			WaterLevel: []string{"Dev.Event.WaterLow", "Dev.Event.WaterEmpty"},
		},
	}
	tests := []struct {
		name string
		it   suggestItem
		want bool
	}{
		{"режим по программе", suggestItem{Section: "modes", Type: "mode", Name: "Dev.Program.HotAir", Instance: "program", Value: "baking"}, true},
		{"режим по программе другое значение", suggestItem{Section: "modes", Name: "Dev.Program.HotAir", Instance: "program", Value: "eco"}, false},
		{"режим по значению перечисления", suggestItem{Section: "modes", Type: "mode", Name: "Dev.Option.Temp.A", Instance: "temp_mode", Value: "normal", Option: "Dev.Option.Temp"}, true},
		{"режим по запасному значению", suggestItem{Section: "modes", Type: "mode", Name: "Dev.Option.Temp.B", Instance: "temp_mode", Value: "eco", Option: "Dev.Option.Temp"}, true},
		{"диапазон по основной настройке", suggestItem{Section: "ranges", Name: "Dev.Option.Temp", Instance: "temperature"}, true},
		{"диапазон по запасной настройке", suggestItem{Section: "ranges", Name: "Dev.Option.Temp2", Instance: "temperature"}, true},
		{"пауза", suggestItem{Section: "toggles", Name: appliance.CommandPause, Instance: "pause", Pause: true}, true},
		{"переключатель с умолчаниями", suggestItem{Section: "toggles", Name: "Dev.Setting.Light", Instance: "backlight", On: "true", Off: "false"}, true},
		{"переключатель с другими значениями", suggestItem{Section: "toggles", Name: "Dev.Setting.Light", Instance: "backlight", On: "ON", Off: "OFF"}, false},
		{"цвет-команда", suggestItem{Section: "color", Name: "Dev.Setting.Color", Field: "color_setting"}, true},
		{"цвет-оттенок", suggestItem{Section: "color", Name: "Dev.Status.Hue", Field: "color_hue"}, true},
		{"цвет-насыщенность", suggestItem{Section: "color", Name: "Dev.Status.Sat", Field: "color_saturation"}, true},
		{"цвет-температура", suggestItem{Section: "color", Name: "Dev.Setting.Temp", Field: "color_temperature"}, true},
		{"числовое свойство", suggestItem{Section: "properties", Name: "Dev.Status.Temp", PropertyType: "float", Instance: "temperature"}, true},
		{"событийное свойство", suggestItem{Section: "properties", Name: "Dev.Status.Door", PropertyType: "event", Instance: "open"}, true},
		{"кнопка события", suggestItem{Section: "events", Name: "Dev.Event.Done", Value: "click"}, true},
		{"кнопка события по шаблону", suggestItem{Section: "events", Name: "Dev.Event.Done_COMPLETE", Value: "double_click"}, true},
		{"уровень еды", suggestItem{Section: "events", Name: "Dev.Event.FoodLow", Field: "food", Value: "low"}, true},
		{"уровень воды", suggestItem{Section: "events", Name: "Dev.Event.WaterEmpty", Field: "water", Value: "empty"}, true},
		{"включение power", suggestItem{Section: "on_off", Name: "Dev.Setting.Power", Value: "power",
			Power: &suggestPower{On: "ON", Off: "OFF"}}, true},
		{"включение power без данных свойства", suggestItem{Section: "on_off", Name: "Dev.Setting.Power", Value: "power"}, false},
		{"программа по умолчанию", suggestItem{Section: "default_program", Name: "Cooking.Oven.Program.HeatingMode.HotAir"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := suggestionConfigured(p, tc.it); got != tc.want {
				t.Fatalf("configured=%v, ждали %v", got, tc.want)
			}
		})
	}

	if suggestionConfigured(&profile.Profile{OnOff: "program"}, suggestItem{Section: "on_off", Value: "power"}) {
		t.Fatal("программное включение не должно считать power настроенным")
	}
	if !suggestionConfigured(&profile.Profile{OnOff: "program"}, suggestItem{Section: "on_off", Value: "program"}) {
		t.Fatal("программное включение не распознано")
	}
	if suggestionConfigured(nil, suggestItem{Section: "modes", Name: "Dev.Program.HotAir", Instance: "program", Value: "baking"}) {
		t.Fatal("без профиля ничего не настроено")
	}
}

func TestSuggestOrderAndEmpty(t *testing.T) {
	desc := appliance.Description{Type: "Oven", Programs: []string{
		"Vendor.Z.HotAir", "Vendor.A.HotAir", "Cooking.Oven.Program.HeatingMode.HotAir",
	}, Options: map[string]appliance.Option{
		"Cooking.Oven.Option.SetpointTemperature": {Key: "Cooking.Oven.Option.SetpointTemperature"},
	}}
	builtin := profile.BuiltinProfile("Oven")
	first := suggestFor(desc, builtin, builtin, nil)
	second := suggestFor(desc, builtin, builtin, nil)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("порядок предложений зависит от повтора")
	}
	ranks := map[string]int{"default_program": 1, "modes": 2, "ranges": 3}
	last := -1
	for _, it := range first {
		r, ok := ranks[it.Section]
		if !ok {
			t.Fatalf("неожиданный раздел %q в %+v", it.Section, it)
		}
		if r < last {
			t.Fatalf("разделы не по порядку редактора: %+v", first)
		}
		last = r
	}
	empty := suggestFor(appliance.Description{Type: "UnknownBrand"}, nil, nil, nil)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("пустой ответ должен быть не nil и без элементов: %#v", empty)
	}
}

func TestSuggestNamesLimits(t *testing.T) {
	desc := appliance.Description{Type: "Oven"}
	for i := 0; i < maxSuggestNames+100; i++ {
		desc.Programs = append(desc.Programs, fmt.Sprintf("prog.%04d", i))
	}
	desc.Programs = append(desc.Programs, "prog.0001", "PROG.0002", strings.Repeat("x", maxSuggestNameLen+1))
	names := suggestNames(desc, []string{"prog.0003", ""})
	if len(names) != maxSuggestNames {
		t.Fatalf("имён %d, ждали %d", len(names), maxSuggestNames)
	}
	if !slices.IsSorted(names) {
		t.Fatal("имена не отсортированы")
	}
	seen := map[string]bool{}
	for _, name := range names {
		key := normalizeName(name)
		if len(name) > maxSuggestNameLen {
			t.Fatalf("длинное имя прошло: %q", name)
		}
		if seen[key] {
			t.Fatalf("повтор имени без учёта регистра: %q", name)
		}
		seen[key] = true
	}
}

func TestFinishSuggestionsLimit(t *testing.T) {
	items := make([]suggestItem, 0, maxSuggestions+20)
	for i := 0; i < maxSuggestions+20; i++ {
		items = append(items, suggestItem{Name: fmt.Sprintf("p.%03d", i), Section: "modes", Type: "mode", Instance: "program", Value: "baking"})
	}
	got := finishSuggestions(items)
	if len(got) != maxSuggestions {
		t.Fatalf("предложений %d, ждали %d", len(got), maxSuggestions)
	}
	if !slices.IsSortedFunc(got, func(a, b suggestItem) int {
		if a.Section != b.Section {
			return strings.Compare(a.Section, b.Section)
		}
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Fatal("предложения не отсортированы по имени")
	}
}

func TestSuggestHTTP(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	f.get("/devices/oven")

	// Скрипт без CSRF-токена получает 403.
	status, _, _ := f.do(http.MethodPost, "/devices/oven/profile/suggest", nil)
	if status != http.StatusForbidden {
		t.Fatalf("без CSRF: %d", status)
	}

	// Токен в заголовке X-CSRF-Token - как отправляет скрипт.
	postHeader := func(header string) (int, string, *http.Response) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, f.hs.URL+"/devices/oven/profile/suggest", nil)
		if header != "" {
			req.Header.Set("X-CSRF-Token", header)
		}
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
		resp, err := f.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(data), resp
	}
	status, body, resp := postHeader(f.csrf)
	if status != http.StatusOK {
		t.Fatalf("с X-CSRF-Token: %d %s", status, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type: %q", ct)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control: %q", resp.Header.Get("Cache-Control"))
	}
	var parsed struct {
		Suggestions []suggestItem `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("разбор JSON: %v\n%s", err, body)
	}
	if parsed.Suggestions == nil {
		t.Fatalf("пустой ответ должен быть [], а не null: %s", body)
	}
	found := false
	hasPowerOff := false
	for _, it := range parsed.Suggestions {
		if it.Name == "Cooking.Oven.Program.HeatingMode.HotAir" && it.Section == "modes" &&
			it.Type == "mode" && it.Instance == "program" && it.Value == "baking" && it.Match == "exact" &&
			it.Target == "Режим Алисы «Программа»: Выпечка" {
			found = true
		}
		if it.Name == appliance.SettingPowerState && it.Section == "on_off" {
			hasPowerOff = true
		}
	}
	if !found {
		t.Fatalf("нет HotAir -> baking в ответе: %s", body)
	}
	if hasPowerOff {
		t.Fatalf("духовке предложено питание вместо программы: %s", body)
	}
	// Токен из формы тоже принимается, ответ тот же.
	status, body2, _ := f.do(http.MethodPost, "/devices/oven/profile/suggest", url.Values{"csrf": {f.csrf}})
	if status != http.StatusOK || body2 != body {
		t.Fatalf("с токеном формы: %d, тот же ответ=%v", status, body2 == body)
	}
	// Прибор без Home Connect - 404 без подробностей.
	status, body3, _ := f.do(http.MethodPost, "/devices/no-such/profile/suggest", url.Values{"csrf": {f.csrf}})
	if status != http.StatusNotFound || body3 != "Прибор не найден\n" {
		t.Fatalf("неизвестный прибор: %d %q", status, body3)
	}

	// В английском интерфейсе цель предложения тоже английская.
	f.accept = "en-US,en;q=0.9"
	status, bodyEN, _ := f.do(http.MethodPost, "/devices/oven/profile/suggest", url.Values{"csrf": {f.csrf}})
	if status != http.StatusOK {
		t.Fatalf("английский ответ: %d %s", status, bodyEN)
	}
	var parsedEN struct {
		Suggestions []suggestItem `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(bodyEN), &parsedEN); err != nil {
		t.Fatalf("разбор английского JSON: %v", err)
	}
	found = false
	for _, it := range parsedEN.Suggestions {
		if it.Name == "Cooking.Oven.Program.HeatingMode.HotAir" && it.Section == "modes" {
			if it.Target != "Alice mode «Program»: Baking" {
				t.Errorf("английская цель: %q", it.Target)
			}
			if cyrillic(it.Target) {
				t.Errorf("русский текст в английской цели: %q", it.Target)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("в английском ответе нет HotAir")
	}
}

func TestSuggestTargetsLocalized(t *testing.T) {
	items := []suggestItem{
		{Section: "modes", Instance: "program", Value: "baking"},
		{Section: "ranges", Instance: "temperature", Unit: "unit.temperature.celsius"},
		{Section: "toggles", Pause: true, Instance: "pause"},
		{Section: "toggles", Instance: "backlight"},
		{Section: "color", Field: "color_setting"},
		{Section: "properties", PropertyType: "event", Instance: "open"},
		{Section: "properties", PropertyType: "float", Instance: "temperature", Unit: "unit.temperature.celsius"},
		{Section: "events", Instance: "food_level", Field: "food", Value: "empty"},
		{Section: "events", Value: "click"},
		{Section: "on_off", Value: "program"},
		{Section: "default_program"},
	}
	ru := []string{
		"Режим Алисы «Программа»: Выпечка",
		"Число Алисы «Температура»: °C",
		"Пауза программы",
		"Переключатель Алисы «Подсветка»",
		"Команда цвета",
		"Событие Алисы «Открытие»",
		"Показание Алисы «Температура»: °C",
		"Уровень корма: пустой",
		"Событие кнопки: одиночное нажатие",
		"Запуск и остановка программы",
		"Программа по умолчанию",
	}
	en := []string{
		"Alice mode «Program»: Baking",
		"Alice number «Temperature»: °C",
		"Program pause",
		"Alice toggle «Backlight»",
		"Color command",
		"Alice event «Opening»",
		"Alice reading «Temperature»: °C",
		"Food level: empty",
		"Button event: single press",
		"Start and stop a program",
		"Default program",
	}
	for i, it := range items {
		if got := suggestTarget(it, i18n.RU); got != ru[i] {
			t.Errorf("%s по-русски: %q, нужно %q", it.Section, got, ru[i])
		}
		if got := suggestTarget(it, i18n.EN); got != en[i] {
			t.Errorf("%s по-английски: %q, нужно %q", it.Section, got, en[i])
		}
	}
}

func TestEventsIfKnownRoundTrip(t *testing.T) {
	p, err := parseField("events", url.Values{
		"f.0": {"Dev.Event.FoodLow"}, "f.0.ifknown": {"1"}, "f.0.empty": {"1"},
		"f.1": {"Dev.Event.FoodPlain"},
		"w.0": {"Dev.Event.WaterEmpty"}, "w.0.ifknown": {"1"}, "w.0.empty": {"1"},
		"w.1": {"Dev.Event.WaterPlain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := p.Events
	if e == nil || !slices.Equal(e.FoodLevel, []string{"Dev.Event.FoodPlain"}) ||
		!slices.Equal(e.FoodLevelIfKnown, []string{"Dev.Event.FoodLow"}) ||
		!slices.Equal(e.WaterLevel, []string{"Dev.Event.WaterPlain"}) ||
		!slices.Equal(e.WaterLevelIfKnown, []string{"Dev.Event.WaterEmpty"}) ||
		!slices.Equal(e.Empty, []string{"Dev.Event.FoodLow", "Dev.Event.WaterEmpty"}) {
		t.Fatalf("разбор событий: %+v", e)
	}
	o := &profile.Profile{Events: &profile.Events{
		FoodLevel: []string{"Dev.Event.FoodPlain"}, FoodLevelIfKnown: []string{"Dev.Event.FoodLow"},
		WaterLevel: []string{"Dev.Event.WaterPlain"}, WaterLevelIfKnown: []string{"Dev.Event.WaterEmpty"},
		Empty: []string{"Dev.Event.FoodLow", "Dev.Event.WaterEmpty"},
	}}
	if !sameField(p, o, "events") {
		t.Fatal("события с ifknown и empty не совпали после разбора")
	}
	o.Events.Empty = []string{"Dev.Event.FoodLow"}
	if sameField(p, o, "events") {
		t.Fatal("разные списки empty считаются одинаковыми")
	}
}

func TestSuggestCardOnlyWithEditor(t *testing.T) {
	cfg := demoConfig + `  strip:
    name: Лента
    source: wled
    host: 192.168.1.20
    presets:
      1: party
`
	f := newFixture(t, cfg)
	f.writeUser(testPassword)
	f.login()
	status, body := f.get("/devices/oven")
	if status != http.StatusOK || !strings.Contains(body, `id="suggest-btn"`) ||
		!strings.Contains(body, `id="suggest-status"`) || !strings.Contains(body, `role="status" aria-live="polite"`) ||
		!strings.Contains(body, `id="suggest-accept"`) || !strings.Contains(body, `id="suggest-summary"`) {
		t.Fatalf("карточка предложений для прибора с редактором: %d", status)
	}
	status, strip := f.get("/devices/strip")
	if status != http.StatusOK {
		t.Fatalf("страница ленты: %d", status)
	}
	if strings.Contains(strip, `id="suggest-btn"`) || strings.Contains(strip, `id="suggest"`) {
		t.Fatal("кнопка предложений без редактора")
	}
}

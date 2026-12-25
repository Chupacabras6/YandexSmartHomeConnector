package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"hcgateway/internal/appliance"
	"hcgateway/internal/i18n"
	"hcgateway/internal/profile"
)

// Автоподбор сопоставлений: сервер ищет имена функций прибора в списке известных
// соответствий. Список собран из встроенных профилей: общие имена BSH.Common.* и имена
// профиля типа этого прибора. Ответ содержит всё, что нужно форме редактора, чтобы
// принять предложение в черновик без догадок на стороне браузера.
const (
	// maxSuggestNames - сколько имён из описания прибора рассматривается за запрос.
	maxSuggestNames = 1024
	// maxSuggestNameLen - предел длины имени функции прибора.
	maxSuggestNameLen = 256
	// maxSuggestions - сколько предложений возвращается за запрос.
	maxSuggestions = 256
)

// suggestPower - питание через свойство прибора для формы редактора.
type suggestPower struct {
	On      string   `json:"on,omitempty"`
	Off     string   `json:"off,omitempty"`
	State   string   `json:"state,omitempty"`
	Idle    []string `json:"idle,omitempty"`
	Allowed string   `json:"allowed,omitempty"`
}

// suggestItem - одно предложение сопоставления. Name - имя функции прибора из его описания.
// Section, Type, Instance и остальные поля описывают цель в форме редактора.
type suggestItem struct {
	Name         string            `json:"name"`
	Section      string            `json:"section"`
	Type         string            `json:"type"`
	Instance     string            `json:"instance,omitempty"`
	Value        string            `json:"value,omitempty"`
	Option       string            `json:"option,omitempty"`
	Unit         string            `json:"unit,omitempty"`
	PropertyType string            `json:"property_type,omitempty"`
	Values       map[string]string `json:"values,omitempty"`
	Field        string            `json:"field,omitempty"`
	On           string            `json:"on,omitempty"`
	Off          string            `json:"off,omitempty"`
	Pause        bool              `json:"pause,omitempty"`
	Power        *suggestPower     `json:"power,omitempty"`
	Convert      string            `json:"convert,omitempty"`
	Scale        *float64          `json:"scale,omitempty"`
	Offset       *float64          `json:"offset,omitempty"`
	Volume       *float64          `json:"volume,omitempty"`
	Min          *float64          `json:"min,omitempty"`
	Max          *float64          `json:"max,omitempty"`
	Precision    *float64          `json:"precision,omitempty"`
	// Match - exact или keyword: как имя нашлось в списке.
	Match string `json:"match,omitempty"`
	// Configured - соответствие уже действует в профиле прибора.
	Configured bool `json:"configured,omitempty"`
	// Target - цель предложения словами на языке ответа: что получит Алиса.
	Target string `json:"target,omitempty"`
}

// corpusEntry - известное соответствие: полное имя функции прибора и его цель.
type corpusEntry struct {
	Key    string
	Target suggestItem
}

// suggestIndex - корпус, разложенный для двух этапов поиска.
type suggestIndex struct {
	exact   map[string][]corpusEntry
	keyword map[string][]corpusEntry
}

var (
	// Корпус встроенных профилей не меняется во время работы шлюза: собираем его один раз.
	suggestTypeIndexes = buildSuggestTypeIndexes()
	// suggestGenericIndex - корпус только общих имён BSH.Common.*: он годится для типа без
	// встроенного профиля.
	suggestGenericIndex = suggestTypeIndexes[""]
)

// suggestFor ищет предложения для описания прибора. active - действующий профиль, builtin -
// встроенный профиль типа прибора, observed - имена, которые прибор сообщает в состоянии.
func suggestFor(desc appliance.Description, active, builtin *profile.Profile, observed []string) []suggestItem {
	idx := suggestTypeIndexes[desc.Type]
	if idx == nil {
		idx = suggestGenericIndex
	}
	names := suggestNames(desc, observed)
	items := suggestFromIndex(idx, names, active)
	if p := defaultProgramSuggestion(desc, active, builtin); p != nil {
		items = append(items, *p)
	}
	return finishSuggestions(items)
}

// suggestTypeIndexes - собранные один раз корпуса встроенных типов: общие имена BSH.Common.*
// плюс имена профиля этого типа.
func buildSuggestTypeIndexes() map[string]*suggestIndex {
	type commonKey struct {
		key string
		cap string
	}
	generic := map[commonKey]corpusEntry{}
	typeEntries := map[string][]corpusEntry{}
	for _, haType := range profile.BuiltinTypes() {
		p := profile.BuiltinProfile(haType)
		if p == nil {
			continue
		}
		entries := corpusForProfile(p)
		typeEntries[haType] = entries
		for _, e := range entries {
			if !commonFunctionName(e.Key) || strings.Contains(e.Key, "=") {
				continue
			}
			k := commonKey{key: normalizeName(e.Key), cap: capabilityKey(e.Target)}
			if old, ok := generic[k]; !ok || e.Key < old.Key {
				generic[k] = e
			}
		}
	}
	// Общее имя оставляем, только если все встроенные профили соотносят его с одним и тем же
	// умением. Иначе уверенного предложения нет.
	grouped := map[string]map[string]corpusEntry{}
	for k, e := range generic {
		if grouped[k.key] == nil {
			grouped[k.key] = map[string]corpusEntry{}
		}
		grouped[k.key][k.cap] = e
	}
	genericList := make([]corpusEntry, 0, len(grouped))
	for _, key := range slices.Sorted(maps.Keys(grouped)) {
		caps := grouped[key]
		if len(caps) != 1 {
			continue
		}
		for _, cap := range slices.Sorted(maps.Keys(caps)) {
			genericList = append(genericList, caps[cap])
		}
	}
	genericList = sortedCorpus(genericList)
	out := map[string]*suggestIndex{"": newSuggestIndex(genericList)}
	for _, haType := range slices.Sorted(maps.Keys(typeEntries)) {
		corpus := mergeCorpus(genericList, typeEntries[haType])
		out[haType] = newSuggestIndex(corpus)
	}
	return out
}

// corpusForProfile - все известные соответствия встроенного профиля: программы, значения
// режимов, диапазоны, переключатели, цвет, свойства, события, питание и программа по
// умолчанию.
func corpusForProfile(p *profile.Profile) []corpusEntry {
	var out []corpusEntry
	add := func(key string, target suggestItem) {
		if key != "" {
			out = append(out, corpusEntry{Key: key, Target: target})
		}
	}
	// Режимы: каждая программа или значение перечисления - отдельное соответствие.
	for _, m := range p.Modes {
		for _, k := range slices.Sorted(maps.Keys(m.Programs)) {
			add(k, suggestItem{Section: "modes", Type: "mode", Instance: m.Instance, Value: m.Programs[k]})
		}
		for _, k := range slices.Sorted(maps.Keys(m.Values)) {
			add(k, suggestItem{Section: "modes", Type: "mode", Instance: m.Instance, Value: m.Values[k], Option: m.Option})
		}
		for _, k := range slices.Sorted(maps.Keys(m.AlsoValues)) {
			add(k, suggestItem{Section: "modes", Type: "mode", Instance: m.Instance, Value: m.AlsoValues[k], Option: m.Option})
		}
	}
	for _, r := range p.Ranges {
		target := suggestItem{Section: "ranges", Type: "range", Instance: r.Instance, Unit: r.Unit,
			Min: floatPtr(r.Min), Max: floatPtr(r.Max), Precision: floatPtr(r.Precision)}
		add(r.Option, target)
		add(r.FallbackOption, target)
	}
	for _, t := range p.Toggles {
		if t.Setting == "" && t.Instance == "pause" {
			add(appliance.CommandPause, suggestItem{Section: "toggles", Type: "toggle", Instance: t.Instance,
				On: t.On, Off: t.Off, Pause: true})
			continue
		}
		add(t.Setting, suggestItem{Section: "toggles", Type: "toggle", Instance: t.Instance, On: t.On, Off: t.Off})
	}
	if c := p.Color; c != nil {
		if c.Setting != "" {
			add(c.Setting, suggestItem{Section: "color", Type: "color", Instance: "hsv", Field: "color_setting"})
		}
		if c.Hue != "" {
			add(c.Hue, suggestItem{Section: "color", Type: "color", Instance: "hsv", Field: "color_hue"})
		}
		if c.Saturation != "" {
			add(c.Saturation, suggestItem{Section: "color", Type: "color", Instance: "hsv", Field: "color_saturation"})
		}
		if c.Temperature != "" {
			add(c.Temperature, suggestItem{Section: "color", Type: "color", Instance: "temperature_k", Field: "color_temperature"})
		}
	}
	for _, pr := range p.Properties {
		if pr.Status == "" {
			continue
		}
		add(pr.Status, suggestItem{Section: "properties", Type: "property", PropertyType: pr.Type, Instance: pr.Instance,
			Unit: pr.Unit, Values: stringMap(pr.Values), Convert: pr.Convert, Scale: floatPtr(pr.Scale),
			Offset: floatPtr(pr.Offset), Volume: floatPtr(pr.Volume), Min: floatPtr(pr.Min), Max: floatPtr(pr.Max)})
	}
	if e := p.Events; e != nil {
		for _, k := range slices.Sorted(maps.Keys(e.Button)) {
			add(k, suggestItem{Section: "events", Type: "event", Value: e.Button[k]})
		}
		level := func(field, instance string, keys ...[]string) {
			for _, list := range keys {
				for _, k := range list {
					value := "low"
					if slices.Contains(e.Empty, k) {
						value = "empty"
					}
					add(k, suggestItem{Section: "events", Type: "event", Instance: instance, Value: value, Field: field})
				}
			}
		}
		level("food", "food_level", e.FoodLevel, e.FoodLevelIfKnown)
		level("water", "water_level", e.WaterLevel, e.WaterLevelIfKnown)
	}
	switch p.OnOff {
	case "program":
		add(appliance.StatusOperationState, suggestItem{Section: "on_off", Type: "on_off", Value: "program"})
	case "power":
		if p.Power != nil {
			add(p.Power.Setting, suggestItem{Section: "on_off", Type: "on_off", Value: "power",
				Power: &suggestPower{On: p.Power.On, Off: p.Power.Off, State: p.Power.State,
					Idle: slices.Clone(p.Power.Idle), Allowed: p.Power.Allowed}})
		} else {
			add(appliance.SettingPowerState, suggestItem{Section: "on_off", Type: "on_off", Value: "power"})
		}
	}
	return out
}

// commonFunctionName - имя относится к общим именам BSH.Common.*.
func commonFunctionName(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), "bsh.common.")
}

// normalizeName - имя для сравнения без учёта регистра.
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// lastSegment - последний сегмент имени после точки, для ключевого слова.
func lastSegment(name string) string {
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return name
	}
	return name[i+1:]
}

// suggestNames - имена функций из описания прибора и уже известные имена из состояния.
// Повторы без учёта регистра убираются, порядок стабилен.
func suggestNames(desc appliance.Description, observed []string) []string {
	set := map[string]string{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || len(name) > maxSuggestNameLen {
			return
		}
		key := normalizeName(name)
		if old, ok := set[key]; !ok || name < old {
			set[key] = name
		}
	}
	for _, name := range desc.Programs {
		add(name)
	}
	for _, k := range slices.Sorted(maps.Keys(desc.Options)) {
		add(k)
		for _, v := range desc.Options[k].Values {
			add(v)
		}
	}
	for _, name := range desc.Commands {
		add(name)
	}
	for _, name := range desc.Events {
		add(name)
	}
	for _, name := range desc.Reports {
		add(name)
	}
	for _, name := range observed {
		add(name)
	}
	names := make([]string, 0, len(set))
	for _, name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) > maxSuggestNames {
		names = names[:maxSuggestNames]
	}
	return names
}

// newSuggestIndex раскладывает корпус на точные имена и ключевые слова.
func newSuggestIndex(corpus []corpusEntry) *suggestIndex {
	idx := &suggestIndex{exact: map[string][]corpusEntry{}, keyword: map[string][]corpusEntry{}}
	for _, e := range sortedCorpus(corpus) {
		key := normalizeName(e.Key)
		idx.exact[key] = append(idx.exact[key], e)
		kw := normalizeName(lastSegment(e.Key))
		idx.keyword[kw] = append(idx.keyword[kw], e)
	}
	return idx
}

// suggestFromIndex - два этапа поиска в списке известных соответствий: точное имя, затем
// ключевое слово. Совпадение принимается, только если оно указывает ровно на одно умение.
func suggestFromIndex(idx *suggestIndex, names []string, active *profile.Profile) []suggestItem {
	var out []suggestItem
	for _, name := range names {
		key := normalizeName(name)
		if matches := uniqueTargets(idx.exact[key]); len(matches) > 0 {
			if len(matches) == 1 {
				if it := foundSuggestion(matches[0], name, "exact", active); onOffAllowed(active, it) {
					out = append(out, it)
				}
			}
			continue
		}
		if matches := uniqueTargets(idx.keyword[normalizeName(lastSegment(name))]); len(matches) == 1 {
			if it := foundSuggestion(matches[0], name, "keyword", active); onOffAllowed(active, it) {
				out = append(out, it)
			}
		}
	}
	return out
}

// onOffAllowed - совместимость включения с действующим профилем: его устройство уже
// настроено, например духовка включается запуском программы. Предлагать ей питание
// вместо программы нельзя - это сломает «включи».
func onOffAllowed(active *profile.Profile, it suggestItem) bool {
	if it.Section != "on_off" || active == nil {
		return true
	}
	if active.OnOff != "" && active.OnOff != it.Value {
		return false
	}
	if it.Value == "power" && (active.Power == nil) != (it.Power == nil) {
		return false
	}
	return true
}

// foundSuggestion - предложение с именем функции прибора из описания.
func foundSuggestion(e corpusEntry, name, match string, active *profile.Profile) suggestItem {
	item := cloneSuggestItem(e.Target)
	item.Name, item.Match = name, match
	item.Configured = suggestionConfigured(active, item)
	return item
}

// uniqueTargets - уникальные цели среди совпадений в порядке корпуса.
func uniqueTargets(entries []corpusEntry) []corpusEntry {
	seen := map[string]bool{}
	var out []corpusEntry
	for _, e := range entries {
		cap := capabilityKey(e.Target)
		if seen[cap] {
			continue
		}
		seen[cap] = true
		out = append(out, e)
	}
	return out
}

// capabilityKey - устойчивое описание цели: по нему видно, разные ли умения у совпадений.
func capabilityKey(it suggestItem) string {
	clean := it
	clean.Name, clean.Match, clean.Configured, clean.Target = "", "", false, ""
	b, _ := json.Marshal(clean)
	return string(b)
}

// sortedCorpus - корпус в стабильном порядке: по имени без учёта регистра, затем по цели.
func sortedCorpus(entries []corpusEntry) []corpusEntry {
	out := append([]corpusEntry(nil), entries...)
	slices.SortFunc(out, func(a, b corpusEntry) int {
		if c := cmp.Compare(normalizeName(a.Key), normalizeName(b.Key)); c != 0 {
			return c
		}
		return cmp.Compare(capabilityKey(a.Target), capabilityKey(b.Target))
	})
	return out
}

// mergeCorpus - корпус типа прибора: общие имена BSH.Common.* и имена его профиля.
func mergeCorpus(generic, typed []corpusEntry) []corpusEntry {
	seen := map[string]bool{}
	var out []corpusEntry
	add := func(e corpusEntry) {
		key := normalizeName(e.Key) + "\x00" + capabilityKey(e.Target)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, e)
	}
	for _, e := range typed {
		add(e)
	}
	for _, e := range generic {
		add(e)
	}
	return sortedCorpus(out)
}

// defaultProgramSuggestion - программа по умолчанию из встроенного профиля типа. Это
// отдельная настройка «включи», поэтому в список умений её не кладём.
func defaultProgramSuggestion(desc appliance.Description, active, builtin *profile.Profile) *suggestItem {
	if builtin == nil || builtin.DefaultProgram == "" {
		return nil
	}
	for _, name := range desc.Programs {
		if !strings.EqualFold(strings.TrimSpace(name), builtin.DefaultProgram) {
			continue
		}
		item := suggestItem{Name: name, Section: "default_program", Type: "default_program", Match: "exact"}
		item.Configured = active != nil && strings.EqualFold(active.DefaultProgram, name)
		return &item
	}
	return nil
}

// suggestionConfigured - действует ли уже соответствие в профиле прибора.
func suggestionConfigured(p *profile.Profile, it suggestItem) bool {
	if p == nil {
		return false
	}
	switch it.Section {
	case "modes":
		for _, m := range p.Modes {
			if m.Instance != it.Instance {
				continue
			}
			if it.Option == "" {
				if m.Programs != nil && m.Programs[it.Name] == it.Value {
					return true
				}
				continue
			}
			if m.Option != it.Option && m.FallbackOption != it.Option {
				continue
			}
			if m.Values[it.Name] == it.Value || m.AlsoValues[it.Name] == it.Value {
				return true
			}
		}
	case "ranges":
		for _, r := range p.Ranges {
			if r.Instance == it.Instance && (r.Option == it.Name || r.FallbackOption == it.Name) {
				return true
			}
		}
	case "toggles":
		for _, t := range p.Toggles {
			if t.Instance != it.Instance {
				continue
			}
			if it.Pause {
				return t.Setting == ""
			}
			if t.Setting == it.Name && sameToggleValues(t.On, t.Off, it.On, it.Off) {
				return true
			}
		}
	case "color":
		if p.Color == nil {
			return false
		}
		switch it.Field {
		case "color_setting":
			return p.Color.Setting == it.Name
		case "color_hue":
			return p.Color.Hue == it.Name
		case "color_saturation":
			return p.Color.Saturation == it.Name
		case "color_temperature":
			return p.Color.Temperature == it.Name
		}
	case "properties":
		for _, pr := range p.Properties {
			if pr.Type == it.PropertyType && pr.Instance == it.Instance && pr.Status == it.Name {
				return true
			}
		}
	case "events":
		if p.Events == nil {
			return false
		}
		if it.Field == "" {
			v, ok := p.Events.Match(it.Name)
			return ok && v == it.Value
		}
		var list []string
		switch it.Field {
		case "food":
			list = append(list, p.Events.FoodLevel...)
			list = append(list, p.Events.FoodLevelIfKnown...)
		case "water":
			list = append(list, p.Events.WaterLevel...)
			list = append(list, p.Events.WaterLevelIfKnown...)
		default:
			return false
		}
		return slices.Contains(list, it.Name)
	case "on_off":
		if p.OnOff != it.Value {
			return false
		}
		if it.Value == "program" {
			return p.Power == nil
		}
		if it.Value != "power" {
			return false
		}
		if it.Power == nil {
			return p.Power == nil
		}
		pw := p.Power
		return pw != nil && pw.Setting == it.Name && pw.On == it.Power.On && pw.Off == it.Power.Off &&
			pw.State == it.Power.State && slices.Equal(pw.Idle, it.Power.Idle) && pw.Allowed == it.Power.Allowed
	case "default_program":
		return strings.EqualFold(p.DefaultProgram, it.Name)
	}
	return false
}

// sameToggleValues - значения переключателя с учётом умолчаний true и false.
func sameToggleValues(onA, offA, onB, offB string) bool {
	return toggleValue(onA, "true") == toggleValue(onB, "true") && toggleValue(offA, "false") == toggleValue(offB, "false")
}

func toggleValue(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// finishSuggestions сортирует предложения по разделам редактора, имени и цели, убирает
// повторы и ограничивает размер ответа.
func finishSuggestions(items []suggestItem) []suggestItem {
	out := make([]suggestItem, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		key := normalizeName(it.Name) + "\x00" + capabilityKey(it)
		if it.Name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, it)
	}
	rank := map[string]int{"on_off": 0, "default_program": 1, "modes": 2, "ranges": 3,
		"toggles": 4, "color": 5, "properties": 6, "events": 7}
	slices.SortFunc(out, func(a, b suggestItem) int {
		if c := cmp.Compare(sectionRank(rank, a.Section), sectionRank(rank, b.Section)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return cmp.Compare(capabilityKey(a), capabilityKey(b))
	})
	if len(out) > maxSuggestions {
		out = out[:maxSuggestions]
	}
	return out
}

func sectionRank(rank map[string]int, section string) int {
	if r, ok := rank[section]; ok {
		return r
	}
	return 100
}

// cloneSuggestItem - копия цели предложения: вложенные карты и указатели не должны
// разделяться между предложениями.
func cloneSuggestItem(it suggestItem) suggestItem {
	out := it
	out.Values = stringMap(it.Values)
	out.Scale, out.Offset, out.Volume, out.Min, out.Max, out.Precision =
		floatPtr(it.Scale), floatPtr(it.Offset), floatPtr(it.Volume), floatPtr(it.Min), floatPtr(it.Max), floatPtr(it.Precision)
	if it.Power != nil {
		pw := *it.Power
		pw.Idle = slices.Clone(it.Power.Idle)
		out.Power = &pw
	}
	return out
}

func stringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return maps.Clone(m)
}

func floatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

// suggestColorFieldNames - названия полей раздела «Цвет» для цели предложения.
var suggestColorFieldNames = map[string]string{
	"color_setting": "Команда цвета", "color_hue": "Оттенок", "color_saturation": "Насыщенность",
	"color_temperature": "Цветовая температура",
}

// suggestTarget - цель предложения словами на языке ответа. Подписи умений и значений
// берутся из словарей страницы, поэтому совпадают с редактором.
func suggestTarget(it suggestItem, lang i18n.Lang) string {
	label := func(names map[string]string, id string) string {
		if v, ok := names[id]; ok && v != "" {
			return i18n.Translate(lang, v)
		}
		return id
	}
	phrase := func(s string) string { return i18n.Translate(lang, s) }
	switch it.Section {
	case "modes":
		return phrase(fmt.Sprintf("Режим Алисы «%s»: %s", label(modeInstanceNames, it.Instance), label(modeValueNames, it.Value)))
	case "ranges":
		unit := label(unitNames, it.Unit)
		if it.Unit == "" {
			return phrase(fmt.Sprintf("Число Алисы «%s»", label(rangeInstanceNames, it.Instance)))
		}
		return phrase(fmt.Sprintf("Число Алисы «%s»: %s", label(rangeInstanceNames, it.Instance), unit))
	case "toggles":
		if it.Pause {
			return phrase("Пауза программы")
		}
		return phrase(fmt.Sprintf("Переключатель Алисы «%s»", label(toggleInstanceNames, it.Instance)))
	case "color":
		if name, ok := suggestColorFieldNames[it.Field]; ok {
			return phrase(name)
		}
		return phrase("Цвет")
	case "properties":
		instance := label(floatInstanceNames, it.Instance)
		if it.PropertyType == "event" {
			return phrase(fmt.Sprintf("Событие Алисы «%s»", label(eventInstanceNames, it.Instance)))
		}
		if it.Unit != "" {
			return phrase(fmt.Sprintf("Показание Алисы «%s»: %s", instance, label(unitNames, it.Unit)))
		}
		return phrase(fmt.Sprintf("Показание Алисы «%s»", instance))
	case "events":
		value := label(eventValueNames, it.Value)
		switch it.Field {
		case "food":
			return phrase(fmt.Sprintf("Уровень корма: %s", value))
		case "water":
			return phrase(fmt.Sprintf("Уровень воды: %s", value))
		default:
			return phrase(fmt.Sprintf("Событие кнопки: %s", value))
		}
	case "on_off":
		if it.Value == "program" {
			return phrase("Запуск и остановка программы")
		}
		return phrase("Питание")
	case "default_program":
		return phrase("Программа по умолчанию")
	}
	return it.Name
}

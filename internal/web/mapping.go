package web

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"hcgateway/internal/alice"
	"hcgateway/internal/appliance"
	"hcgateway/internal/config"
	"hcgateway/internal/hcdevice"
	"hcgateway/internal/i18n"
	"hcgateway/internal/profile"
)

// Помощь в сопоставлениях на странице прибора: несопоставленные значения, предпросмотр
// устройства Алисы и кнопка «Проверить» у режима.

// unmappedRow - значение прибора, которого Алиса не видит, и раздел редактора для него.
type unmappedRow struct {
	Key, Value, Section, Label string
}

// unmapped - значения прибора, которые не берёт ни одно поле профиля и не читает сам шлюз.
// Раздел выбирается по виду значения: перечисление - режим, число - range, флаг -
// переключатель, событие - раздел событий. Питание Home Connect - в раздел «включи».
func unmapped(st *appliance.State, p *profile.Profile, desc *appliance.Description) []unmappedRow {
	used := mappings(p)
	var out []unmappedRow
	for _, k := range slices.Sorted(maps.Keys(st.Values)) {
		if used[k] != "" {
			continue
		}
		v := st.Values[k]
		row := unmappedRow{Key: k, Value: formatValue(v)}
		o, isOption := desc.Options[k]
		switch x := v.(type) {
		case string:
			if k == appliance.SettingPowerState {
				row.Section, row.Label = "on_off", "питание"
				break
			}
			switch {
			case x == appliance.EventPresent || x == appliance.EventOff || x == appliance.EventConfirmed:
				row.Section, row.Label = "events", "событие"
			case isOption && len(o.Values) > 0:
				row.Section, row.Label = "modes", "режим"
			default:
				row.Section, row.Label = "properties", "свойство event"
			}
		case bool:
			row.Section, row.Label = "toggles", "переключатель"
		case float64:
			row.Section, row.Label = "ranges", "число range"
			if !isOption {
				row.Section, row.Label = "properties", "свойство float"
			}
		default:
			continue
		}
		out = append(out, row)
	}
	return out
}

// previewProfile показывает устройство Алисы по полю из формы, не сохраняя его.
func (s *Server) previewProfile(w http.ResponseWriter, sess *session, id, field string, patch *profile.Profile, hc *hcdevice.Device) {
	cfg, _ := s.file.Current()
	dc := cfg.Devices[id]
	haType := hc.Appliance.Describe().Type
	t := &editTarget{builtin: profile.BuiltinProfile(haType), forType: cfg.Profiles[haType], forDevice: dc.Profile, device: true}
	next := applyField(t, field, patch, false)
	forDevice := next
	if dc.Source == config.SourceDeLonghi {
		forDevice = profile.Merge(profile.DeLonghiLayer(dc.Recipes, dc.DefaultDrink), next)
	}
	if dc.Source == config.SourceWebOS && len(dc.Apps) > 0 {
		forDevice = profile.Merge(profile.TVAppsLayer(dc.Apps, cfg.Profiles[haType]), next)
	}
	p, err := profile.Resolve(haType, cfg.Profiles[haType], forDevice)
	if err != nil {
		s.renderDevice(w, sess, http.StatusBadRequest, id, &draft{section: field, err: err.Error(), profile: next})
		return
	}
	dev := &hcdevice.Device{ID: id, Name: dc.Name, Room: dc.Room, Profile: p, Appliance: hc.Appliance, Manufacturer: hc.Manufacturer}
	info := dev.Info()
	out, _ := json.MarshalIndent(info, "", "  ")
	s.renderDevice(w, sess, http.StatusOK, id, &draft{section: field, profile: next, preview: string(out), previewInfo: info})
}

// previewView - устройство Алисы до сохранения: умения словами и что с ними станет.
type previewView struct {
	Devices []previewDevice
	JSON    string
}

// previewDevice - устройство Алисы в предпросмотре; TypeChange - тип после сохранения другой.
type previewDevice struct {
	Name, Type, TypeChange string
	Items                  []previewItem
}

// previewItem - умение или свойство и что с ним станет после сохранения: Change -
// «добавится», «изменится» или «пропадёт», пусто - не изменится; Tone - вид метки.
type previewItem struct {
	aliceItem
	Change, Tone string
}

// previewOf сравнивает устройства Алисы после сохранения next с нынешними cur. raw - JSON
// для Яндекса; пусто - предпросмотра нет.
func previewOf(next, cur []alice.DeviceInfo, raw string) *previewView {
	if raw == "" {
		return nil
	}
	items := func(info alice.DeviceInfo) []aliceItem {
		var out []aliceItem
		for _, c := range append(slices.Clone(info.Capabilities), info.Properties...) {
			out = append(out, describe(c))
		}
		return out
	}
	old := map[string]alice.DeviceInfo{}
	for _, info := range cur {
		old[info.ID] = info
	}
	v := &previewView{JSON: raw}
	for _, info := range next {
		d := previewDevice{Name: info.Name, Type: yandexTypeName(info.Type)}
		was, existed := old[info.ID]
		if existed && was.Type != info.Type {
			d.TypeChange = "изменится"
		}
		prev := map[string]aliceItem{}
		for _, it := range items(was) {
			prev[it.Tech] = it
		}
		for _, it := range items(info) {
			p := previewItem{aliceItem: it}
			switch o, ok := prev[it.Tech]; {
			case !ok:
				p.Change, p.Tone = "добавится", "run"
			case o != it:
				p.Change, p.Tone = "изменится", "warn"
			}
			delete(prev, it.Tech)
			d.Items = append(d.Items, p)
		}
		for _, tech := range slices.Sorted(maps.Keys(prev)) {
			d.Items = append(d.Items, previewItem{aliceItem: prev[tech], Change: "пропадёт", Tone: "err"})
		}
		delete(old, info.ID)
		v.Devices = append(v.Devices, d)
	}
	// Устройства, которых после сохранения не будет.
	for _, info := range cur {
		if _, ok := old[info.ID]; !ok {
			continue
		}
		d := previewDevice{Name: info.Name, Type: yandexTypeName(info.Type)}
		for _, it := range items(info) {
			d.Items = append(d.Items, previewItem{aliceItem: it, Change: "пропадёт", Tone: "err"})
		}
		v.Devices = append(v.Devices, d)
	}
	return v
}

// probe отправляет прибору команду, как Алиса: probe - «instance|режим» для режимов,
// «range|строка» для чисел (значение прибора - из поля probe_num_<строка>) и
// «toggle|строка|вкл|выкл» для переключателей; строка - номер строки редактора,
// настройка прибора берётся из полей формы этой строки. Скрипт редактора ждёт JSON
// с коротким итогом для строки, форма без скрипта - сообщение и переход к разделу.
func (s *Server) probe(w http.ResponseWriter, r *http.Request, sess *session) {
	id := r.PathValue("id")
	form := r.PostForm
	kind, rest, _ := strings.Cut(form.Get("probe"), "|")
	var a alice.Action
	var done, result string
	to := "/devices/" + id + "#modes"
	switch kind {
	case "range":
		to = "/devices/" + id + "#ranges"
		instance := form.Get("r." + rest + ".instance")
		if _, ok := profile.RangeUnits[instance]; !ok {
			s.probeReply(w, r, sess, to, false, "Не выполнено: неизвестное умение.", "Ошибка: неизвестное умение")
			return
		}
		raw := strings.TrimSpace(form.Get("probe_num_" + rest))
		v, err := strconv.ParseFloat(strings.Replace(raw, ",", ".", 1), 64)
		if err != nil {
			s.probeReply(w, r, sess, to, false, "Не выполнено: "+strconv.Quote(raw)+" - не число.", "Ошибка: "+strconv.Quote(raw)+" - не число")
			return
		}
		a = alice.Action{Type: alice.CapRange, State: alice.ActionState{Instance: instance, Value: v}}
		done = "Команда «" + nameOr(rangeInstanceNames, instance) + ": " + raw + "» выполнена."
		result = "Отправлено: " + raw
		if unit := i18n.Translate(langOf(w), unitNames[form.Get("r."+rest+".unit")]); unit != "" {
			result += " " + unit
		}
	case "toggle":
		to = "/devices/" + id + "#toggles"
		row, on, ok := strings.Cut(rest, "|")
		instance := form.Get("t." + row + ".instance")
		if !ok || !slices.Contains(profile.ToggleInstances, instance) || (on != "true" && on != "false") {
			s.probeReply(w, r, sess, to, false, "Не выполнено: неизвестное умение.", "Ошибка: неизвестное умение")
			return
		}
		onOff := "выключено"
		if on == "true" {
			onOff = "включено"
		}
		a = alice.Action{Type: alice.CapToggle, State: alice.ActionState{Instance: instance, Value: on == "true"}}
		done = "Команда «" + nameOr(toggleInstanceNames, instance) + ": " + onOff + "» выполнена."
		result = "Отправлено: " + onOff
	default:
		instance, value := kind, rest
		if !slices.Contains(profile.ModeInstances, instance) || !slices.Contains(profile.ModeValues, value) {
			s.probeReply(w, r, sess, to, false, "Не выполнено: неверный режим.", "Ошибка: неверный режим")
			return
		}
		a = alice.Action{Type: alice.CapMode, State: alice.ActionState{Instance: instance, Value: value}}
		done = "Команда «" + nameOr(modeInstanceNames, instance) + ": " + nameOr(modeValueNames, value) + "» выполнена."
		result = "Отправлено: " + nameOr(modeValueNames, value)
	}
	if code := s.gw.Service.Command(r.Context(), id, &a); code != "" {
		s.probeReply(w, r, sess, to, false, "Не выполнено: "+errorTexts[code]+" ("+code+").", "Ошибка: "+code)
		return
	}
	s.probeReply(w, r, sess, to, true, done, result)
}

// probeReply - итог проверки: скрипту редактора - JSON с короткой строкой для строки,
// форме без скрипта - сообщение и переход к разделу.
func (s *Server) probeReply(w http.ResponseWriter, r *http.Request, sess *session, to string, ok bool, flash, result string) {
	if r.Header.Get("Accept") == "application/json" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			OK   bool   `json:"ok"`
			Text string `json:"text"`
		}{ok, i18n.Translate(langOf(w), result)})
		return
	}
	if ok {
		s.done(w, r, sess, to, flash)
	} else {
		s.failed(w, r, sess, to, flash)
	}
}

// copySources - другие приборы того же типа с собственными сопоставлениями: откуда можно
// скопировать. Сортировка по имени, при равных именах - по идентификатору.
func (s *Server) copySources(cfg *config.Config, id, haType string) []choice {
	var out []choice
	for other, o := range cfg.Devices {
		if other == id {
			continue
		}
		hc, ok := s.gw.HomeConnect(other)
		if !ok || hc.Appliance.Describe().Type != haType || o.Profile == nil {
			continue
		}
		out = append(out, choice{Value: other, Label: o.Name})
	}
	slices.SortFunc(out, func(a, b choice) int {
		if c := strings.Compare(a.Label, b.Label); c != 0 {
			return c
		}
		return strings.Compare(a.Value, b.Value)
	})
	return out
}

// Гирлянда Twinkly как устройство Алисы: светильник с питанием, яркостью,
// цветом и сценами из фильмов гирлянды. Push у гирлянды нет: шлюз опрашивает
// её раз в poll.
package twinkly

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"hcgateway/internal/alice"
	"hcgateway/internal/metrics"
)

// poll - как часто шлюз опрашивает гирлянду. Список фильмов обновляется
// реже: он нужен для сцен и страницы прибора.
const (
	poll       = 5 * time.Second
	pollMovies = 12
)

var _ alice.Device = (*Device)(nil)

// Device - гирлянда Twinkly как устройство Алисы.
type Device struct {
	ID, Name, Room string
	// Host - адрес гирлянды в домашней сети: IP, порт по желанию.
	Host string
	// Movies - unique_id фильма -> сцена Алисы.
	Movies map[string]string
	// Client - клиент гирлянды; nil - создаётся по Host. Тесты подставляют свой.
	Client *Client
	// ListChanged вызывается, когда список сцен изменился: Алисе нужен новый
	// список устройств. nil - не нужно.
	ListChanged func()
	Log         *slog.Logger

	mu     sync.Mutex
	client *Client
	st     status
	have   bool
	// movies - фильмы гирлянды из последнего опроса: по ним сцена находит
	// номер фильма, а unique_id, которого нет на гирлянде, сценой не становится.
	movies []Movie
	// lastMode - последний режим не off: «включи» возвращает его.
	lastMode string
}

// status - что гирлянда сообщила о своём состоянии.
type status struct {
	Mode       string
	Brightness int
	Color      int // 0xRRGGBB
	// Movie - играющий фильм: режима movie или пункт плейлиста.
	Movie MovieRef
	// Model, MAC и Name - из gestalt; Known - gestalt уже получен.
	Model, MAC, Name string
	Known            bool
}

func (d *Device) getClient() *Client {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Client != nil {
		return d.Client
	}
	if d.client == nil {
		d.client = NewClient(d.Host)
	}
	return d.client
}

func (d *Device) IDs() []string {
	return []string{d.ID}
}

// movieFor - фильм гирлянды, которому сопоставлена сцена Алисы scene.
// ok - фильм есть на гирлянде: фильм, удалённый и записанный заново, сцену
// не теряет, потому что сопоставление по unique_id, а не по номеру.
func (d *Device) movieFor(scene string) (Movie, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for uid, s := range d.Movies {
		if s != scene {
			continue
		}
		for _, m := range d.movies {
			if m.UniqueID == uid {
				return m, true
			}
		}
		return Movie{}, false
	}
	return Movie{}, false
}

// scenes - сцены Алисы, которым сопоставлены фильмы, есть на гирлянде, в
// порядке списка Яндекса.
func (d *Device) scenes() []alice.SceneItem {
	d.mu.Lock()
	movies := d.movies
	d.mu.Unlock()
	byUID := map[string]bool{}
	for _, m := range movies {
		byUID[m.UniqueID] = true
	}
	var out []alice.SceneItem
	for _, s := range alice.ColorScenes {
		for uid, scene := range d.Movies {
			if scene == s && byUID[uid] {
				out = append(out, alice.SceneItem{ID: s})
				break
			}
		}
	}
	return out
}

func (d *Device) Info() []alice.DeviceInfo {
	color := alice.ColorParams{ColorModel: "rgb"}
	if scenes := d.scenes(); len(scenes) > 0 {
		color.ColorScene = &alice.SceneParams{Scenes: scenes}
	}
	return []alice.DeviceInfo{{
		ID: d.ID, Name: d.Name, Room: d.Room, Type: alice.TypeLight,
		DeviceInfo: alice.Manufacturer{Manufacturer: "Twinkly"},
		StatusInfo: &alice.StatusInfo{Reportable: true},
		Capabilities: []alice.Capability{
			{Type: alice.CapOnOff, Retrievable: true, Reportable: true},
			{Type: alice.CapRange, Retrievable: true, Reportable: true, Parameters: alice.RangeParams{Instance: "brightness",
				Unit: "unit.percent", RandomAccess: true, Range: alice.RangeLimit{Min: 0, Max: 100, Precision: 1}}},
			{Type: alice.CapColor, Retrievable: true, Reportable: true, Parameters: color},
		},
	}}
}

func (d *Device) States() []alice.DeviceState {
	d.mu.Lock()
	st, have := d.st, d.have
	d.mu.Unlock()
	if !have {
		return []alice.DeviceState{{ID: d.ID, ErrorCode: alice.CodeUnreachable}}
	}
	color := alice.StateValue{Instance: "rgb", Value: st.Color}
	if scene, ok := d.sceneOf(st.Movie.UniqueID); ok && (st.Mode == ModeMovie || st.Mode == ModePlaylist) {
		color = alice.StateValue{Instance: "scene", Value: scene}
	}
	return []alice.DeviceState{{ID: d.ID, Capabilities: []alice.CapState{
		{Type: alice.CapOnOff, State: alice.StateValue{Instance: "on", Value: st.Mode != ModeOff}},
		{Type: alice.CapRange, State: alice.StateValue{Instance: "brightness", Value: float64(st.Brightness)}},
		{Type: alice.CapColor, State: color},
	}}}
}

// sceneOf - сцена, сопоставленная фильму с unique_id.
func (d *Device) sceneOf(uid string) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, ok := d.Movies[uid]
	return s, ok
}

// MAC - MAC гирлянды из gestalt: по нему поиск в сети узнаёт её после смены
// адреса. Пусто - gestalt ещё не получен.
func (d *Device) MAC() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.st.MAC
}

// Model - модель гирлянды из gestalt, product_code. Пусто - ещё не получена.
func (d *Device) Model() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.st.Model
}

// Garland - связь с гирляндой для страницы прибора.
func (d *Device) Garland() (online bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.have
}

// MoviesList - фильмы гирлянды из последнего опроса для вкладки
// «Сопоставления»; пусто - гирлянда ещё не отвечала.
func (d *Device) MoviesList() []Movie {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.movies)
}

// Values - что гирлянда сообщила о состоянии: те же instance, что у Алисы.
// ok - гирлянда на связи.
func (d *Device) Values() (values map[string]any, ok bool) {
	d.mu.Lock()
	st, have := d.st, d.have
	d.mu.Unlock()
	if !have {
		return nil, false
	}
	values = map[string]any{"on": st.Mode != ModeOff, "brightness": float64(st.Brightness),
		"rgb": rgbHex(st.Color), "mode": st.Mode}
	if scene, ok := d.sceneOf(st.Movie.UniqueID); ok && (st.Mode == ModeMovie || st.Mode == ModePlaylist) {
		values["scene"] = scene
	}
	return values, true
}

// rgbHex - цвет 0xRRGGBB строкой для интерфейса.
func rgbHex(c int) string {
	const digits = "0123456789ABCDEF"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i := 5; i >= 0; i-- {
		b[i+1] = digits[c>>(4*(5-i))&0xF]
	}
	return string(b)
}

// Act выполняет команду Алисы.
func (d *Device) Act(ctx context.Context, id string, a *alice.Action) string {
	if id != d.ID {
		return alice.CodeInvalidAction
	}
	if code := d.check(a); code != "" {
		return code
	}
	if err := d.act(ctx, a); err != nil {
		d.Log.Info("гирлянда Twinkly: команда не выполнена", "device", d.ID, "err", err)
		return alice.CodeUnreachable
	}
	return ""
}

// check проверяет команду до отправки гирлянде.
func (d *Device) check(a *alice.Action) string {
	switch a.Type {
	case alice.CapOnOff:
		if _, ok := a.State.Value.(bool); !ok || a.State.Instance != "on" {
			return alice.CodeInvalidValue
		}
	case alice.CapRange:
		if a.State.Instance != "brightness" {
			return alice.CodeInvalidAction
		}
		v, ok := a.State.Value.(float64)
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
			return alice.CodeInvalidValue
		}
		if a.State.Relative {
			d.mu.Lock()
			v = min(100, max(0, v+float64(d.st.Brightness)))
			d.mu.Unlock()
			a.State.Value = v
		}
		if v < 0 || v > 100 {
			return alice.CodeInvalidValue
		}
	case alice.CapColor:
		switch a.State.Instance {
		case "rgb":
			v, ok := a.State.Value.(float64)
			if !ok || v < 0 || v > 0xFFFFFF || v != math.Trunc(v) {
				return alice.CodeInvalidValue
			}
		case "scene":
			scene, _ := a.State.Value.(string)
			if _, ok := d.movieFor(scene); !ok {
				return alice.CodeInvalidValue
			}
		default:
			return alice.CodeInvalidAction
		}
	default:
		return alice.CodeInvalidAction
	}
	return ""
}

// act отправляет команду гирлянде и сразу меняет известное состояние.
// Опрос подтвердит его не позже чем через poll.
func (d *Device) act(ctx context.Context, a *alice.Action) error {
	c := d.getClient()
	switch a.Type {
	case alice.CapOnOff:
		on := a.State.Value.(bool)
		mode := ModeOff
		if on {
			d.mu.Lock()
			mode = d.lastMode
			d.mu.Unlock()
			if mode == "" || mode == ModeOff {
				mode = ModeMovie
			}
		}
		if err := c.SetMode(ctx, mode); err != nil {
			return err
		}
		d.set(func(s *status) { s.Mode = mode })
	case alice.CapRange:
		v := int(math.Round(a.State.Value.(float64)))
		if err := c.SetBrightness(ctx, v); err != nil {
			return err
		}
		d.set(func(s *status) { s.Brightness = v })
	case alice.CapColor:
		switch a.State.Instance {
		case "rgb":
			clr := int(a.State.Value.(float64))
			if err := c.SetColor(ctx, clr>>16&0xFF, clr>>8&0xFF, clr&0xFF); err != nil {
				return err
			}
			d.set(func(s *status) { s.Mode, s.Color = ModeColor, clr })
		case "scene":
			m, _ := d.movieFor(a.State.Value.(string))
			if err := c.SetMovie(ctx, m.ID); err != nil {
				return err
			}
			d.set(func(s *status) {
				s.Mode = ModeMovie
				s.Movie = MovieRef{ID: m.ID, UniqueID: m.UniqueID, Name: m.Name}
			})
		}
	}
	return nil
}

// set меняет известное состояние после команды.
func (d *Device) set(f func(*status)) {
	d.mu.Lock()
	f(&d.st)
	d.mu.Unlock()
}

// Run опрашивает гирлянду, пока ctx не отменён.
func (d *Device) Run(ctx context.Context, changed alice.Changed) {
	d.mu.Lock()
	if d.st.Mode != "" && d.st.Mode != ModeOff {
		d.lastMode = d.st.Mode
	}
	d.mu.Unlock()
	for i := 0; ; i++ {
		d.poll(ctx, changed, i%pollMovies == 0)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(poll):
		}
	}
}

// poll опрашивает гирлянду: состояние и, раз в pollMovies опросов, список
// фильмов.
func (d *Device) poll(ctx context.Context, changed alice.Changed, withMovies bool) {
	c := d.getClient()
	s, err := c.Summary(ctx)
	if err != nil {
		d.mu.Lock()
		had := d.have
		d.have = false
		d.mu.Unlock()
		metrics.SourceConnected(SourceName, d.ID, false)
		if had {
			changed(nil)
		}
		d.Log.Debug("гирлянда Twinkly: опрос не удался", "device", d.ID, "err", err)
		return
	}
	d.mu.Lock()
	before, had := d.st, d.have
	st := status{Mode: s.LedMode.Mode, Brightness: s.Brightness(),
		Color: s.Color.Red<<16 | s.Color.Green<<8 | s.Color.Blue}
	if s.LedMode.Movie != nil {
		st.Movie = *s.LedMode.Movie
	}
	st.Model, st.MAC, st.Name, st.Known = before.Model, before.MAC, before.Name, before.Known
	d.st, d.have = st, true
	if st.Mode != ModeOff {
		d.lastMode = st.Mode
	}
	changedState := d.st != before || !had
	d.mu.Unlock()
	if !st.Known {
		// gestalt без входа: имя, модель и MAC запоминаются один раз.
		if info, err := c.Gestalt(ctx); err == nil {
			d.mu.Lock()
			d.st.Model, d.st.MAC, d.st.Name, d.st.Known = info.Model, info.MAC, info.Name, true
			d.mu.Unlock()
		}
	}
	metrics.SourceConnected(SourceName, d.ID, true)
	if changedState {
		changed(nil)
	}
	if withMovies {
		d.pollMovies(ctx, c, changed)
	}
}

// pollMovies обновляет список фильмов гирлянды: от него зависят сцены.
func (d *Device) pollMovies(ctx context.Context, c *Client, changed alice.Changed) {
	movies, err := c.Movies(ctx)
	if err != nil {
		d.Log.Debug("гирлянда Twinkly: список фильмов не получен", "device", d.ID, "err", err)
		return
	}
	d.mu.Lock()
	renew := !slices.Equal(d.movies, movies)
	d.movies = movies
	d.mu.Unlock()
	if renew && d.ListChanged != nil {
		d.ListChanged()
	}
}

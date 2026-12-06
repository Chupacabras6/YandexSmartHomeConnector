package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// copySelect вырезает список приборов в форме копирования: id прибора встречается на
// странице и в других списках.
func copySelect(body string) string {
	i := strings.Index(body, `<select name="from">`)
	if i < 0 {
		return ""
	}
	j := strings.Index(body[i:], "</select>")
	if j < 0 {
		return ""
	}
	return body[i : i+j]
}

// Копирование сопоставлений: в списке только приборы того же типа со своими
// сопоставлениями; перенос в профиль типа убирает сопоставления прибора и кладёт их в
// профиль типа.
func TestCopyMappings(t *testing.T) {
	f := newFixture(t, `devices:
  oven:
    name: Духовка
    room: Кухня
    source: demo
    demo: Oven
    profile:
      on_off: power
  oven2:
    name: Печка
    room: Кухня
    source: demo
    demo: Oven
  washer:
    name: Стиральная машина
    room: Ванная
    source: demo
    demo: Dishwasher
    profile:
      on_off: program
`)
	f.writeUser(testPassword)
	f.login()
	// У oven есть свои сопоставления: виден перенос в профиль типа; копировать не откуда,
	// среди приборов того же типа нет ни одного со своими сопоставлениями.
	_, body := f.get("/devices/oven")
	if !strings.Contains(body, `id="copy"`) || !strings.Contains(body, "Перенести в профиль типа «Духовой шкаф»") ||
		strings.Contains(body, `/profile/copy"`) {
		t.Fatal("у oven нет переноса или видна лишняя форма копирования")
	}
	// У oven2 копировать можно с oven; переносить некуда; прибора чужого типа в списке нет.
	_, body = f.get("/devices/oven2")
	from := copySelect(body)
	if !strings.Contains(body, `id="copy"`) || !strings.Contains(from, `value="oven"`) ||
		strings.Contains(from, `value="washer"`) || strings.Contains(body, "Перенести в профиль типа") {
		t.Fatal("у oven2 неверная секция копирования")
	}
	// Копирование заменяет сопоставления oven2 копией профиля oven.
	f.get("/devices/oven2")
	if status, _, to := f.post("/devices/oven2/profile/copy", url.Values{"from": {"oven"}}); status != http.StatusSeeOther || to != "/devices/oven2#copy" {
		t.Fatalf("копирование: %d %s", status, to)
	}
	p := f.config().Devices["oven2"].Profile
	if p == nil || p.OnOff != "power" {
		t.Fatalf("сопоставления не скопированы: %+v", p)
	}
	// После копирования oven2 виден в списке oven, прибор чужого типа - никогда.
	if _, body = f.get("/devices/oven"); !strings.Contains(copySelect(body), `value="oven2"`) ||
		strings.Contains(copySelect(body), `value="washer"`) {
		t.Fatal("в списке oven неверные приборы")
	}
	// Прибор другого типа и несуществующий прибор - 404.
	if status, _, _ := f.post("/devices/oven/profile/copy", url.Values{"from": {"washer"}}); status != http.StatusNotFound {
		t.Fatalf("чужой тип: %d", status)
	}
	if status, _, _ := f.post("/devices/nothing/profile/copy", url.Values{"from": {"oven"}}); status != http.StatusNotFound {
		t.Fatalf("чужой прибор: %d", status)
	}
	// Перенос: у oven2 сопоставления становятся профилем типа, у прибора их больше нет.
	f.get("/devices/oven2")
	if status, _, to := f.post("/devices/oven2/profile/move-to-type", url.Values{}); status != http.StatusSeeOther || to != "/devices/oven2#copy" {
		t.Fatalf("перенос: %d %s", status, to)
	}
	cfg := f.config()
	if cfg.Devices["oven2"].Profile != nil || cfg.Profiles["Oven"] == nil || cfg.Profiles["Oven"].OnOff != "power" {
		t.Fatalf("перенос не сработал: прибор %+v, профиль типа %+v", cfg.Devices["oven2"].Profile, cfg.Profiles["Oven"])
	}
	if cfg.Devices["oven"].Profile == nil {
		t.Fatal("перенос чужих сопоставлений затронул профиль oven")
	}
	// Перенос прибора без своих сопоставлений - ошибка на странице прибора.
	f.get("/devices/oven2")
	if status, _, to := f.post("/devices/oven2/profile/move-to-type", url.Values{}); status != http.StatusSeeOther || to != "/devices/oven2#copy" {
		t.Fatalf("перенос без сопоставлений: %d %s", status, to)
	}
}

// Без своих сопоставлений и без приборов того же типа секция копирования не показывается.
func TestCopyMappingsHidden(t *testing.T) {
	f := newFixture(t, demoConfig)
	f.writeUser(testPassword)
	f.login()
	if _, body := f.get("/devices/oven"); strings.Contains(body, `id="copy"`) {
		t.Fatal("секция копирования видна без причин")
	}
}

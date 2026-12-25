// Тексты скрипта на языке страницы: русский текст - ключ. Без перевода остаётся русский. trf подставляет
// значения вместо %s.
const scriptTexts = JSON.parse(document.documentElement.dataset.i18n || "{}");
const tr = (s) => scriptTexts[s] || s;
function trf(s, ...args) {
  return tr(s).replace(/%s/g, () => args.shift());
}

// Скрипт веб-интерфейса hcgateway. Страницы работают и без него: скрипт только прячет
// лишние поля, показывает вкладки, обновляет состояние приборов и бережёт введённое.
"use strict";

// Поля с data-sources видны только при выбранном источнике из списка. Скрытые поля
// отключаются: браузер их не отправляет.
function bindSources(select) {
  const form = select.form;
  const update = () => {
    form.querySelectorAll("[data-sources]").forEach((el) => {
      const on = el.dataset.sources.split(" ").includes(select.value);
      el.hidden = !on;
      el.querySelectorAll("input, select, textarea").forEach((i) => { i.disabled = !on; });
    });
  };
  select.addEventListener("change", update);
  update();
}

// Поле с data-when видно, только когда поле формы с этим именем равно одному из data-is
// (через пробел) или начинается с data-prefix. Скрытые поля отключаются: браузер их не
// отправляет.
function bindWhen(el) {
  const field = el.closest("form").elements.namedItem(el.dataset.when);
  if (!field) {
    return;
  }
  const update = () => {
    const v = field.value;
    const on = (el.dataset.is || "").split(" ").includes(v) || (el.dataset.prefix !== undefined && v.startsWith(el.dataset.prefix));
    el.hidden = !on;
    el.querySelectorAll("input, select, textarea").forEach((i) => { i.disabled = !on; });
    el.querySelectorAll("[data-when]").forEach((inner) => inner.dispatchEvent(new Event("refresh")));
  };
  field.addEventListener("change", update);
  // Внешнее поле с data-when только что показало или спрятало это: условие проверяется снова.
  el.addEventListener("refresh", () => {
    if (!el.parentElement.closest("[hidden]")) {
      update();
    }
  });
  update();
}

// Выбор прибора аккаунта (data-fill-name) подставляет его имя, если имя пустое или
// подставлено раньше.
function bindName(select) {
  const name = select.form.querySelector("input[name=name]");
  if (!name) {
    return;
  }
  let auto = "";
  select.addEventListener("change", () => {
    const option = select.selectedOptions[0];
    const text = option && option.value ? (option.dataset.name || option.textContent.split(",")[0].trim()) : "";
    if (name.value === "" || name.value === auto) {
      name.value = text;
      auto = text;
      name.dispatchEvent(new Event("input", { bubbles: true }));
    }
  });
}

// Идентификатор прибора из имени латиницей, пока владелец не ввёл свой. Правила - те же,
// что у шлюза: он сам так составляет идентификатор, если поле пустое.
const translit = {
  "а": "a", "б": "b", "в": "v", "г": "g", "д": "d", "е": "e", "ё": "e", "ж": "zh", "з": "z", "и": "i",
  "й": "y", "к": "k", "л": "l", "м": "m", "н": "n", "о": "o", "п": "p", "р": "r", "с": "s", "т": "t",
  "у": "u", "ф": "f", "х": "kh", "ц": "ts", "ч": "ch", "ш": "sh", "щ": "shch", "ъ": "", "ы": "y", "ь": "",
  "э": "e", "ю": "yu", "я": "ya",
};

function slug(name) {
  let out = "";
  let dash = false;
  for (const ch of name.toLowerCase()) {
    let part;
    if (ch in translit) {
      part = translit[ch];
    } else if (/^[a-z0-9]$/.test(ch)) {
      part = ch;
    } else {
      dash = out.length > 0;
      continue;
    }
    if (part === "") {
      continue;
    }
    if (dash) {
      out += "-";
      dash = false;
    }
    out += part;
  }
  if (out.length > 64) {
    out = out.slice(0, 64).replace(/-+$/, "");
  }
  return out || "device";
}

function bindSlug(input) {
  const name = input.form.querySelector("input[name=name]");
  const taken = new Set((input.dataset.taken || "").split(" ").filter(Boolean));
  let auto = input.value === "";
  const free = (base) => {
    let id = base;
    for (let n = 2; taken.has(id); n++) {
      const suffix = "-" + n;
      id = base.slice(0, 64 - suffix.length).replace(/-+$/, "") + suffix;
    }
    return id;
  };
  const update = () => {
    if (auto) {
      input.value = name.value.trim() ? free(slug(name.value)) : "";
    }
  };
  name.addEventListener("input", update);
  input.addEventListener("input", () => { auto = input.value === ""; });
  update();
}

// Раскрытые разделы редактора сопоставлений помнятся в браузере. Разделы с ошибкой
// сервер открывает сам, а ссылка на раздел раскрывает его до перехода.
const EDITOR_OPEN_KEY = "hcgateway-editor-open";

function editorSectionNodes() {
  return Array.from(document.querySelectorAll("#map-editor details.editor-section"));
}

function rememberEditorOpen() {
  const ids = editorSectionNodes().filter((d) => d.open).map((d) => d.id);
  try {
    localStorage.setItem(EDITOR_OPEN_KEY, JSON.stringify(ids));
  } catch {
    // Без хранилища браузера разделы просто не запоминаются.
  }
}

function bindEditorAccordion() {
  const sections = editorSectionNodes();
  if (sections.length === 0) {
    return;
  }
  let saved = [];
  try {
    const raw = JSON.parse(localStorage.getItem(EDITOR_OPEN_KEY) || "[]");
    if (Array.isArray(raw)) {
      saved = raw.filter((id) => typeof id === "string");
    }
  } catch {
    saved = [];
  }
  sections.forEach((section) => {
    if (!section.open && saved.includes(section.id)) {
      section.open = true;
    }
    section.addEventListener("toggle", rememberEditorOpen);
  });
}

// Вкладки страницы прибора. Без скрипта ссылки вкладок ведут к разделам. Вкладка - в адресе
// (#tab-…), поэтому обновление страницы её не сбрасывает. Адрес раздела (#modes) открывает
// вкладку раздела; data-active и data-focus - вкладка и раздел страницы с ошибкой формы.
function bindTabs(nav) {
  const links = Array.from(nav.querySelectorAll("a[href^='#']"));
  const panels = links.map((a) => document.getElementById(a.hash.slice(1))).filter(Boolean);
  if (panels.length === 0) {
    return;
  }
  const show = (panel) => {
    links.forEach((a) => {
      const on = a.hash.slice(1) === panel.id;
      a.classList.toggle("on", on);
      if (on) {
        a.setAttribute("aria-current", "page");
      } else {
        a.removeAttribute("aria-current");
      }
    });
    panels.forEach((p) => { p.hidden = p !== panel; });
  };
  const panelOf = (el) => el && panels.find((p) => p.contains(el));
  const focus = nav.dataset.focus ? document.getElementById(nav.dataset.focus) : null;
  show(panelOf(target()) || panelOf(focus) || document.getElementById(nav.dataset.active || "") || panels[0]);
  if (!location.hash && focus) {
    reveal(focus);
    focus.scrollIntoView();
  }
  links.forEach((a) => a.addEventListener("click", (e) => {
    e.preventDefault();
    show(document.getElementById(a.hash.slice(1)));
    history.replaceState(null, "", a.hash);
  }));
  window.addEventListener("hashchange", () => {
    const el = target();
    reveal(el);
    const panel = panelOf(el);
    if (panel) {
      show(panel);
      if (!panels.includes(el)) {
        el.scrollIntoView();
      }
    }
  });
}

// target - элемент из адреса страницы (#раздел) или null.
function target() {
  if (!location.hash) {
    return null;
  }
  try {
    return document.getElementById(decodeURIComponent(location.hash.slice(1)));
  } catch {
    return null;
  }
}

// Раздел из адреса виден: свёрнутые разделы вокруг него раскрываются.
function reveal(el) {
  let opened = false;
  for (let p = el; p; p = p.parentElement) {
    if (p.tagName === "DETAILS" && !p.open) {
      p.open = true;
      opened = true;
    }
  }
  if (opened) {
    rememberEditorOpen();
  }
}

// Сообщение о сделанном - в разделе, где была кнопка: после действия шлюз ведёт на адрес
// раздела (#раздел). Плитка прибора получает сообщение внизу.
function placeFlash(el) {
  const flash = document.querySelector("main > .flash");
  if (!flash || !el || el.classList.contains("tab")) {
    return;
  }
  if (el.classList.contains("tile")) {
    el.append(flash);
    return;
  }
  const head = el.querySelector(":scope > summary, :scope > h2, :scope > h3");
  if (head) {
    head.after(flash);
  } else {
    el.prepend(flash);
  }
}

// Страница прибора и «Всё о приборе»: поток SSE присылает снимок состояния при каждом
// изменении. Строки собираются через textContent: значения прибора не становятся разметкой.
function cell(row, text, code) {
  const td = row.insertCell();
  if (code) {
    const c = document.createElement("code");
    c.textContent = text;
    td.appendChild(c);
  } else {
    td.textContent = text;
  }
  return td;
}

function span(className, text) {
  const s = document.createElement("span");
  s.className = className;
  s.textContent = text;
  return s;
}

function fill(tbody, items, empty, columns, render) {
  if (!tbody) {
    return;
  }
  tbody.replaceChildren();
  if (!items || items.length === 0) {
    const td = tbody.insertRow().insertCell();
    td.colSpan = columns;
    td.textContent = empty;
  } else {
    items.forEach((item) => render(tbody.insertRow(), item));
  }
  bindCards(tbody.closest("table"));
}

// aliceCells - устройство Алисы и его умения: как в шаблоне страницы.
function aliceCells(row, a) {
  const name = row.insertCell();
  name.append(a.name + " ", span("tech", a.id));
  const td = row.insertCell();
  if (a.error) {
    td.append(span("err", a.error), " ", span("tech", a.code), document.createElement("br"));
  }
  (a.items || []).forEach((it) => {
    const b = document.createElement("b");
    b.textContent = it.value;
    td.append(it.label + ": ", b, " ", span("tech", it.tech), document.createElement("br"));
  });
}

// compactCells - то же коротко, для страницы прибора: имена Яндекса - в подсказке при
// наведении. Недоступность устройства и так видна по метке состояния.
function compactCells(row, a) {
  const name = row.insertCell();
  name.textContent = a.name;
  name.title = a.id;
  const td = row.insertCell();
  if (a.error && a.code !== "DEVICE_UNREACHABLE") {
    const err = span("err", a.error);
    err.title = a.code;
    td.append(err, document.createElement("br"));
  }
  (a.items || []).forEach((it) => {
    const item = document.createElement("span");
    item.title = it.tech;
    const b = document.createElement("b");
    b.textContent = it.value;
    item.append(it.label + ": ", b);
    td.append(item, document.createElement("br"));
  });
}

// chip - метка состояния: run - работает, idle - на связи, off - нет связи, warn - требует
// внимания, err - ошибка.
function chip(tone, text) {
  return span("chip " + tone, text);
}

// stateChips - метка состояния и, если прибор требует внимания, метка с причиной.
// noticeHref - адрес для метки причины: метка становится ссылкой на этот адрес.
function stateChips(tone, text, notice, noticeHref) {
  if (!notice) {
    return [chip(tone, text)];
  }
  const warn = chip("warn", notice);
  if (!noticeHref) {
    return [chip(tone, text), warn];
  }
  const link = document.createElement("a");
  link.href = noticeHref;
  link.className = warn.className;
  link.replaceChildren(...warn.childNodes);
  return [chip(tone, text), link];
}

// bindStream наблюдает за потоком SSE: событие reload от шлюза (настройки изменились,
// страница открыта по старой версии) перезагружает страницу; обрыв потока показывает
// полосу «нет связи со шлюзом», а восстановление её прячет.
function bindStream(source) {
  source.addEventListener("reload", () => location.reload());
  source.onerror = () => {
    if (document.getElementById("conn-lost")) {
      return;
    }
    const p = document.createElement("p");
    p.className = "attention";
    p.id = "conn-lost";
    p.setAttribute("role", "alert");
    p.textContent = tr("Нет связи со шлюзом: данные на странице могут устареть. Если страница долго не обновляется, войдите заново.");
    document.querySelector("main").prepend(p);
  };
  source.onopen = () => {
    const p = document.getElementById("conn-lost");
    if (p) {
      p.remove();
    }
  };
}

function bindLive(live) {
  const source = new EventSource(live.dataset.stream);
  bindStream(source);
  source.addEventListener("state", (e) => {
    const s = JSON.parse(e.data);
    document.querySelectorAll("[data-online]").forEach((el) => el.replaceChildren(...stateChips(s.tone, s.summary, s.notice)));
    document.querySelectorAll("[data-offline]").forEach((el) => {
      el.hidden = s.online;
    });
    const valueCells = (row, v) => {
      row.classList.toggle("stale", Boolean(v.last));
      cell(row, v.key, true);
      const value = cell(row, v.value);
      if (v.last) {
        value.append(" ", span("tech", v.last));
      }
      cell(row, v.mapping);
    };
    fill(document.getElementById("values"), s.values, tr("Прибор пока ничего не сообщил."), 3, valueCells);
    fill(document.getElementById("values-empty"), s.emptyFavorites, "", 3, valueCells);
    document.querySelectorAll("[data-empty-favorites]").forEach((el) => {
      const n = s.emptyFavorites ? s.emptyFavorites.length : 0;
      el.hidden = n === 0;
      el.querySelector("[data-count]").textContent = n;
    });
    const mappings = document.getElementById("mappings");
    fill(mappings, s.mappings, "", 6, mapCells);
    groupMappingRows(mappings);
    filterMappings();
    syncMappingDraft();
    fill(document.getElementById("history"), s.history, tr("Изменений пока не было."), 4, (row, h) => {
      cell(row, h.time);
      cell(row, h.kind);
      cell(row, h.key, true);
      cell(row, h.value);
    });
    const alice = document.getElementById("alice");
    if (alice && alice.hasAttribute("data-compact")) {
      // Страница прибора: без связи таблица скрыта, устройства без значений не показаны.
      alice.closest(".wrap").hidden = !s.online;
      const shown = (s.alice || []).filter((a) => (a.items && a.items.length > 0) || (a.error && a.code !== "DEVICE_UNREACHABLE"));
      fill(alice, shown, "", 2, compactCells);
    } else {
      fill(alice, s.alice, "", 2, aliceCells);
    }
  });
}

// setSwitch показывает на кнопке питания положение on.
function setSwitch(button, on) {
  button.value = on ? "false" : "true";
  button.classList.toggle("on", on);
  button.setAttribute("aria-checked", String(on));
  button.querySelector("span").textContent = on ? tr("Выключить") : tr("Включить");
}

// Команду питания прибора с соответствующей настройкой владелец подтверждает до отправки.
function bindPowerConfirm(form) {
  form.addEventListener("submit", (e) => {
    const name = form.dataset.confirmPower;
    if (name && !window.confirm(trf("Подтвердить команду питания прибора «%s»?", name))) {
      e.preventDefault();
      e.stopImmediatePropagation();
    }
  });
}

// bindCopyConfirm просит подтверждение перед копированием сопоставлений: сопоставления
// этого прибора заменяются.
function bindCopyConfirm(form) {
  form.addEventListener("submit", (e) => {
    const sel = form.querySelector("select[name=from]");
    const name = sel && sel.selectedOptions.length ? sel.selectedOptions[0].textContent : "";
    if (name && !window.confirm(trf("Скопировать сопоставления с прибора %s? Сопоставления этого прибора будут заменены.", name))) {
      e.preventDefault();
      e.stopImmediatePropagation();
    }
  });
}

// bindMoveConfirm просит подтверждение перед переносом сопоставлений в профиль типа:
// их увидят все приборы этого типа.
function bindMoveConfirm(form) {
  form.addEventListener("submit", (e) => {
    const type = form.dataset.confirmMove;
    if (type && !window.confirm(trf("Сопоставления прибора станут профилем типа «%s». Их увидят все приборы этого типа. Продолжить?", type))) {
      e.preventDefault();
      e.stopImmediatePropagation();
    }
  });
}

// sendSwitch отправляет питание плитки без перезагрузки и показывает итог на этой плитке.
// Её же использует групповое выключение: у каждого прибора виден свой результат.
async function sendSwitch(form) {
  const button = form.querySelector("button.switch");
  if (!button || form.dataset.busy) {
    return;
  }
  const on = button.value === "true";
  const body = new URLSearchParams(new FormData(form));
  body.set("value", button.value);
  form.dataset.busy = "1";
  setSwitch(button, on);
  button.classList.add("pending");
  const tile = form.closest(".tile");
  tile.querySelectorAll(".flash").forEach((el) => el.remove());
  let reason = "";
  try {
    const resp = await fetch(form.action, { method: "POST", body, headers: { Accept: "application/json" }, credentials: "same-origin" });
    const r = await resp.json();
    if (!r.ok) {
      reason = r.text;
    }
  } catch (err) {
    reason = tr("Не выполнено: шлюз не ответил.");
  }
  button.classList.remove("pending");
  delete form.dataset.busy;
  if (reason) {
    setSwitch(button, !on);
    const p = document.createElement("p");
    p.className = "flash err";
    p.setAttribute("role", "status");
    p.textContent = reason;
    tile.append(p);
  }
}

// Кнопка питания на плитке - без перезагрузки страницы. Без скрипта форма отправляется как обычно.
function bindSwitch(form) {
  if (!form.querySelector("button.switch") || !window.fetch) {
    return;
  }
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    // Общая отправка форм (bindForms) не нужна: страница не уходит.
    e.stopPropagation();
    await sendSwitch(form);
  });
}

// Быстрые команды плитки: кнопка открывает модальную панель с режимом и числом. Панель
// открывается нажатием и фокусом с клавиатуры, закрывается Escape или крестиком и возвращает
// фокус на кнопку. Tab не выходит из открытой панели. Каждая команда уходит тем же POST,
// что кнопки на странице прибора, и печатает ответ рядом с собой.
function bindQuickPanel(trigger) {
  const dialog = document.getElementById(trigger.getAttribute("aria-controls") || "");
  if (!dialog || !dialog.showModal || !dialog.close) {
    return;
  }
  const closeButton = dialog.querySelector("[data-quick-close]");
  const control = dialog.querySelector('select[name="value"], input[name="value"]');
  let skipFocus = false;
  const focusable = () => Array.from(dialog.querySelectorAll("a[href], button, input, select, textarea, [tabindex]")).filter((el) =>
    !el.disabled && el.tabIndex >= 0 && el.getClientRects().length > 0);
  const close = () => {
    if (!dialog.open) {
      return;
    }
    skipFocus = true;
    dialog.close();
    trigger.setAttribute("aria-expanded", "false");
    trigger.focus({ preventScroll: true });
    // Возврат фокуса браузер завершает отдельной задачей; окно ожидания не даёт панели
    // открыться заново из-за этого же фокуса.
    setTimeout(() => { skipFocus = false; }, 0);
  };
  const open = () => {
    if (dialog.open) {
      return;
    }
    dialog.showModal();
    trigger.setAttribute("aria-expanded", "true");
    const target = control || closeButton || dialog;
    if (target && target.focus) {
      target.focus({ preventScroll: true });
    }
  };
  trigger.addEventListener("click", open);
  // Фокус тоже открывает панель, в том числе после Tab с клавиатуры. Возврат фокуса
  // после закрытия панель заново не открывает: skipFocus стоит на время возврата.
  trigger.addEventListener("focus", () => {
    if (!skipFocus) {
      open();
    }
  });
  if (closeButton) {
    closeButton.addEventListener("click", close);
  }
  dialog.addEventListener("cancel", (e) => {
    e.preventDefault();
    close();
  });
  dialog.addEventListener("close", () => {
    trigger.setAttribute("aria-expanded", "false");
  });
  dialog.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
      return;
    }
    if (e.key !== "Tab") {
      return;
    }
    const items = focusable();
    if (!items.length) {
      e.preventDefault();
      return;
    }
    const first = items[0];
    const last = items[items.length - 1];
    const cur = document.activeElement;
    if (e.shiftKey) {
      if (cur === first || !dialog.contains(cur)) {
        e.preventDefault();
        last.focus();
      }
    } else if (cur === last || !dialog.contains(cur)) {
      e.preventDefault();
      first.focus();
    }
  });
  dialog.querySelectorAll("form[data-quick-command]").forEach((form) => {
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      // Общий обработчик форм (bindForms) не нужен: страница не уходит и черновик не теряется.
      e.stopPropagation();
      if (form.dataset.busy) {
        return;
      }
      const send = form.querySelector('button[type="submit"]') || form.querySelector("button");
      const result = form.querySelector("[data-quick-result]");
      if (!send) {
        return;
      }
      form.dataset.busy = "1";
      send.disabled = true;
      if (result) {
        result.hidden = false;
        result.className = "quick-result pending";
        result.textContent = tr("Отправка…");
      }
      let ok = false;
      let text = "";
      try {
        const resp = await fetch(form.action, {
          method: "POST",
          body: new URLSearchParams(new FormData(form)),
          headers: { Accept: "application/json" },
          credentials: "same-origin",
        });
        if (resp.ok) {
          const data = await resp.json();
          ok = Boolean(data && data.ok);
          text = data && typeof data.text === "string" ? data.text : "";
        }
      } catch {
        text = "";
      }
      if (result) {
        result.className = "quick-result " + (ok ? "ok" : "err");
        result.textContent = text || tr(ok ? "Команда выполнена." : "Не выполнено: шлюз не ответил.");
      }
      send.disabled = false;
      delete form.dataset.busy;
    });
  });
}

// updateRoomOff показывает групповую кнопку, только когда в комнате есть что выключить.
function updateRoomOff(room) {
  const off = room.querySelector(":scope > .room-head form[data-room-off]");
  if (!off) {
    return;
  }
  const any = Array.from(room.querySelectorAll(".tile-foot form")).some((form) => {
    const button = form.querySelector("button.switch");
    return !form.hidden && button && button.value === "false";
  });
  off.hidden = !any;
}

// «Выключить всё» посылает команду каждому включённому прибору комнаты. Если хотя бы один
// требует подтверждения, спрашиваем один раз. Без скрипта эту операцию выполняет сам шлюз.
function bindRoomOff(form) {
  if (!window.fetch) {
    return;
  }
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (form.dataset.busy) {
      return;
    }
    const name = form.dataset.confirmRoom;
    if (name && !window.confirm(trf("Выключить все включённые приборы в комнате «%s»?", name))) {
      return;
    }
    const room = form.closest(".room");
    const forms = Array.from(room.querySelectorAll(".tile-foot form")).filter((item) => {
      const button = item.querySelector("button.switch");
      return !item.hidden && !item.dataset.busy && button && button.value === "false";
    });
    form.dataset.busy = "1";
    form.querySelector("button").disabled = true;
    await Promise.all(forms.map(sendSwitch));
    delete form.dataset.busy;
    form.querySelector("button").disabled = false;
    updateRoomOff(room);
  });
}

// Полоса «Требует внимания»: сколько приборов по каждой причине. data-problems - причины
// «ключ:слова» через «|» в порядке полосы; data-filter - показаны только такие приборы, и
// полоса не прячется.
function updateAttention(bar, rows) {
  const count = {};
  rows.forEach((d) => {
    if (d.problem) {
      count[d.problem] = (count[d.problem] || 0) + 1;
    }
  });
  const parts = [];
  bar.dataset.problems.split("|").forEach((p) => {
    const i = p.indexOf(":");
    const n = count[p.slice(0, i)];
    if (n) {
      parts.push(p.slice(i + 1) + ": " + n);
    }
  });
  const filter = bar.hasAttribute("data-filter");
  bar.querySelector("[data-counts]").textContent = parts.join(" · ") || (filter ? tr("сейчас таких нет") : "");
  bar.hidden = !filter && parts.length === 0;
}

// Текст строки сводки для поиска: видимые ячейки на языке страницы, полный ключ, вид
// умения и instance. Пометки черновика и кнопка копирования в поиск не входят.
function mappingSearch(row) {
  const parts = [];
  const last = row.cells.length - 1;
  Array.from(row.cells).forEach((td, i) => {
    if (i === last) {
      return;
    }
    const copy = td.cloneNode(true);
    copy.querySelectorAll(".draft-will, .map-copy").forEach((node) => node.remove());
    parts.push(copy.textContent);
  });
  ["key", "kind", "instance", "section"].forEach((field) => {
    if (row.dataset[field]) {
      parts.push(row.dataset[field]);
    }
  });
  return parts.join(" ").toLocaleLowerCase();
}

function clearMappingMarks(tbody) {
  const marks = tbody.querySelectorAll("mark");
  if (!marks.length) {
    return;
  }
  marks.forEach((mark) => mark.replaceWith(document.createTextNode(mark.textContent)));
  tbody.querySelectorAll("tr[data-section]").forEach((row) => row.normalize());
}

function highlightMappingRow(row, query) {
  if (!query) {
    return;
  }
  const re = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "gi");
  const last = row.cells.length - 1;
  const walker = document.createTreeWalker(row, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      const parent = node.parentElement;
      if (!parent || parent.closest("button, a, .draft-will")) {
        return NodeFilter.FILTER_REJECT;
      }
      const cell = parent.closest("td");
      if (!cell || Array.from(row.cells).indexOf(cell) === last) {
        return NodeFilter.FILTER_REJECT;
      }
      return node.nodeValue.toLocaleLowerCase().includes(query) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
    },
  });
  const nodes = [];
  while (walker.nextNode()) {
    nodes.push(walker.currentNode);
  }
  nodes.forEach((node) => {
    const text = node.nodeValue;
    const part = document.createDocumentFragment();
    let lastIndex = 0;
    let m;
    while ((m = re.exec(text)) !== null) {
      if (m.index > lastIndex) {
        part.append(document.createTextNode(text.slice(lastIndex, m.index)));
      }
      const mark = document.createElement("mark");
      mark.textContent = m[0];
      part.append(mark);
      lastIndex = re.lastIndex;
    }
    if (lastIndex < text.length) {
      part.append(document.createTextNode(text.slice(lastIndex)));
    }
    node.replaceWith(part);
  });
}

// Фильтр сводки сопоставлений: поиск по полному ключу, короткому имени, умению, instance
// и значению, плюс фильтр по разделу. Заголовки групп показывают число найденных,
// а после обновления по потоку состояния фильтр применяется заново.
function filterMappings() {
  const searchInput = document.querySelector("[data-mapping-search]");
  const sectionSelect = document.querySelector("[data-mapping-section]");
  const resetBtn = document.querySelector("[data-mapping-reset]");
  const emptyEl = document.querySelector("[data-mapping-empty]");
  const tbody = document.getElementById("mappings");
  const countEl = document.querySelector("[data-mapping-count]");
  if (!searchInput || !sectionSelect || !tbody) {
    return;
  }
  const query = searchInput.value.trim().toLocaleLowerCase();
  const section = sectionSelect.value;
  const active = Boolean(query || section);
  const rows = Array.from(tbody.querySelectorAll("tr[data-section]"));
  clearMappingMarks(tbody);

  const totals = new Map();
  rows.forEach((row) => {
    const rowSection = row.dataset.section || "";
    totals.set(rowSection, (totals.get(rowSection) || 0) + 1);
  });
  Array.from(sectionSelect.options).forEach((opt) => {
    if (!opt.value) {
      return;
    }
    if (opt.dataset.base === undefined) {
      opt.dataset.base = opt.textContent;
    }
    opt.textContent = opt.dataset.base + " (" + (totals.get(opt.value) || 0) + ")";
  });

  const stats = new Map();
  let shown = 0;
  rows.forEach((row) => {
    const rowSection = row.dataset.section || "";
    const match = (!section || rowSection === section) && (!query || mappingSearch(row).includes(query));
    row.hidden = !match;
    const st = stats.get(rowSection) || { shown: 0, total: 0 };
    st.total++;
    if (match) {
      st.shown++;
      shown++;
      highlightMappingRow(row, query);
    }
    stats.set(rowSection, st);
  });
  tbody.querySelectorAll("tr.map-group").forEach((group) => {
    const st = stats.get(group.dataset.group || "") || { shown: 0, total: 0 };
    group.hidden = st.shown === 0;
    const count = group.querySelector("[data-group-count]");
    if (count) {
      count.textContent = query ? trf("%s из %s строк", st.shown, st.total) : String(st.total);
    }
  });
  if (countEl) {
    countEl.textContent = active ? trf("Найдено: %s из %s", shown, rows.length) : "";
  }
  if (resetBtn) {
    resetBtn.hidden = !active;
  }
  if (emptyEl) {
    emptyEl.hidden = !active || shown !== 0;
  }
}

// Группы сводки после потока состояния: строки приходят плоским списком, заголовок
// раздела и число строк в нём собираются из полей mapRow.
function groupMappingRows(tbody) {
  if (!tbody) {
    return;
  }
  const rows = Array.from(tbody.querySelectorAll("tr[data-section]"));
  const totals = new Map();
  rows.forEach((row) => {
    const section = row.dataset.section || "";
    totals.set(section, (totals.get(section) || 0) + 1);
  });
  let previous = null;
  rows.forEach((row) => {
    const section = row.dataset.section || "";
    if (section === previous) {
      return;
    }
    previous = section;
    const group = document.createElement("tr");
    group.className = "map-group";
    group.dataset.group = section;
    const head = document.createElement("th");
    head.colSpan = 6;
    head.append(span("map-group-title", row.dataset.groupTitle || section), " ",
      span("map-group-count", String(totals.get(section) || 0)));
    head.querySelector(".map-group-count").dataset.groupCount = "";
    group.append(head);
    row.before(group);
  });
}

// Фильтр складывается с серверным фильтром «требует внимания»: прибор должен пройти оба.
// Ищем по всему тексту плитки: там имя, комната, источник, состояние и показания.
function filterDevices() {
  const input = document.querySelector("[data-device-filter]");
  const list = document.getElementById("list");
  if (!input || !list) {
    return;
  }
  const query = input.value.trim().toLocaleLowerCase();
  const bar = document.getElementById("attention");
  const problems = bar && bar.hasAttribute("data-filter");
  let shown = 0;
  list.querySelectorAll(".tile").forEach((tile) => {
    const match = (!problems || tile.dataset.problem === "1") &&
      (!query || tile.textContent.toLocaleLowerCase().includes(query));
    tile.hidden = !match;
    if (match) {
      shown++;
    }
  });
  document.getElementById("devices-empty").hidden = shown !== 0;
}

// Список приборов: поток SSE присылает состояние всех приборов, метки и кнопки питания на
// плитках обновляются на месте.
function bindDevices(list) {
  const source = new EventSource(list.dataset.stream);
  bindStream(source);
  const bar = document.getElementById("attention");
  source.addEventListener("list", (e) => {
    const rows = JSON.parse(e.data);
    if (bar) {
      updateAttention(bar, rows);
    }
    rows.forEach((d) => {
      const tile = document.getElementById("d-" + d.id);
      if (!tile) {
        return;
      }
      tile.classList.remove("run", "idle", "off", "warn", "err");
      tile.classList.add(d.tone);
      tile.dataset.problem = d.problem ? "1" : "0";
      const nomap = d.problem === "nomap" ? "/devices/" + encodeURIComponent(d.id) + "#tab-map" : null;
      tile.querySelector(".state").replaceChildren(...stateChips(d.tone, d.state, d.notice, nomap));
      const vals = tile.querySelector(".vals");
      vals.textContent = d.values;
      vals.hidden = !d.values;
      const form = tile.querySelector(".tile-foot form");
      if (form && !form.dataset.busy) {
        form.hidden = !d.switch;
        setSwitch(form.querySelector("button"), d.on);
      }
    });
    list.querySelectorAll(".room").forEach(updateRoomOff);
    filterDevices();
  });
}

// Язык: тексты страницы приходят с сервера, поэтому выбор запоминается в cookie на год и страница
// загружается заново. Кнопка «Применить» нужна только без скрипта.
function bindLang(select) {
  select.form.querySelector("[data-lang-apply]").hidden = true;
  select.addEventListener("change", () => {
    const age = select.value ? "; Max-Age=31536000" : "; Max-Age=0";
    document.cookie = "hcgateway-lang=" + select.value + "; Path=/" + age + "; SameSite=Strict; Secure";
    location.reload();
  });
}

// Тема: выбор сразу меняет страницу и запоминается в cookie браузера на год. По cookie шлюз
// сам ставит тему в разметку следующих страниц. Кнопка «Применить» нужна только без скрипта.
function bindTheme(select) {
  select.form.querySelector("[data-theme-apply]").hidden = true;
  select.addEventListener("change", () => {
    const theme = select.value;
    if (theme) {
      document.documentElement.dataset.theme = theme;
      document.cookie = "hcgateway-theme=" + theme + "; Path=/; Max-Age=31536000; SameSite=Strict; Secure";
    } else {
      delete document.documentElement.dataset.theme;
      document.cookie = "hcgateway-theme=; Path=/; Max-Age=0; SameSite=Strict; Secure";
    }
    document.querySelectorAll("select[data-theme-select]").forEach((other) => { other.value = theme; });
  });
}

// Редактор сопоставлений: поле имени с подсказками прибора (input[list]) становится списком.
// Последний вариант «другое…» показывает поле для имени, которого прибор не сообщал.
function bindChoices(input) {
  const list = document.getElementById(input.getAttribute("list"));
  if (!list || list.options.length === 0 || input.closest("[data-sources]")) {
    return;
  }
  const select = document.createElement("select");
  const empty = document.createElement("option");
  empty.value = "";
  empty.textContent = input.placeholder || "-";
  select.append(empty);
  let found = input.value === "";
  // У функций прибора (data-keys) подпись - подсказка к имени: имя первым.
  const keys = list.hasAttribute("data-keys");
  Array.from(list.options).forEach((o) => {
    const opt = document.createElement("option");
    opt.value = o.value;
    const label = o.getAttribute("label") || "";
    if (keys) {
      opt.textContent = label ? o.value + " · " + label : o.value;
    } else {
      opt.textContent = label && label !== o.value ? label + " (" + o.value + ")" : o.value;
    }
    if (o.value === input.value) {
      opt.selected = true;
      found = true;
    }
    select.append(opt);
  });
  const other = document.createElement("option");
  other.value = "\u0000other";
  other.textContent = tr("другое…");
  select.append(other);
  if (!found) {
    other.selected = true;
  }
  const sync = () => {
    const custom = select.value === other.value;
    input.hidden = !custom;
    if (!custom) {
      input.value = select.value;
    }
  };
  select.addEventListener("change", () => {
    sync();
    input.dispatchEvent(new Event("input", { bubbles: true }));
    if (!input.hidden) {
      input.focus();
    }
  });
  input.before(select);
  sync();
}

// option - подсказка из списка поля input для его значения или null.
function option(input) {
  const list = document.getElementById(input.getAttribute("list"));
  return list ? Array.from(list.options).find((o) => o.value === input.value) || null : null;
}

// Подсказка у поля функции прибора (data-hint): значение сейчас и пределы - из подписи
// варианта в списке поля. Выбор другой функции сразу меняет подсказку.
function bindHint(hint) {
  const input = hint.parentElement.querySelector("input[list]");
  if (!input) {
    return;
  }
  const update = () => {
    const o = option(input);
    hint.textContent = o ? o.getAttribute("label") || "" : "";
  };
  input.addEventListener("input", update);
  input.addEventListener("change", update);
}

// Имя для голоса (data-names - имена и комнаты приборов, data-self - сам прибор): подсказка
// «В Алисе: …» и предупреждение, если в той же комнате уже есть прибор с таким именем.
function bindNames(form) {
  const name = form.querySelector('input[name="name"]');
  const room = form.querySelector('input[name="room"]');
  const voice = form.querySelector("[data-voice]");
  const dupe = form.querySelector("[data-dupe]");
  if (!name || !room || !voice || !dupe) {
    return;
  }
  let list = [];
  try {
    list = JSON.parse(form.dataset.names || "[]") || [];
  } catch (e) {
    list = [];
  }
  const key = (s) => s.trim().toLowerCase();
  const update = () => {
    const r = room.value.trim();
    const typed = name.value.trim();
    voice.textContent = !typed ? "" : r ? trf("В Алисе: «%s», комната «%s»", typed, r) : trf("В Алисе: «%s», без комнаты", typed);
    const other = list.find((d) => d.id !== form.dataset.self && key(d.name) === key(name.value) && key(d.room) === key(r));
    dupe.textContent = !other ? "" : r ? trf("В комнате «%s» уже есть прибор «%s»: голосом их не различить.", r, other.name) :
      trf("Без комнаты уже есть прибор «%s»: голосом их не различить.", other.name);
    dupe.hidden = !other;
  };
  name.addEventListener("input", update);
  room.addEventListener("input", update);
  update();
}

// formulas - готовые пересчёты показания: множитель и слагаемое, как у шлюза.
const formulas = {
  minutes_to_seconds: [60, 0],
  hours_to_seconds: [3600, 0],
  fahrenheit_to_celsius: [5 / 9, -160 / 9],
  fraction_to_percent: [100, 0],
  weight_to_percent: [100 / 1700, 0],
};

function decimal(text, fallback) {
  const x = parseFloat(String(text).replace(",", "."));
  return Number.isNaN(x) ? fallback : x;
}

// Пересчёт показания до сохранения (data-result): значение прибора сейчас - data-now у
// варианта в списке состояний, формула - выбранный пересчёт. Результат - до сотых и в границах, как у шлюза.
function bindResult(p) {
  const box = p.closest("fieldset");
  const field = (name) => box.querySelector('[name$=".' + name + '"]');
  const status = field("status");
  const convert = field("convert");
  const scale = field("scale");
  const offset = field("offset");
  const volume = field("volume");
  const low = field("min");
  const high = field("max");
  const unit = field("unit");
  if (!status || !convert) {
    return;
  }
  const update = () => {
    const o = option(status);
    const raw = o && o.dataset.now !== undefined ? decimal(o.dataset.now, NaN) : NaN;
    if (Number.isNaN(raw)) {
      p.textContent = "";
      return;
    }
    let f = formulas[convert.value];
    if (convert.value === "custom") {
      f = [decimal(scale && scale.value, 1), decimal(offset && offset.value, 0)];
    }
    if (convert.value === "weight_to_percent") {
      f = [100 / (decimal(volume && volume.value, 1.7) * 1000), 0];
    }
    let v = Math.round((f ? raw * f[0] + f[1] : raw) * 100) / 100;
    const lowest = decimal(low && low.value, NaN);
    const highest = decimal(high && high.value, NaN);
    if (!Number.isNaN(lowest)) {
      v = Math.max(v, lowest);
    }
    if (!Number.isNaN(highest)) {
      v = Math.min(v, highest);
    }
    const u = unit && unit.value ? option(unit) : null;
    const label = u ? u.getAttribute("label") || u.value : unit ? unit.value : "";
    p.textContent = trf("сейчас %s → %s", raw, v + (label ? " " + label : ""));
  };
  [status, convert, scale, offset, volume, low, high, unit].forEach((el) => {
    if (el) {
      el.addEventListener("input", update);
      el.addEventListener("change", update);
    }
  });
}

// mapCells - строка сводки сопоставлений: как в шаблоне страницы прибора. Служебные поля
// нужны поиску, переходу «Изменить» и пометкам черновика.
function mapCells(row, m) {
  row.dataset.section = m.section || "";
  if (m.key) {
    row.dataset.key = m.key;
  }
  row.dataset.kind = m.kind || "";
  row.dataset.instance = m.instance || "";
  row.dataset.target = m.target || "";
  row.dataset.groupTitle = m.section_title || "";
  if (m.program) {
    cell(row, tr("программа прибора"));
  } else {
    const name = cell(row, m.label, true);
    name.firstChild.title = m.key;
    if (m.note) {
      name.append(" ", span("muted", m.note));
    }
    const key = span("map-key", "");
    key.append(span("tech map-key-text", m.key));
    const copy = document.createElement("button");
    copy.type = "button";
    copy.className = "ghost map-copy";
    copy.dataset.copyKey = "";
    copy.textContent = tr("Копировать имя");
    key.append(" ", copy);
    name.append(key);
  }
  cell(row, m.now || "-");
  cell(row, m.convert || "-");
  cell(row, m.alice);
  cell(row, m.value || "-");
  const a = document.createElement("a");
  a.href = "#" + m.section;
  a.textContent = tr("Изменить");
  row.insertCell().append(a);
}

// Ссылка «Сопоставить» (?map=имя#раздел) вписывает имя в первое пустое поле имени функции
// прибора (data-map) в разделе.
function prefill(section) {
  const key = new URLSearchParams(location.search).get("map");
  if (!key || !section) {
    return;
  }
  const input = Array.from(section.querySelectorAll("input[data-map]")).find((i) => i.value === "");
  if (input) {
    input.value = key;
    input.hidden = false;
    input.focus();
  }
}

// mappingTarget - точный узел редактора по data-target строки сводки: m:0, r:1, t:0, p:2,
// event:<ключ>, food:<ключ>, water:<ключ> или controls:<имена полей>. base - состояние
// сохранённого поля: по нему находят событие, даже если его ключ уже правят в черновике.
function mappingTarget(section, target, base) {
  const root = document.getElementById(section);
  if (!root || !target) {
    return null;
  }
  const all = (node) => Array.from(node.querySelectorAll("input, select, textarea"));
  const field = (name) => root.querySelector('input[name="' + name + '"], select[name="' + name + '"]');
  const eventRow = (re, key, selector) => {
    const input = Array.from(root.querySelectorAll("input")).find((el) =>
      re.test(el.name) && (el.value === key || (base && base(el) === key)));
    if (!input) {
      return null;
    }
    const row = input.closest(selector) || input;
    return { root: row, focus: row, control: input, controls: all(row) };
  };
  if (target.startsWith("m:")) {
    const select = field("m." + target.slice(2) + ".instance");
    const box = select && (select.closest("tbody[data-mode]") || select.closest("fieldset"));
    return box ? { root: box, focus: box.querySelector("tr.mode-head") || box, control: select, controls: all(box) } : null;
  }
  if (target.startsWith("r:")) {
    const input = field("r." + target.slice(2) + ".option");
    const row = input && input.closest("tr");
    return row ? { root: row, focus: row, control: input, controls: all(row) } : null;
  }
  if (target.startsWith("t:")) {
    const input = field("t." + target.slice(2) + ".setting");
    const row = input && input.closest("tr");
    return row ? { root: row, focus: row, control: input, controls: all(row) } : null;
  }
  if (target.startsWith("p:")) {
    const n = target.slice(2);
    const select = field("p." + n + ".kind");
    const box = select && select.closest("fieldset");
    return box ? { root: box, focus: box, control: field("p." + n + ".status") || select, controls: all(box) } : null;
  }
  if (target.startsWith("event:")) {
    return eventRow(/^b\.\d+\.k$/, target.slice(6), "tr");
  }
  if (target.startsWith("food:")) {
    return eventRow(/^f\.\d+$/, target.slice(5), ".level-row");
  }
  if (target.startsWith("water:")) {
    return eventRow(/^w\.\d+$/, target.slice(6), ".level-row");
  }
  if (target.startsWith("controls:")) {
    const names = target.slice(9).trim().split(/\s+/).filter(Boolean);
    const found = names.map(field).filter(Boolean);
    if (!found.length) {
      return null;
    }
    const first = found[0];
    const focus = first.closest("label") || first.closest("tr") || first.closest("fieldset") || first;
    const box = first.closest("fieldset") || first.closest("tr") || first.closest("label") || first;
    return { root: box, focus, control: first, controls: found };
  }
  return null;
}

// «Изменить» в сводке: после перехода к разделу подсветить точное поле редактора, а у
// строки с полным ключом - скопировать ключ в буфер обмена.
function bindMappingJump() {
  const tbody = document.getElementById("mappings");
  if (!tbody) {
    return;
  }
  tbody.addEventListener("click", (e) => {
    const copy = e.target.closest("[data-copy-key]");
    if (copy) {
      const row = copy.closest("tr");
      const key = row && row.dataset.key;
      if (!key) {
        return;
      }
      const keyEl = row.querySelector(".map-key-text");
      copyTextFeedback(copy, key, () => {
        if (!keyEl) {
          return;
        }
        const range = document.createRange();
        range.selectNodeContents(keyEl);
        const sel = window.getSelection();
        sel.removeAllRanges();
        sel.addRange(range);
      }, tr("Копировать имя"));
      return;
    }
    const a = e.target.closest("a");
    if (!a) {
      return;
    }
    const row = a.closest("tr");
    const key = (row && row.dataset.key) || "";
    const section = row && row.dataset.section;
    const target = (row && row.dataset.target) || "";
    if (!section || (!key && !target)) {
      return;
    }
    setTimeout(() => focusMappingRow(section, key, target), 60);
  });
}

// controlSurface - видимый элемент, через который владелец меняет поле. Поле с подсказками
// прячется за списком «другое…», и фокус уходит на этот список.
function controlSurface(el) {
  if (!el) {
    return null;
  }
  if (!el.hidden && el.getClientRects().length > 0) {
    return el;
  }
  const prev = el.previousElementSibling;
  if (prev && prev.tagName === "SELECT" && Array.from(prev.options).some((o) => o.value === "\u0000other")) {
    return prev;
  }
  return null;
}

function focusMappingRow(section, key, target) {
  const el = document.getElementById(section);
  if (!el) {
    return;
  }
  reveal(el);
  const info = mappingTarget(section, target, mappingDraft ? mappingDraft.base : null);
  let node = info ? info.focus : null;
  let control = info ? info.control : null;
  if (!node && key) {
    const input = Array.from(el.querySelectorAll("input, select, textarea")).find((i) => i.value === key);
    if (input) {
      node = input.closest("tr") || input.closest("label") || input;
      control = input;
    }
  }
  if (!node) {
    return;
  }
  document.querySelectorAll(".row-focus").forEach((el) => {
    clearTimeout(el._focusTimer);
    el.classList.remove("row-focus");
  });
  node.scrollIntoView({ block: "center" });
  node.classList.add("row-focus");
  node._focusTimer = setTimeout(() => node.classList.remove("row-focus"), 2000);
  const direct = controlSurface(control);
  if (direct && !direct.disabled) {
    direct.focus({ preventScroll: true });
    return;
  }
  const inner = node.matches('a[href], button, input, select, textarea, summary') ? node :
    node.querySelector('input:not([type="hidden"]):not(:disabled), select:not(:disabled), textarea:not(:disabled), button:not(:disabled), a[href], summary');
  if (inner && inner.getClientRects().length > 0) {
    inner.focus({ preventScroll: true });
    return;
  }
  if (!node.matches('[tabindex]')) {
    node.tabIndex = -1;
  }
  node.focus({ preventScroll: true });
}

// Таблицы с заголовком из трёх и более колонок на узком экране - карточки: у каждой ячейки
// подпись её колонки.
function bindCards(table) {
  const head = table && table.rows[0];
  if (!head || head.cells.length < 3 || !Array.from(head.cells).every((c) => c.tagName === "TH")) {
    return;
  }
  table.classList.add("cards");
  head.classList.add("head");
  const labels = Array.from(head.cells).map((c) => c.textContent.trim());
  Array.from(table.rows).slice(1).forEach((r) => {
    Array.from(r.cells).forEach((c, i) => {
      if (labels[i] && r.cells.length === labels.length) {
        c.dataset.label = labels[i];
      }
    });
  });
}

// Общий результат копирования: сообщение на кнопке и возврат её подписи через 3 секунды.
// Без https браузер не даёт доступа к буферу обмена: тогда текст выделяется, и владелец
// копирует его сам.
async function copyTextFeedback(button, text, select, restore) {
  try {
    await navigator.clipboard.writeText(text);
    button.textContent = tr("Скопировано");
  } catch {
    select();
    button.textContent = tr("Выделено, скопируйте");
  }
  setTimeout(() => {
    button.textContent = restore;
  }, 3000);
}

// Кнопка «Скопировать» у адреса или секрета.
function bindCopy(el) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = tr("Скопировать");
  const select = () => {
    if (el.tagName === "INPUT") {
      el.select();
      return;
    }
    const range = document.createRange();
    range.selectNodeContents(el);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
  };
  button.addEventListener("click", () => {
    const text = el.tagName === "INPUT" ? el.value : el.textContent;
    copyTextFeedback(button, text, select, tr("Скопировать"));
  });
  el.after(" ", button);
}

// random - n случайных знаков из alphabet без перекоса: байты больше кратного длине
// алфавита отбрасываются.
function random(n, alphabet) {
  const limit = 256 - (256 % alphabet.length);
  let out = "";
  while (out.length < n) {
    for (const b of crypto.getRandomValues(new Uint8Array(n))) {
      if (b < limit && out.length < n) {
        out += alphabet[b % alphabet.length];
      }
    }
  }
  return out;
}

// «Создать идентификатор и секрет» для связки аккаунтов: случайные значения в поля формы
// Яндекса. Секрет остаётся в браузере, пока владелец не сохранит форму.
function bindGenerate(p) {
  const form = p.closest("form");
  const id = form.querySelector("input[name=client_id]");
  const secret = form.querySelector("input[name=client_secret]");
  let copy = false;
  p.hidden = false;
  p.querySelector("button").addEventListener("click", () => {
    id.value = "hcgateway-" + random(8, "0123456789abcdef");
    secret.type = "text";
    secret.value = random(32, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789");
    if (!copy) {
      bindCopy(id);
      bindCopy(secret);
      copy = true;
    }
    id.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

// «Проверить» у строки редактора отправляет прибору команду Алисы и показывает короткий
// ответ рядом с кнопкой. Черновик остаётся на странице, путь команды прежний.
async function runProbe(form, button) {
  const row = button.closest("tr");
  const host = button.closest("td") || row;
  if (!row || !host) {
    return;
  }
  row.querySelectorAll(".test-result").forEach((node) => node.remove());
  const result = span("test-result pending", tr("Проверка…"));
  result.setAttribute("role", "status");
  result.setAttribute("aria-live", "polite");
  host.append(result);
  const body = new URLSearchParams();
  for (const [name, value] of new FormData(form)) {
    if (typeof value === "string") {
      body.append(name, value);
    }
  }
  if (button.name) {
    body.append(button.name, button.value);
  }
  button.disabled = true;
  try {
    const resp = await fetch(button.formAction || button.getAttribute("formaction") || form.action, {
      method: "POST",
      body,
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    const payload = await resp.json();
    if (!payload || typeof payload.text !== "string") {
      throw new Error("status");
    }
    result.className = "test-result " + (payload.ok ? "ok" : "err");
    result.textContent = payload.text;
  } catch {
    result.className = "test-result err";
    result.textContent = tr("Ошибка: шлюз не ответил");
  } finally {
    button.disabled = false;
  }
}

// Несохранённые правки. Форма с правкой помечает свой раздел; уход со страницы - ссылкой
// или кнопкой другой формы - браузер переспрашивает. Пока форма отправляется, её кнопки
// заняты, а на нажатой написано «Подождите…»: второе нажатие не отправит её ещё раз.
function bindForms() {
  const dirty = new Set();
  let leaving = false;
  document.querySelectorAll("main form").forEach((form) => {
    if (!form.querySelector("input[name=version]")) {
      return;
    }
    const mark = () => {
      dirty.add(form);
      const section = form.closest("section, details");
      if (section) {
        section.classList.add("dirty");
      }
    };
    form.addEventListener("input", mark);
    form.addEventListener("change", mark);
  });
  const draft = bindDraftBar(dirty, () => { leaving = true; });
  mappingDraft = draft || null;
  syncMappingDraft();
  let bypassConfirmFor = null;
  document.addEventListener("submit", (e) => {
    const form = e.target;
    const submitter = e.submitter;
    if (submitter && submitter.hasAttribute("formaction")) {
      e.preventDefault();
      runProbe(form, submitter);
      return;
    }
    if (form.dataset.busy) {
      e.preventDefault();
      return;
    }
    const sectionSave = !(submitter && submitter.hasAttribute("formaction")) &&
      ((submitter && submitter.name === "op" && submitter.value === "save") ||
        (!submitter && form.closest("#map-editor") !== null));
    // После выбора «Только раздел» форма отправляется без повторного вопроса.
    const skipChoice = bypassConfirmFor === form;
    if (draft && draft.hasOther(form) && sectionSave && !skipChoice) {
      e.preventDefault();
      draft.askSaveChoice(form, (choice) => {
        if (choice === "all") {
          draft.saveAll();
          return;
        }
        if (choice === "only") {
          bypassConfirmFor = form;
          form.requestSubmit(submitter || undefined);
        }
      });
      return;
    }
    // «Проверить» отправляет форму режимов на другой адрес: её правка не сохраняется.
    const saves = form.method === "post" && !(e.submitter && e.submitter.hasAttribute("formaction"));
    const lost = skipChoice ? false : Array.from(dirty).some((f) => f !== form || !saves);
    if (lost && !window.confirm(tr("На странице есть несохранённые правки. Уйти без них?"))) {
      e.preventDefault();
      bypassConfirmFor = null;
      return;
    }
    bypassConfirmFor = null;
    leaving = true;
    form.dataset.busy = "1";
    // Кнопки отключаются после того, как браузер собрал форму: иначе он не отправит
    // значение нажатой кнопки.
    setTimeout(() => {
      form.querySelectorAll("button").forEach((b) => { b.disabled = true; });
      if (submitter && submitter.tagName === "BUTTON") {
        submitter.dataset.label = submitter.textContent;
        submitter.textContent = tr("Подождите…");
      }
    }, 0);
  });
  window.addEventListener("beforeunload", (e) => {
    if (!leaving && dirty.size > 0) {
      e.preventDefault();
      e.returnValue = "";
    }
  });
  // Страница из кэша браузера после «Назад» - с теми же кнопками, что до отправки.
  window.addEventListener("pageshow", (e) => {
    if (!e.persisted) {
      return;
    }
    leaving = false;
    document.querySelectorAll("form[data-busy]").forEach((form) => {
      delete form.dataset.busy;
      form.querySelectorAll("button").forEach((b) => {
        b.disabled = false;
        if (b.dataset.label) {
          b.textContent = b.dataset.label;
          delete b.dataset.label;
        }
      });
    });
  });
}

// Черновик вкладки «Сопоставления»: правки копятся в браузере, «Сохранить всё» отправляет
// их одним запросом, «Отменить все правки» возвращает поля к последним сохранённым.
// Черновик живёт только в браузере и пропадает при перезагрузке страницы. При ошибке
// сохранения сервер показывает введённые значения, а базой для сравнения служит скрытый
// редактор последних сохранённых значений.
function bindDraftBar(dirty, markLeaving) {
  const editor = document.querySelector("#map-editor");
  const bar = document.querySelector("#map-draft");
  if (!editor || !bar) {
    return null;
  }
  const forms = Array.from(editor.querySelectorAll("form")).filter((form) =>
    form.parentElement && form.parentElement.matches("details.editor-section, section.field"));
  const chips = bar.querySelector("[data-draft-chips]");
  const countEl = bar.querySelector("[data-draft-count]");
  const isEnglish = (document.documentElement.lang || "ru").slice(0, 2).toLowerCase() === "en";
  const sectionForms = [tr("раздел"), tr("раздела"), tr("разделов")];
  const editForms = [tr("правка"), tr("правки"), tr("правок")];
  const sectionOf = (form) => form.closest("details.editor-section, section.field") || form.closest("section");
  const titleOf = (form) => {
    const section = sectionOf(form);
    const title = section && section.querySelector("[data-section-title]");
    const head = title || (section && section.querySelector("h3"));
    return head ? head.textContent.trim() : "";
  };
  const pluralRu = (n, forms) => {
    const d = n % 10;
    const h = n % 100;
    if (d === 1 && h !== 11) {
      return forms[0];
    }
    if (d >= 2 && d <= 4 && (h < 10 || h >= 20)) {
      return forms[1];
    }
    return forms[2];
  };
  const plural = (n, forms) => {
    if (isEnglish) {
      return n === 1 ? forms[0] : forms[1];
    }
    return pluralRu(n, forms);
  };
  const isCheck = (el) => el.type === "checkbox" || el.type === "radio";
  const stateOf = (el) => (isCheck(el) ? (el.checked ? "1" : "0") : el.value);
  const defaultState = (el) => (isCheck(el) ? "0" : "");
  const allControls = (form) => Array.from(form.querySelectorAll("input,select,textarea"))
    .filter((el) => el.name && el.name !== "csrf" && el.name !== "version");
  const trackedControls = (form) => allControls(form).filter((el) =>
    el.type !== "hidden" && !el.disabled && !el.name.startsWith("probe"));

  // Базовое состояние: скрытый редактор сохранённого (если сервер вернул черновик) или
  // поля страницы при открытии. Для добавленных строк и полей база - пустое значение.
  const savedTemplate = document.getElementById("map-draft-saved");
  const savedContent = savedTemplate ? savedTemplate.content : null;
  const savedStates = new Map();
  if (savedContent) {
    savedContent.querySelectorAll("input,select,textarea").forEach((el) => {
      if (el.name && el.name !== "csrf" && el.name !== "version" && !savedStates.has(el.name)) {
        savedStates.set(el.name, stateOf(el));
      }
    });
  }
  const initialStates = new Map();
  if (!savedContent) {
    forms.forEach((form) => allControls(form).forEach((el) => {
      if (!initialStates.has(el.name)) {
        initialStates.set(el.name, stateOf(el));
      }
    }));
  }
  const baseOf = (el) => {
    if (savedContent) {
      return savedStates.has(el.name) ? savedStates.get(el.name) : defaultState(el);
    }
    return initialStates.has(el.name) ? initialStates.get(el.name) : defaultState(el);
  };

  // Вариант выбора из input[list] живёт отдельным списком bindChoices; значение поля -
  // всегда исходный input.
  const wrapperOf = (input) => {
    const prev = input.previousElementSibling;
    if (!(prev && prev.tagName === "SELECT" && Array.from(prev.options).some((o) => o.value === "\u0000other"))) {
      return null;
    }
    return prev;
  };
  const syncWrapper = (input) => {
    const select = wrapperOf(input);
    if (!select) {
      return;
    }
    const v = input.value;
    const match = Array.from(select.options).find((o) => o.value === v);
    if (match) {
      select.value = match.value;
      input.hidden = true;
    } else {
      select.value = "\u0000other";
      input.hidden = false;
    }
  };
  const setControlValue = (el, value) => {
    if (isCheck(el)) {
      el.checked = el.type === "radio" ? el.value === value : value === "1" || value === el.value;
    } else if (el.tagName === "SELECT") {
      if (Array.from(el.options).some((o) => o.value === value)) {
        el.value = value;
      } else if (value === "" && Array.from(el.options).some((o) => o.value === "")) {
        el.value = "";
      } else {
        el.selectedIndex = -1;
      }
    } else {
      el.value = value;
    }
  };
  const resetControl = (el, base) => {
    if (isCheck(el)) {
      el.checked = base === "1";
    } else if (el.tagName === "SELECT") {
      if (Array.from(el.options).some((o) => o.value === base)) {
        el.value = base;
      } else if (base === "") {
        el.selectedIndex = Array.from(el.options).findIndex((o) => o.value === "") >= 0
          ? Array.from(el.options).findIndex((o) => o.value === "") : -1;
      } else {
        el.selectedIndex = -1;
      }
    } else {
      el.value = base;
    }
  };

  // Точный ввод ошибочного раздела: нечисловые значения и отмеченные «удалить» строки
  // сервер в черновике не разбирает, поэтому скрипт возвращает их в поля.
  let rawState = null;
  if (editor.dataset.draftState) {
    try {
      rawState = JSON.parse(editor.dataset.draftState);
    } catch (e) {
      rawState = null;
    }
  }
  if (rawState) {
    Object.entries(rawState).forEach(([section, fields]) => {
      const form = forms.find((f) => sectionOf(f) && sectionOf(f).id === section);
      if (!form || !fields) {
        return;
      }
      Object.entries(fields).forEach(([name, value]) => {
        Array.from(form.querySelectorAll("input,select,textarea")).forEach((el) => {
          if (el.name === name) {
            setControlValue(el, String(value));
          }
        });
      });
      form.querySelectorAll("input[list]").forEach(syncWrapper);
    });
  }

  const draft = new Set();
  const counts = new Map();
  const notes = new WeakMap();
  const surfaceOf = (el) => {
    if (el.type !== "hidden" && el.hidden) {
      const wrapper = wrapperOf(el);
      if (wrapper) {
        return wrapper;
      }
    }
    return el;
  };
  const noteHost = (surface) => {
    const td = surface.closest("td");
    if (td) {
      return td;
    }
    const legend = surface.closest("legend");
    if (legend) {
      return legend;
    }
    const label = surface.closest("label");
    if (label) {
      return label;
    }
    return surface.parentElement || surface;
  };
  const labelText = (el, value) => {
    if (isCheck(el)) {
      return value === "1" ? tr("да") : tr("нет");
    }
    if (value === "") {
      return tr("пусто");
    }
    const wrapper = wrapperOf(el);
    const select = el.tagName === "SELECT" ? el : wrapper;
    if (select) {
      const opt = Array.from(select.options).find((o) => o.value === value);
      if (opt) {
        return opt.textContent.trim();
      }
    }
    return value;
  };
  const clearMarks = (form) => {
    form.querySelectorAll(".draft-changed").forEach((el) => el.classList.remove("draft-changed"));
    allControls(form).forEach((el) => {
      const note = notes.get(el);
      if (note) {
        note.remove();
        notes.delete(el);
      }
    });
  };
  const markChanged = (el, base, actual) => {
    const surface = surfaceOf(el);
    surface.classList.add("draft-changed");
    let note = notes.get(el);
    if (!note) {
      note = document.createElement("span");
      note.className = "diff-note";
      noteHost(surface).append(note);
      notes.set(el, note);
    }
    note.textContent = trf("было: %s → стало: %s", labelText(el, base), labelText(el, actual));
  };
  // Шапка меняет высоту на узких экранах и при раскрытом меню: полоса садится под неё,
  // а переход к разделу оставляет запас до низа полосы.
  const header = document.querySelector("header");
  const fit = () => {
    const top = Math.ceil((header ? header.getBoundingClientRect().height : 0) + 4);
    bar.style.top = top + "px";
    const height = bar.hidden ? 0 : bar.getBoundingClientRect().height;
    editor.style.setProperty("--scroll-offset", Math.ceil(top + height + 10) + "px");
  };
  if (window.ResizeObserver) {
    const observer = new ResizeObserver(fit);
    if (header) {
      observer.observe(header);
    }
    observer.observe(bar);
  } else {
    window.addEventListener("resize", fit);
  }
  const updateBar = () => {
    bar.hidden = draft.size === 0;
    if (draft.size === 0) {
      countEl.textContent = "";
      chips.replaceChildren();
      fit();
      return;
    }
    let totalEdits = 0;
    forms.forEach((form) => {
      if (draft.has(form)) {
        totalEdits += counts.get(form) || 0;
      }
    });
    countEl.textContent = draft.size + " " + plural(draft.size, sectionForms) + ", " +
      totalEdits + " " + plural(totalEdits, editForms);
    chips.replaceChildren();
    forms.forEach((form) => {
      if (!draft.has(form)) {
        return;
      }
      const section = sectionOf(form);
      if (!section) {
        return;
      }
      const title = titleOf(form) || section.id;
      const chip = span("draft-chip", "");
      chip.dataset.draftChip = section.id;
      const link = document.createElement("a");
      link.href = "#" + section.id;
      link.className = "draft-chip-link";
      link.dataset.draftJump = "1";
      link.textContent = title;
      const badge = span("draft-badge", String(counts.get(form) || 0));
      link.append(" ", badge);
      const undo = document.createElement("button");
      undo.type = "button";
      undo.className = "ghost draft-chip-cancel";
      undo.dataset.draftCancelSection = "1";
      undo.textContent = tr("Отменить раздел");
      undo.setAttribute("aria-label", trf("Отменить правки раздела «%s»", title));
      chip.append(link, undo);
      chips.append(chip);
    });
    fit();
  };
  const setSectionEdits = (section, changed) => {
    const badge = section && section.querySelector("[data-section-edits]");
    if (!badge) {
      return;
    }
    if (changed > 0) {
      badge.textContent = changed + " " + plural(changed, editForms);
      badge.hidden = false;
    } else {
      badge.textContent = "";
      badge.hidden = true;
    }
  };
  const checkForm = (form) => {
    clearMarks(form);
    form.querySelectorAll(".test-result").forEach((node) => node.remove());
    let changed = 0;
    trackedControls(form).forEach((el) => {
      const base = baseOf(el);
      const actual = stateOf(el);
      if (base !== actual) {
        changed++;
        markChanged(el, base, actual);
      }
    });
    counts.set(form, changed);
    const section = sectionOf(form);
    setSectionEdits(section, changed);
    if (changed > 0) {
      draft.add(form);
      dirty.add(form);
      if (section) {
        section.classList.add("dirty");
      }
    } else {
      draft.delete(form);
      dirty.delete(form);
      if (section) {
        section.classList.remove("dirty");
      }
    }
    updateBar();
    syncMappingDraft();
    return changed;
  };
  const refreshDerived = (form) => {
    form.querySelectorAll("select").forEach((select) => {
      if (select.name) {
        select.dispatchEvent(new Event("change", { bubbles: true }));
      }
    });
    form.querySelectorAll("input,textarea").forEach((el) => {
      if (el.name && el.type !== "hidden" && el.type !== "checkbox" && el.type !== "radio") {
        el.dispatchEvent(new Event("input", { bubbles: true }));
      }
    });
  };
  const clearErrors = (form) => {
    const root = sectionOf(form) || form;
    root.querySelectorAll(".err").forEach((el) => el.remove());
  };
  const resetForm = (form) => {
    const section = sectionOf(form);
    if (section) {
      section.querySelectorAll("[data-draft-added]").forEach((node) => node.remove());
    }
    clearErrors(form);
    allControls(form).forEach((el) => resetControl(el, baseOf(el)));
    form.querySelectorAll("input[list]").forEach(syncWrapper);
    refreshDerived(form);
    checkForm(form);
  };
  const resetAll = () => {
    forms.forEach(resetForm);
    updateBar();
  };
  const saveAll = () => {
    if (draft.size === 0) {
      return;
    }
    const first = forms[0];
    const csrf = first && first.querySelector("input[name=csrf]");
    const version = first && first.querySelector("input[name=version]");
    const fd = new FormData();
    fd.append("sections", Array.from(draft, (form) => sectionOf(form).id).join(","));
    if (csrf) {
      fd.append("csrf", csrf.value);
    }
    if (version) {
      fd.append("version", version.value);
    }
    draft.forEach((form) => {
      for (const pair of new FormData(form).entries()) {
        if (pair[0] !== "csrf" && pair[0] !== "version" && !pair[0].startsWith("probe")) {
          fd.append(pair[0], pair[1]);
        }
      }
    });
    const bulk = document.createElement("form");
    bulk.method = "post";
    bulk.action = bar.dataset.bulkAction;
    for (const pair of fd.entries()) {
      const input = document.createElement("input");
      input.type = "hidden";
      input.name = pair[0];
      input.value = pair[1];
      bulk.appendChild(input);
    }
    document.body.appendChild(bulk);
    dirty.clear();
    draft.clear();
    markLeaving();
    bulk.submit();
  };
  const askSaveChoice = (form, done) => {
    const title = titleOf(form) || (sectionOf(form) && sectionOf(form).id) || "";
    const dialog = document.createElement("dialog");
    dialog.className = "save-choice";
    const head = document.createElement("h3");
    head.textContent = tr("В черновике есть правки других разделов");
    const text = document.createElement("p");
    text.textContent = trf("Сейчас сохранится только раздел «%s». Правки других разделов пропадут, если не сохранить их вместе с ним.", title);
    const actions = document.createElement("div");
    actions.className = "dialog-actions";
    const all = document.createElement("button");
    all.type = "button";
    all.className = "primary";
    all.textContent = tr("Сохранить всё");
    const only = document.createElement("button");
    only.type = "button";
    only.textContent = trf("Только раздел «%s»", title);
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "ghost";
    cancel.textContent = tr("Отмена");
    actions.append(all, only, cancel);
    dialog.append(head, text, actions);
    let answered = false;
    const finish = (choice) => {
      if (answered) {
        return;
      }
      answered = true;
      dialog.close();
      dialog.remove();
      done(choice);
    };
    all.addEventListener("click", () => finish("all"));
    only.addEventListener("click", () => finish("only"));
    cancel.addEventListener("click", () => finish(null));
    dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      finish(null);
    });
    document.body.append(dialog);
    dialog.showModal();
    cancel.focus();
  };

  chips.addEventListener("click", (e) => {
    const button = e.target.closest("[data-draft-cancel-section]");
    if (!button) {
      return;
    }
    const chip = button.closest(".draft-chip");
    const section = chip && chip.dataset.draftChip;
    const form = forms.find((f) => sectionOf(f) && sectionOf(f).id === section);
    if (form) {
      resetForm(form);
    }
  });
  forms.forEach((form) => {
    const edit = () => {
      clearErrors(form);
      checkForm(form);
    };
    form.addEventListener("input", edit);
    form.addEventListener("change", edit);
  });
  bar.querySelector("[data-draft-save]").addEventListener("click", () => {
    saveAll();
  });
  bar.querySelector("[data-draft-cancel]").addEventListener("click", () => {
    resetAll();
  });
  forms.forEach(checkForm);
  return {
    hasOther: (form) => Array.from(draft).some((f) => f !== form),
    saveAll,
    askSaveChoice,
    base: baseOf,
    state: stateOf,
  };
}

// mappingDraft - живой черновик вкладки «Сопоставления»: пометки сводки сверяются с его
// базой и текущими полями.
let mappingDraft = null;

// controlText - значение поля словами для пометки сводки: вариант списка или пусто.
function controlText(el) {
  if (el.type === "checkbox" || el.type === "radio") {
    return el.checked ? tr("да") : tr("нет");
  }
  if (el.tagName === "SELECT") {
    const opt = el.options[el.selectedIndex];
    return opt ? opt.textContent.trim() : el.value.trim();
  }
  const wrapper = el.previousElementSibling;
  if (wrapper && wrapper.tagName === "SELECT" && Array.from(wrapper.options).some((o) => o.value === "\u0000other")) {
    const opt = wrapper.options[wrapper.selectedIndex];
    if (opt && opt.value === el.value) {
      return opt.textContent.trim();
    }
  }
  const value = el.value.trim();
  return value || tr("пусто");
}

// controlLabel - подпись поля редактора: у поля формы из label, у ячейки таблицы из её
// заголовка столбца. Пусто - подписи нет, остаётся одно значение.
function controlLabel(el) {
  const label = el.closest("label");
  if (label) {
    const copy = label.cloneNode(true);
    copy.querySelectorAll("input, select, textarea, span").forEach((node) => node.remove());
    const words = copy.textContent.replace(/\s+/g, " ").trim();
    if (words) {
      return words;
    }
  }
  const row = el.closest("tr");
  const table = row && row.closest("table");
  const cell = el.closest("td");
  if (table && cell && table.rows[0] && table.rows[0] !== row) {
    const idx = Array.from(row.children).indexOf(cell);
    const head = table.rows[0].children[idx];
    if (head) {
      const words = head.textContent.trim();
      if (words) {
        return words;
      }
    }
  }
  return "";
}

// draftPhrase - изменение одного поля словами: «подпись: значение» или «ключ → режим».
function draftPhrase(el) {
  if (el.type === "checkbox" && el.name.endsWith(".empty")) {
    return el.checked ? tr("пусто") : tr("низкий");
  }
  const modeRow = el.name.match(/^m\.(\d+)\.v\.(\d+)$/);
  if (modeRow) {
    const row = el.closest("tr");
    const keyInput = row && row.querySelector('input[name="m.' + modeRow[1] + '.k.' + modeRow[2] + '"]');
    const key = keyInput && keyInput.value.trim();
    return key ? key + " → " + controlText(el) : controlText(el);
  }
  const label = controlLabel(el);
  const value = controlText(el);
  return label ? label + ": " + value : value;
}

function draftWillText(info, changed) {
  const deleted = changed.find((el) => el.type === "checkbox" && el.name.endsWith(".delete") && el.checked);
  if (deleted) {
    return tr("исключено");
  }
  const empty = changed.find((el) => el.type === "checkbox" && el.name.endsWith(".empty"));
  if (empty) {
    return empty.checked ? tr("пусто") : tr("низкий");
  }
  const result = info.root && info.root.querySelector("[data-result]");
  if (result && !result.closest("[hidden]")) {
    const text = result.textContent.trim();
    const arrow = text.lastIndexOf("→");
    if (arrow >= 0) {
      const value = text.slice(arrow + 1).trim();
      if (value) {
        return value;
      }
    }
  }
  return changed.map(draftPhrase).filter(Boolean).join(", ");
}

// Пометка «изменено в черновике: будет …» у строки сводки, которой касается правка полей
// редактора. Правки черновика видны здесь до сохранения, а после обновления по потоку
// состояния пометки собираются заново.
function syncMappingDraft() {
  const tbody = document.getElementById("mappings");
  if (!tbody || !mappingDraft) {
    return;
  }
  const base = mappingDraft.base;
  const state = mappingDraft.state;
  tbody.querySelectorAll("tr[data-section]").forEach((row) => {
    row.querySelectorAll(".draft-will").forEach((note) => note.remove());
    row.classList.remove("draft-row");
    const section = row.dataset.section || "";
    const target = row.dataset.target || "";
    if (!target) {
      return;
    }
    const info = mappingTarget(section, target, base);
    if (!info) {
      return;
    }
    const changed = info.controls.filter((el) => {
      if (!el.name || el.name === "csrf" || el.name === "version" || el.name.startsWith("probe")) {
        return false;
      }
      if (el.type === "hidden" || el.disabled) {
        return false;
      }
      return state(el) !== base(el);
    });
    if (!changed.length) {
      return;
    }
    const will = draftWillText(info, changed);
    if (!will) {
      return;
    }
    row.classList.add("draft-row");
    const cell = row.cells[4];
    if (!cell) {
      return;
    }
    const note = document.createElement("span");
    note.className = "draft-will";
    note.textContent = trf("изменено в черновике: будет %s", will);
    cell.append(note);
  });
}

document.querySelectorAll("select[name=source]").forEach(bindSources);
document.querySelectorAll("[data-when]").forEach(bindWhen);
document.querySelectorAll("select[data-fill-name]").forEach(bindName);
document.querySelectorAll("input[data-slug]").forEach(bindSlug);
bindEditorAccordion();
document.querySelectorAll("nav[data-tabs]").forEach(bindTabs);
const here = target();
reveal(here);
placeFlash(here);
prefill(here);
window.addEventListener("hashchange", () => reveal(target()));
document.querySelectorAll("input[list]").forEach(bindChoices);
document.querySelectorAll("[data-hint]").forEach(bindHint);
document.querySelectorAll("form[data-names]").forEach(bindNames);
document.querySelectorAll("form[data-confirm-power]").forEach(bindPowerConfirm);
document.querySelectorAll("form[data-confirm-copy]").forEach(bindCopyConfirm);
document.querySelectorAll("form[data-confirm-move]").forEach(bindMoveConfirm);
document.querySelectorAll(".tile-foot form").forEach(bindSwitch);
document.querySelectorAll("[data-quick-open]").forEach(bindQuickPanel);
document.querySelectorAll("form[data-room-off]").forEach(bindRoomOff);
document.querySelectorAll("[data-device-filter]").forEach((input) => input.addEventListener("input", filterDevices));
filterDevices();
document.querySelectorAll("[data-mapping-search]").forEach((input) => input.addEventListener("input", filterMappings));
document.querySelectorAll("[data-mapping-section]").forEach((select) => select.addEventListener("change", filterMappings));
document.querySelectorAll("[data-mapping-reset]").forEach((button) => button.addEventListener("click", () => {
  const search = document.querySelector("[data-mapping-search]");
  const section = document.querySelector("[data-mapping-section]");
  if (search) {
    search.value = "";
  }
  if (section) {
    section.value = "";
  }
  filterMappings();
  if (search) {
    search.focus();
  }
}));
filterMappings();
bindMappingJump();
document.querySelectorAll("[data-result]").forEach(bindResult);
document.querySelectorAll(".wrap > table").forEach(bindCards);
document.querySelectorAll("[data-copy]").forEach(bindCopy);
document.querySelectorAll("[data-generate]").forEach(bindGenerate);
bindForms();
if (here && !here.classList.contains("tab")) {
  here.scrollIntoView();
}
document.querySelectorAll("select[data-theme-select]").forEach(bindTheme);
document.querySelectorAll("select[data-lang-select]").forEach(bindLang);
// bindMqtt обновляет страницу брокера из потока без перезагрузки.
function bindMqtt(el) {
  const source = new EventSource(el.dataset.mqttStream);
  bindStream(source);
  source.addEventListener("mqtt", (e) => {
    const s = JSON.parse(e.data);
    fill(document.getElementById("mqtt-clients"), s.clients, tr("Клиентов нет."), 5, (row, c) => {
      cell(row, c.id, true);
      cell(row, c.remote);
      cell(row, c.user);
      cell(row, c.version);
      cell(row, c.since);
    });
    fill(document.getElementById("mqtt-failures"), s.failures, tr("Неудачных входов нет."), 3, (row, f) => {
      cell(row, f.time);
      cell(row, f.remote);
      cell(row, f.user);
    });
    fill(document.getElementById("mqtt-journal"), s.journal, tr("Сообщений пока не было."), 6, (row, j) => {
      cell(row, j.time);
      cell(row, j.dir);
      cell(row, j.client, true);
      cell(row, j.topic, true);
      cell(row, j.payload);
      cell(row, j.flags).className = "muted";
    });
    fill(document.getElementById("mqtt-values"), s.values, tr("Значений пока нет."), 5, (row, v) => {
      cell(row, v.topic, true);
      cell(row, v.payload);
      cell(row, v.client, true);
      cell(row, v.time);
      cell(row, v.flags).className = "muted";
    });
    document.getElementById("mqtt-saved").textContent = s.saved;
    document.getElementById("mqtt-unsaved").textContent = s.unsaved;
  });
}

if (window.EventSource) {
  document.querySelectorAll("[data-mqtt-stream]").forEach(bindMqtt);
  document.querySelectorAll("[data-stream]").forEach((el) => {
    if (el.id === "list") {
      bindDevices(el);
    } else {
      bindLive(el);
    }
  });
}

// Предложения сопоставлений профиля из данных прибора: сервер находит пары по описанию,
// карточка показывает цель словами, выбранные пары переносятся в черновик формы.
(function () {
  const btn = document.getElementById("suggest-btn");
  const editor = document.getElementById("map-editor");
  const card = document.getElementById("suggest");
  if (!btn || !editor || !card) {
    return;
  }
  const groups = document.getElementById("suggest-groups");
  const empty = document.getElementById("suggest-empty");
  const summary = document.getElementById("suggest-summary");
  const countEl = card.querySelector("[data-suggest-count]");
  const forecastEl = card.querySelector("[data-suggest-forecast]");
  const accept = document.getElementById("suggest-accept");
  const rejectAll = document.getElementById("suggest-reject-all");
  const closeBtn = document.getElementById("suggest-close");
  const statusEl = document.getElementById("suggest-status");
  const pathParts = location.pathname.split("/");
  const deviceID = decodeURIComponent(pathParts[2] || "");
  const isEnglish = (document.documentElement.lang || "ru").slice(0, 2).toLowerCase() === "en";
  const sectionNames = {
    on_off: tr("Что делает «включи»"),
    default_program: tr("Программа по умолчанию"),
    modes: tr("Режимы"),
    ranges: tr("Числовые параметры"),
    toggles: tr("Переключатели"),
    color: tr("Цвет"),
    properties: tr("Свойства"),
    events: tr("События прибора"),
  };
  const sectionOrder = Object.keys(sectionNames);
  const forecastForms = {
    on_off: [tr("включение"), tr("включения"), tr("включений")],
    default_program: [tr("программа по умолчанию"), tr("программы по умолчанию"), tr("программ по умолчанию")],
    modes: [tr("режим"), tr("режима"), tr("режимов")],
    ranges: [tr("число"), tr("числа"), tr("чисел")],
    toggles: [tr("переключатель"), tr("переключателя"), tr("переключателей")],
    color: [tr("поле цвета"), tr("поля цвета"), tr("полей цвета")],
    properties: [tr("свойство"), tr("свойства"), tr("свойств")],
    events: [tr("событие"), tr("события"), tr("событий")],
  };
  let suggestions = [];
  let serverEmpty = false;
  let templates = {};

  function setStatus(text, error) {
    statusEl.textContent = text;
    statusEl.classList.toggle("err", Boolean(error));
    statusEl.classList.toggle("muted", !error);
  }

  function clearStatus() {
    setStatus("", false);
  }

  function pluralRu(n, forms) {
    const d = n % 10;
    const h = n % 100;
    if (d === 1 && h !== 11) {
      return forms[0];
    }
    if (d >= 2 && d <= 4 && (h < 10 || h >= 20)) {
      return forms[1];
    }
    return forms[2];
  }

  function pluralText(n, forms) {
    if (isEnglish) {
      return n === 1 ? forms[0] : forms[1];
    }
    return pluralRu(n, forms);
  }

  function targetText(s) {
    if (s.target) {
      return s.target;
    }
    if (s.value && sectionNames[s.section]) {
      return sectionNames[s.section] + ": " + s.value;
    }
    return s.value || s.name || "";
  }

  function updateSummary() {
    const selectable = suggestions.filter((s) => !s.configured);
    const selected = selectable.filter((s) => s._selected);
    countEl.textContent = trf("Выбрано: %s из %s", selected.length, selectable.length);
    accept.disabled = selected.length === 0;
    if (selected.length === 0) {
      forecastEl.textContent = "";
      return;
    }
    const counts = {};
    selected.forEach((s) => {
      counts[s.section] = (counts[s.section] || 0) + 1;
    });
    const keys = Object.keys(counts).sort((a, b) => {
      const ia = sectionOrder.indexOf(a);
      const ib = sectionOrder.indexOf(b);
      return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib) || a.localeCompare(b);
    });
    const parts = keys.map((sec) => {
      const forms = forecastForms[sec] || [sec, sec, sec];
      return counts[sec] + " " + pluralText(counts[sec], forms);
    });
    forecastEl.textContent = trf("Добавится: %s", parts.join(", "));
  }

  function suggestionRow(s) {
    const row = document.createElement("div");
    row.className = "item";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = Boolean(s._selected) && !s.configured;
    cb.disabled = Boolean(s.configured);
    cb.setAttribute("aria-label", trf("Выбрать предложение: %s", s.name));
    cb.addEventListener("change", () => {
      s._selected = cb.checked;
      updateSummary();
    });
    row.append(cb);
    const from = document.createElement("span");
    from.className = "from";
    const code = document.createElement("code");
    code.textContent = s.name;
    from.append(code);
    if (s.match) {
      const source = s.match === "exact" ? tr("точное имя") : tr("по ключевому слову");
      from.append(" ", span("chip", source));
    }
    row.append(from);
    const arrow = document.createElement("span");
    arrow.className = "suggest-arrow";
    arrow.setAttribute("aria-hidden", "true");
    arrow.textContent = "→";
    row.append(arrow);
    const to = document.createElement("span");
    to.className = "to";
    to.textContent = targetText(s);
    row.append(to);
    if (s.configured) {
      row.append(" ", span("chip run", tr("уже настроено")));
    }
    const reject = document.createElement("button");
    reject.type = "button";
    reject.className = "ghost suggest-reject";
    reject.textContent = tr("Отклонить");
    reject.setAttribute("aria-label", trf("Отклонить предложение: %s", s.name));
    reject.addEventListener("click", () => {
      suggestions = suggestions.filter((x) => x !== s);
      clearStatus();
      render();
    });
    row.append(reject);
    if (s._error) {
      const note = document.createElement("span");
      note.className = "conflict-warning suggest-note";
      note.setAttribute("role", "note");
      note.textContent = s._error;
      row.append(note);
    }
    return row;
  }

  function render() {
    groups.replaceChildren();
    if (serverEmpty) {
      empty.hidden = false;
      groups.hidden = true;
      summary.hidden = true;
      accept.hidden = true;
      rejectAll.hidden = true;
      closeBtn.hidden = false;
      updateSummary();
      return;
    }
    empty.hidden = true;
    closeBtn.hidden = false;
    if (suggestions.length === 0) {
      groups.hidden = true;
      summary.hidden = true;
      accept.hidden = true;
      rejectAll.hidden = true;
      updateSummary();
      return;
    }
    groups.hidden = false;
    summary.hidden = false;
    accept.hidden = false;
    rejectAll.hidden = false;
    const bySection = new Map();
    suggestions.forEach((s) => {
      const sec = sectionNames[s.section] ? s.section : "";
      if (!bySection.has(sec)) {
        bySection.set(sec, []);
      }
      bySection.get(sec).push(s);
    });
    const ordered = sectionOrder.filter((sec) => bySection.has(sec));
    const rest = Array.from(bySection.keys()).filter((sec) => !sectionOrder.includes(sec));
    ordered.concat(rest).forEach((sec) => {
      const items = bySection.get(sec);
      const details = document.createElement("details");
      details.className = "suggest-group";
      details.open = true;
      const head = document.createElement("summary");
      head.append(span("count", String(items.length)), document.createTextNode(" "), document.createTextNode(sectionNames[sec] || sec));
      details.append(head);
      items.forEach((s) => details.append(suggestionRow(s)));
      groups.append(details);
    });
    updateSummary();
  }

  function wrapped(input) {
    const prev = input.previousElementSibling;
    return Boolean(prev && prev.tagName === "SELECT" && Array.from(prev.options).some((o) => o.value === "\u0000other"));
  }

  function fire(el) {
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function setSelect(select, value) {
    if (!select) {
      return;
    }
    const v = value == null ? "" : String(value);
    if (!Array.from(select.options).some((o) => o.value === v)) {
      const opt = document.createElement("option");
      opt.value = v;
      opt.textContent = v;
      select.append(opt);
    }
    select.value = v;
    fire(select);
  }

  function setFieldValue(el, value) {
    if (!el) {
      return;
    }
    const v = value == null ? "" : String(value);
    if (wrapped(el)) {
      const choice = el.previousElementSibling;
      const opt = Array.from(choice.options).find((o) => o.value === v);
      if (opt) {
        choice.value = v;
        el.hidden = true;
      } else {
        choice.value = "\u0000other";
        el.hidden = false;
      }
    }
    el.value = v;
    fire(el);
  }

  function setChecked(el, value) {
    if (!el) {
      return;
    }
    el.checked = Boolean(value);
    fire(el);
  }

  function findField(scope, name) {
    return Array.from(scope.querySelectorAll("input, select, textarea")).find((el) => el.name === name) || null;
  }

  function rowField(row, re) {
    return Array.from(row.querySelectorAll("input, select")).find((el) => re.test(el.name)) || null;
  }

  function formFor(section) {
    const el = editor.querySelector('details.editor-section[id="' + section + '"], section[id="' + section + '"]');
    return el ? el.querySelector("form") : null;
  }

  function groupIndex(node, prefix) {
    for (const el of node.querySelectorAll("[name]")) {
      const m = el.name.match(new RegExp("^" + prefix + "\\.(\\d+)\\."));
      if (m) {
        return Number(m[1]);
      }
    }
    return 0;
  }

  function nextGroupIndex(scope, prefix) {
    let max = -1;
    scope.querySelectorAll("[name]").forEach((el) => {
      const m = el.name.match(new RegExp("^" + prefix + "\\.(\\d+)(?:\\.|$)"));
      if (m) {
        max = Math.max(max, Number(m[1]));
      }
    });
    return max + 1;
  }

  function nextRowIndex(scope, namePrefix) {
    let max = -1;
    scope.querySelectorAll("[name]").forEach((el) => {
      if (!el.name.startsWith(namePrefix)) {
        return;
      }
      const rest = el.name.slice(namePrefix.length);
      const dot = rest.indexOf(".");
      const n = Number(dot < 0 ? rest : rest.slice(0, dot));
      if (Number.isInteger(n) && n > max) {
        max = n;
      }
    });
    return max + 1;
  }

  function renamePrefix(clone, prefix, oldIdx, newIdx) {
    if (oldIdx === newIdx) {
      return;
    }
    const from = prefix + "." + oldIdx;
    const to = prefix + "." + newIdx;
    clone.querySelectorAll("[name]").forEach((el) => {
      if (el.name === from || el.name.startsWith(from + ".")) {
        el.name = to + el.name.slice(from.length);
      }
    });
  }

  function renameProperty(clone, oldIdx, newIdx) {
    if (oldIdx === newIdx) {
      return;
    }
    const from = "p." + oldIdx + ".";
    const to = "p." + newIdx + ".";
    clone.querySelectorAll("[name]").forEach((el) => {
      if (el.name.startsWith(from)) {
        el.name = to + el.name.slice(from.length);
      }
    });
    clone.querySelectorAll("[data-when]").forEach((el) => {
      el.setAttribute("data-when", el.getAttribute("data-when").split(from).join(to));
    });
    clone.querySelectorAll("[id]").forEach((el) => {
      if (el.id === "dl-ev-" + oldIdx) {
        el.id = "dl-ev-" + newIdx;
      }
    });
    clone.querySelectorAll("[list]").forEach((el) => {
      if (el.getAttribute("list") === "dl-ev-" + oldIdx) {
        el.setAttribute("list", "dl-ev-" + newIdx);
      }
    });
  }

  function renamePropertyRow(clone, oldProp, newProp, newRow) {
    clone.querySelectorAll("[name]").forEach((el) => {
      const m = el.name.match(/^p\.(\d+)\.([kv])\.(\d+)$/);
      if (m) {
        el.name = "p." + newProp + "." + m[2] + "." + newRow;
      }
    });
    clone.querySelectorAll("[list]").forEach((el) => {
      if (el.getAttribute("list") === "dl-ev-" + oldProp) {
        el.setAttribute("list", "dl-ev-" + newProp);
      }
    });
  }

  function wire(scope) {
    scope.querySelectorAll("input[list]").forEach((input) => {
      if (!wrapped(input) && !input.closest("[data-sources]")) {
        bindChoices(input);
      }
    });
    scope.querySelectorAll("[data-when]").forEach((el) => bindWhen(el));
    scope.querySelectorAll("[data-hint]").forEach((el) => bindHint(el));
    scope.querySelectorAll("[data-result]").forEach((el) => bindResult(el));
    scope.querySelectorAll(".wrap > table").forEach((table) => bindCards(table));
  }

  function modeGroup(form, instance) {
    return Array.from(form.querySelectorAll("tbody[data-mode]")).find((group) => {
      const sel = Array.from(group.querySelectorAll("select")).find((s) => /^m\.\d+\.instance$/.test(s.name));
      return sel && sel.value === instance;
    }) || null;
  }

  function modeIndex(group) {
    for (const sel of group.querySelectorAll("select")) {
      const m = sel.name.match(/^m\.(\d+)\.instance$/);
      if (m) {
        return Number(m[1]);
      }
    }
    return 0;
  }

  function modeSource(group) {
    const input = Array.from(group.querySelectorAll('input[type="hidden"]')).find((i) => /^m\.\d+\.source$/.test(i.name));
    return input ? input.value : "programs";
  }

  function createModeGroup(form, idx, s, targetSource) {
    const table = form.querySelector("table.modes-table") || form.querySelector("table");
    if (!table) {
      return null;
    }
    const group = document.createElement("tbody");
    group.dataset.mode = String(idx);
    group.dataset.draftAdded = "1";
    const head = document.createElement("tr");
    head.className = "mode-head";
    const th = document.createElement("th");
    th.colSpan = 3;
    th.append(span("mode-title", tr("Режим Алисы")), " ");
    const instSel = document.createElement("select");
    instSel.name = "m." + idx + ".instance";
    const newInst = form.querySelector('select[name="m.new.instance"]');
    if (newInst) {
      Array.from(newInst.options).forEach((o) => {
        if (o.value !== "") {
          instSel.append(o.cloneNode(true));
        }
      });
    }
    const sourceLabel = targetSource === "programs" ? tr("программы прибора") : trf("значения %s", targetSource);
    th.append(instSel, " ", span("muted", sourceLabel), " ");
    const source = document.createElement("input");
    source.type = "hidden";
    source.name = "m." + idx + ".source";
    source.value = targetSource;
    const del = document.createElement("label");
    del.className = "inline";
    const delCb = document.createElement("input");
    delCb.type = "checkbox";
    delCb.name = "m." + idx + ".delete";
    delCb.value = "1";
    delCb.setAttribute("aria-label", tr("Удалить режим"));
    del.append(delCb, " " + tr("удалить режим"));
    th.append(source, del);
    head.append(th);
    group.append(head);
    table.append(group);
    wire(group);
    setSelect(instSel, s.instance);
    return group;
  }

  function addModeRow(group, form, idx, s, targetSource) {
    const j = nextRowIndex(group, "m." + idx + ".k.");
    const row = document.createElement("tr");
    row.dataset.draftAdded = "1";
    const td1 = document.createElement("td");
    const input = document.createElement("input");
    input.name = "m." + idx + ".k." + j;
    input.setAttribute("list", document.querySelector("#dl-mode-" + idx) ? "dl-mode-" + idx : "dl-mode-keys");
    input.dataset.map = "";
    td1.append(input);
    const td2 = document.createElement("td");
    const select = document.createElement("select");
    select.name = "m." + idx + ".v." + j;
    const sample = form.querySelector('select[name="m.new.v"]') ||
      group.querySelector('select[name^="m.' + idx + '.v."]');
    if (sample) {
      Array.from(sample.options).forEach((o) => select.append(o.cloneNode(true)));
    }
    td2.append(select);
    const td3 = document.createElement("td");
    const del = document.createElement("label");
    del.className = "inline";
    const delCb = document.createElement("input");
    delCb.type = "checkbox";
    delCb.name = "m." + idx + ".k." + j + ".delete";
    delCb.value = "1";
    delCb.setAttribute("aria-label", tr("Удалить сопоставление"));
    del.append(delCb, " " + tr("удалить"));
    td3.append(del);
    row.append(td1, td2, td3);
    group.append(row);
    bindCards(group.closest("table"));
    bindChoices(input);
    setSelect(select, s.value);
    setFieldValue(input, s.name);
  }

  function applyMode(s, form) {
    const targetSource = s.option || "programs";
    let group = modeGroup(form, s.instance);
    if (group) {
      if (modeSource(group) !== targetSource) {
        return trf("Режим Алисы «%s» уже настроен с другим источником значений.", s.instance);
      }
    } else {
      const idx = nextGroupIndex(form, "m");
      group = createModeGroup(form, idx, s, targetSource);
      if (!group) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
    }
    const idx = modeIndex(group);
    const groupDelete = Array.from(group.querySelectorAll('input[type="checkbox"]')).find((el) => el.name === "m." + idx + ".delete");
    if (groupDelete) {
      setChecked(groupDelete, false);
    }
    const keyRe = new RegExp("^m\\." + idx + "\\.k\\.(\\d+)$");
    const rows = Array.from(group.querySelectorAll("tr")).filter((tr) => !tr.classList.contains("mode-head"));
    for (const tr of rows) {
      const input = Array.from(tr.querySelectorAll("input")).find((i) => keyRe.test(i.name));
      if (input && input.value === s.name) {
        const del = tr.querySelector('input[type="checkbox"][name$=".delete"]');
        if (del) {
          setChecked(del, false);
        }
        const v = Array.from(tr.querySelectorAll("select")).find((el) => new RegExp("^m\\." + idx + "\\.v\\.").test(el.name));
        if (v) {
          setSelect(v, s.value);
        }
        return null;
      }
    }
    for (const tr of rows) {
      const del = tr.querySelector('input[type="checkbox"][name$=".delete"]');
      if (del && del.checked) {
        continue;
      }
      const input = Array.from(tr.querySelectorAll("input")).find((i) => keyRe.test(i.name));
      if (input && input.value === "") {
        const v = Array.from(tr.querySelectorAll("select")).find((el) => new RegExp("^m\\." + idx + "\\.v\\.").test(el.name));
        setFieldValue(input, s.name);
        if (v) {
          setSelect(v, s.value);
        }
        return null;
      }
    }
    addModeRow(group, form, idx, s, targetSource);
    return null;
  }

  function fillRangeRow(row, s) {
    const inst = rowField(row, /^r\.\d+\.instance$/);
    if (inst) {
      setSelect(inst, s.instance);
    }
    setFieldValue(rowField(row, /^r\.\d+\.option$/), s.name);
    const unit = rowField(row, /^r\.\d+\.unit$/);
    if (unit) {
      setSelect(unit, s.unit || "");
    }
    [["min", s.min], ["max", s.max], ["precision", s.precision]].forEach(([suffix, value]) => {
      if (value == null) {
        return;
      }
      const input = rowField(row, new RegExp("^r\\.\\d+\\." + suffix + "$"));
      if (input) {
        setFieldValue(input, String(value));
      }
    });
    return null;
  }

  function applyRange(s, form) {
    const rows = Array.from(form.querySelectorAll("tr")).filter((tr) => rowField(tr, /^r\.\d+\.option$/));
    for (const tr of rows) {
      const opt = rowField(tr, /^r\.\d+\.option$/);
      if (opt.value !== s.name) {
        continue;
      }
      const del = tr.querySelector('input[type="checkbox"][name$=".delete"]');
      if (del && del.checked) {
        continue;
      }
      const inst = rowField(tr, /^r\.\d+\.instance$/);
      if (inst && inst.value && inst.value !== s.instance) {
        return trf("Параметр «%s» уже привязан к другому числу Алисы.", s.name);
      }
      return fillRangeRow(tr, s);
    }
    let row = rows.find((tr) => {
      const opt = rowField(tr, /^r\.\d+\.option$/);
      return opt.value === "" && !tr.querySelector('input[type="checkbox"][name$=".delete"]');
    }) || null;
    if (!row) {
      if (!templates.range) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      const next = nextGroupIndex(form, "r");
      const clone = templates.range.node.cloneNode(true);
      clone.dataset.draftAdded = "1";
      renamePrefix(clone, "r", templates.range.index, next);
      const table = form.querySelector("table");
      (table.tBodies[0] || table).append(clone);
      wire(clone);
      row = clone;
    }
    return fillRangeRow(row, s);
  }

  function fillToggleRow(row, s) {
    const inst = rowField(row, /^t\.\d+\.instance$/);
    if (inst) {
      setSelect(inst, s.instance);
    }
    const setting = rowField(row, /^t\.\d+\.setting$/);
    if (setting) {
      setFieldValue(setting, s.pause ? "" : s.name);
    }
    const on = rowField(row, /^t\.\d+\.on$/);
    if (on) {
      setFieldValue(on, s.on || "");
    }
    const off = rowField(row, /^t\.\d+\.off$/);
    if (off) {
      setFieldValue(off, s.off || "");
    }
    return null;
  }

  function applyToggle(s, form) {
    const rows = Array.from(form.querySelectorAll("tr")).filter((tr) => rowField(tr, /^t\.\d+\.setting$/));
    for (const tr of rows) {
      const del = tr.querySelector('input[type="checkbox"][name$=".delete"]');
      if (del && del.checked) {
        continue;
      }
      const setting = rowField(tr, /^t\.\d+\.setting$/);
      const inst = rowField(tr, /^t\.\d+\.instance$/);
      if (s.pause) {
        if (inst && inst.value === "pause" && setting.value === "") {
          return fillToggleRow(tr, s);
        }
      } else if (setting.value === s.name) {
        if (inst && inst.value && inst.value !== s.instance) {
          return trf("Настройка «%s» уже привязана к другому переключателю.", s.name);
        }
        return fillToggleRow(tr, s);
      }
    }
    let row = rows.find((tr) => {
      if (tr.querySelector('input[type="checkbox"][name$=".delete"]')) {
        return false;
      }
      const setting = rowField(tr, /^t\.\d+\.setting$/);
      const inst = rowField(tr, /^t\.\d+\.instance$/);
      return setting.value === "" && inst.value === "";
    }) || null;
    if (!row) {
      if (!templates.toggle) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      const next = nextGroupIndex(form, "t");
      const clone = templates.toggle.node.cloneNode(true);
      clone.dataset.draftAdded = "1";
      renamePrefix(clone, "t", templates.toggle.index, next);
      const table = form.querySelector("table");
      (table.tBodies[0] || table).append(clone);
      wire(clone);
      row = clone;
    }
    return fillToggleRow(row, s);
  }

  function applyColor(s, form) {
    const input = findField(form, s.field);
    if (!input) {
      return tr("В разделе «Цвет» нет нужного поля.");
    }
    setFieldValue(input, s.name);
    return null;
  }

  function applyDefaultProgram(s, form) {
    const select = form.querySelector('select[name="default_program"]');
    if (!select) {
      return tr("Не удалось перенести предложение в форму редактора.");
    }
    setSelect(select, s.name);
    return null;
  }

  function applyOnOff(s, form) {
    const select = form.querySelector('select[name="on_off"]');
    if (!select) {
      return tr("Не удалось перенести предложение в форму редактора.");
    }
    if (select.value && select.value !== "none" && select.value !== s.value) {
      return tr("В редакторе уже выбрано другое действие «включи». Измените его или отклоните предложение.");
    }
    const setting = s.value === "power" ? findField(form, "power_setting") : null;
    if (s.value === "power" && !setting) {
      return tr("В форме нет полей питания через свойство прибора.");
    }
    setSelect(select, s.value);
    const clearPower = () => {
      ["power_setting", "power_on", "power_off", "power_state", "power_idle", "power_allowed"].forEach((name) => {
        const el = findField(form, name);
        if (el) {
          setFieldValue(el, "");
        }
      });
    };
    if (s.value !== "power") {
      clearPower();
      return null;
    }
    setFieldValue(setting, s.name);
    if (s.power) {
      setFieldValue(findField(form, "power_on"), s.power.on || "");
      setFieldValue(findField(form, "power_off"), s.power.off || "");
      setFieldValue(findField(form, "power_state"), s.power.state || "");
      setFieldValue(findField(form, "power_idle"), Array.isArray(s.power.idle) ? s.power.idle.join(", ") : "");
      setFieldValue(findField(form, "power_allowed"), s.power.allowed || "");
    }
    return null;
  }

  function fillEventProperty(fs, idx, values) {
    const table = fs.querySelector("table");
    if (!table) {
      return null;
    }
    const tbody = table.tBodies[0] || table;
    const kRe = new RegExp("^p\\." + idx + "\\.k\\.(\\d+)$");
    const vRe = new RegExp("^p\\." + idx + "\\.v\\.(\\d+)$");
    const keys = Object.keys(values).sort();
    for (const key of keys) {
      let row = Array.from(tbody.querySelectorAll("tr")).find((tr) => {
        const k = rowField(tr, kRe);
        return k && k.value === "";
      }) || null;
      if (!row) {
        if (!templates.propertyRow) {
          return tr("Не удалось перенести предложение в форму редактора.");
        }
        const newRow = nextRowIndex(fs, "p." + idx + ".k.");
        const clone = templates.propertyRow.node.cloneNode(true);
        clone.dataset.draftAdded = "1";
        renamePropertyRow(clone, templates.propertyRow.prop, idx, newRow);
        tbody.append(clone);
        wire(clone);
        row = clone;
      }
      setFieldValue(rowField(row, kRe), key);
      setFieldValue(rowField(row, vRe), values[key]);
    }
    return null;
  }

  function applyProperty(s, form) {
    const sets = Array.from(form.querySelectorAll("fieldset"));
    for (const fs of sets) {
      const status = fs.querySelector('input[name^="p."][name$=".status"]');
      if (status && status.value.trim() === s.name) {
        return trf("Состояние «%s» уже используется другим свойством.", s.name);
      }
    }
    let fs = sets.find((f) => {
      const kind = f.querySelector('select[name^="p."][name$=".kind"]');
      return kind && kind.value === "";
    }) || null;
    if (!fs) {
      if (!templates.property) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      const idx = nextGroupIndex(form, "p");
      const clone = templates.property.node.cloneNode(true);
      clone.dataset.draftAdded = "1";
      renameProperty(clone, templates.property.index, idx);
      const anchor = form.lastElementChild && form.lastElementChild.tagName === "P" ? form.lastElementChild : null;
      form.insertBefore(clone, anchor);
      wire(clone);
      fs = clone;
    }
    const idx = groupIndex(fs, "p");
    const kind = fs.querySelector('select[name^="p."][name$=".kind"]');
    const known = s.property_type + "/" + s.instance;
    const custom = s.property_type + "/*";
    const desired = Array.from(kind.options).some((o) => o.value === known) ? known : custom;
    setSelect(kind, desired);
    if (desired === custom) {
      setFieldValue(fs.querySelector('input[name^="p."][name$=".instance"]'), s.instance);
    }
    setFieldValue(fs.querySelector('input[name^="p."][name$=".status"]'), s.name);
    if (s.property_type === "event") {
      return fillEventProperty(fs, idx, s.values || {});
    }
    setFieldValue(fs.querySelector('input[name^="p."][name$=".unit"]'), s.unit || "");
    const convert = fs.querySelector('select[name^="p."][name$=".convert"]');
    const hasScale = s.scale != null || s.offset != null;
    setSelect(convert, hasScale ? "custom" : (s.convert || ""));
    const setNum = (suffix, value) => {
      if (value == null) {
        return;
      }
      const input = fs.querySelector('input[name="p.' + idx + '.' + suffix + '"]');
      setFieldValue(input, String(value));
    };
    if (hasScale) {
      setNum("scale", s.scale);
      setNum("offset", s.offset);
    }
    if (s.convert === "weight_to_percent") {
      setNum("volume", s.volume);
    }
    setNum("min", s.min);
    setNum("max", s.max);
    return null;
  }

  function levelInput(row, prefix) {
    const re = new RegExp("^" + prefix + "\\.[0-9]+$");
    return Array.from(row.querySelectorAll("input")).find((i) => re.test(i.name)) || null;
  }

  function levelEmpty(row, prefix) {
    const re = new RegExp("^" + prefix + "\\.[0-9]+\\.empty$");
    return Array.from(row.querySelectorAll('input[type="checkbox"]')).find((i) => re.test(i.name)) || null;
  }

  function applyLevel(s, form, prefix) {
    const rows = Array.from(form.querySelectorAll(".level-row")).filter((row) => levelInput(row, prefix));
    for (const row of rows) {
      const input = levelInput(row, prefix);
      if (input && input.value === s.name) {
        setChecked(levelEmpty(row, prefix), s.value === "empty");
        return null;
      }
    }
    let row = rows.find((r) => {
      const input = levelInput(r, prefix);
      return input && input.value === "";
    }) || null;
    if (!row) {
      const tpl = prefix === "f" ? templates.food : templates.water;
      if (!tpl) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      const next = nextGroupIndex(form, prefix);
      const clone = tpl.node.cloneNode(true);
      clone.dataset.draftAdded = "1";
      renamePrefix(clone, prefix, tpl.index, next);
      const last = rows.length ? rows[rows.length - 1] : null;
      if (!last) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      last.after(clone);
      wire(clone);
      row = clone;
    }
    setFieldValue(levelInput(row, prefix), s.name);
    setChecked(levelEmpty(row, prefix), s.value === "empty");
    return null;
  }

  function applyEvents(s, form) {
    if (s.field === "food" || s.field === "water") {
      return applyLevel(s, form, s.field === "food" ? "f" : "w");
    }
    const table = form.querySelector("table");
    if (!table) {
      return tr("Не удалось перенести предложение в форму редактора.");
    }
    const rows = Array.from(form.querySelectorAll("tr")).filter((tr) => rowField(tr, /^b\.\d+\.k$/) && rowField(tr, /^b\.\d+\.v$/));
    for (const tr of rows) {
      const key = rowField(tr, /^b\.\d+\.k$/);
      if (key.value === s.name) {
        setSelect(rowField(tr, /^b\.\d+\.v$/), s.value);
        return null;
      }
    }
    let row = rows.find((tr) => {
      const key = rowField(tr, /^b\.\d+\.k$/);
      return key.value === "";
    }) || null;
    if (!row) {
      if (!templates.button) {
        return tr("Не удалось перенести предложение в форму редактора.");
      }
      const next = nextGroupIndex(form, "b");
      const clone = templates.button.node.cloneNode(true);
      clone.dataset.draftAdded = "1";
      renamePrefix(clone, "b", templates.button.index, next);
      const tbody = table.tBodies[0] || table;
      tbody.append(clone);
      wire(clone);
      row = clone;
    }
    setFieldValue(rowField(row, /^b\.\d+\.k$/), s.name);
    setSelect(rowField(row, /^b\.\d+\.v$/), s.value);
    return null;
  }

  function applySuggestion(s) {
    const form = formFor(s.section);
    if (!form) {
      return trf("В редакторе нет раздела «%s»", sectionNames[s.section] || s.section);
    }
    switch (s.section) {
    case "modes":
      return applyMode(s, form);
    case "ranges":
      return applyRange(s, form);
    case "toggles":
      return applyToggle(s, form);
    case "color":
      return applyColor(s, form);
    case "default_program":
      return applyDefaultProgram(s, form);
    case "on_off":
      return applyOnOff(s, form);
    case "properties":
      return applyProperty(s, form);
    case "events":
      return applyEvents(s, form);
    default:
      return tr("Не удалось перенести предложение в форму редактора.");
    }
  }

  function stripWrappers(node) {
    node.querySelectorAll("input[list]").forEach((input) => {
      const prev = input.previousElementSibling;
      if (prev && prev.tagName === "SELECT" && Array.from(prev.options).some((o) => o.value === "\u0000other")) {
        prev.remove();
        input.hidden = false;
      }
    });
    return node;
  }

  function captureTemplates() {
    const out = {};
    const capture = (node) => stripWrappers(node.cloneNode(true));
    const findRow = (form, test) => form ? Array.from(form.querySelectorAll("tr")).find(test) || null : null;
    const rf = formFor("ranges");
    if (rf) {
      const row = findRow(rf, (tr) => {
        const opt = rowField(tr, /^r\.\d+\.option$/);
        return opt && opt.value === "" && !tr.querySelector('input[type="checkbox"][name$=".delete"]');
      });
      if (row) {
        out.range = { node: capture(row), index: groupIndex(row, "r") };
      }
    }
    const tf = formFor("toggles");
    if (tf) {
      const row = findRow(tf, (tr) => {
        const setting = rowField(tr, /^t\.\d+\.setting$/);
        return setting && setting.value === "" && !tr.querySelector('input[type="checkbox"][name$=".delete"]');
      });
      if (row) {
        out.toggle = { node: capture(row), index: groupIndex(row, "t") };
      }
    }
    const ef = formFor("events");
    if (ef) {
      const row = findRow(ef, (tr) => {
        const key = rowField(tr, /^b\.\d+\.k$/);
        return key && key.value === "";
      });
      if (row) {
        out.button = { node: capture(row), index: groupIndex(row, "b") };
      }
      const levelRows = Array.from(ef.querySelectorAll(".level-row"));
      const food = levelRows.find((r) => {
        const input = levelInput(r, "f");
        return input && input.value === "";
      });
      if (food) {
        out.food = { node: capture(food), index: groupIndex(food, "f") };
      }
      const water = levelRows.find((r) => {
        const input = levelInput(r, "w");
        return input && input.value === "";
      });
      if (water) {
        out.water = { node: capture(water), index: groupIndex(water, "w") };
      }
    }
    const pf = formFor("properties");
    if (pf) {
      const fs = Array.from(pf.querySelectorAll("fieldset")).find((f) => {
        const kind = rowField(f, /^p\.\d+\.kind$/);
        return kind && kind.value === "";
      });
      if (fs) {
        out.property = { node: capture(fs), index: groupIndex(fs, "p") };
        const row = Array.from(fs.querySelectorAll("tr")).find((tr) => {
          const key = rowField(tr, /^p\.\d+\.k\.\d+$/);
          return key && key.value === "";
        });
        if (row) {
          const name = rowField(row, /^p\.\d+\.k\.\d+$/).name;
          const m = name.match(/^p\.(\d+)\.k\.(\d+)$/);
          if (m) {
            out.propertyRow = { node: capture(row), prop: Number(m[1]), row: Number(m[2]) };
          }
        }
      }
    }
    return out;
  }

  templates = captureTemplates();

  accept.addEventListener("click", () => {
    const selected = suggestions.filter((s) => !s.configured && s._selected);
    if (selected.length === 0) {
      return;
    }
    let applied = 0;
    let failed = 0;
    for (const s of selected) {
      s._error = "";
      const err = applySuggestion(s);
      if (err) {
        s._error = err;
        failed++;
      } else {
        applied++;
        suggestions = suggestions.filter((x) => x !== s);
      }
    }
    if (failed === 0) {
      setStatus(trf("Принято сопоставлений: %s", applied), false);
    } else if (applied > 0) {
      setStatus(trf("Принято сопоставлений: %s. Не удалось применить: %s.", applied, failed), true);
    } else {
      setStatus(trf("Не удалось применить предложения: %s.", failed), true);
    }
    render();
  });

  rejectAll.addEventListener("click", () => {
    suggestions = [];
    serverEmpty = false;
    setStatus(tr("Все предложения отклонены."), false);
    render();
  });

  closeBtn.addEventListener("click", () => {
    card.hidden = true;
    suggestions = [];
    serverEmpty = false;
    empty.hidden = true;
    groups.replaceChildren();
    clearStatus();
  });

  btn.addEventListener("click", async () => {
    const label = btn.textContent;
    btn.disabled = true;
    btn.textContent = tr("Загрузка…");
    clearStatus();
    try {
      const token = editor.querySelector('input[name="csrf"]');
      const res = await fetch("/devices/" + encodeURIComponent(deviceID) + "/profile/suggest", {
        method: "POST",
        credentials: "same-origin",
        headers: { "X-CSRF-Token": token ? token.value : "", Accept: "application/json" },
      });
      if (!res.ok) {
        throw new Error("status");
      }
      const data = await res.json();
      suggestions = Array.isArray(data.suggestions) ? data.suggestions : [];
      suggestions.forEach((s) => {
        s._selected = !s.configured;
        s._error = "";
      });
      serverEmpty = suggestions.length === 0;
      card.hidden = false;
      render();
    } catch (e) {
      setStatus(tr("Не удалось получить предложения. Проверьте связь со шлюзом и попробуйте ещё раз."), true);
    } finally {
      btn.disabled = false;
      btn.textContent = label;
    }
  });
})();

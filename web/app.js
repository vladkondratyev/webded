(function () {
  "use strict";
  var tr = window.WebDedI18n.tr;

  // ── Палитры ────────────────────────────────────────────────────────
  var NAMES = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
    "brightBlack", "brightRed", "brightGreen", "brightYellow",
    "brightBlue", "brightMagenta", "brightCyan", "brightWhite"];
  // Классическая 16-цветная палитра VGA текстового режима.
  var VGA = ["#000000", "#aa0000", "#00aa00", "#aa5500", "#0000aa", "#aa00aa", "#00aaaa", "#aaaaaa",
    "#555555", "#ff5555", "#55ff55", "#ffff55", "#5555ff", "#ff55ff", "#55ffff", "#ffffff"];
  var XTERM = ["#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
    "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff"];

  function hex2rgb(h) { return [1, 3, 5].map(function (i) { return parseInt(h.substr(i, 2), 16); }); }
  function rgb2hex(c) {
    return "#" + c.map(function (v) { return ("0" + Math.round(v).toString(16)).slice(-2); }).join("");
  }
  // Монохромный монитор: яркость VGA-цвета переводится в оттенок люминофора.
  function mono(tint) {
    var t = hex2rgb(tint);
    return VGA.map(function (h, i) {
      if (i === 0) return "#000000";
      var c = hex2rgb(h);
      var l = (0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2]) / 255;
      l = 0.25 + 0.75 * l;
      return rgb2hex(t.map(function (v) { return v * l; }));
    });
  }
  var PALETTES = {
    vga: VGA,
    linux: XTERM,
    amber: mono("#ffb000"),
    green: mono("#33ff66")
  };
  function themeFor(name) {
    var p = PALETTES[name] || VGA;
    var th = {
      background: p[0], foreground: p[7],
      cursor: p[7], cursorAccent: p[0],
      selectionBackground: p[7], selectionForeground: p[0]
    };
    NAMES.forEach(function (n, i) { th[n] = p[i]; });
    return th;
  }

  // ── Настройки (хранятся в браузере) ────────────────────────────────
  var DEFAULTS = { fontSize: 18, palette: "vga", size: "fit", cursor: "underline", blink: true, optionAsAlt: true };
  var settings = Object.assign({}, DEFAULTS);
  try { Object.assign(settings, JSON.parse(localStorage.getItem("webded.settings") || "{}")); } catch (e) {}
  function saveSettings() { localStorage.setItem("webded.settings", JSON.stringify(settings)); }

  // ── Терминал ───────────────────────────────────────────────────────
  var term = new Terminal({
    fontFamily: '"Terminus", monospace',
    fontSize: settings.fontSize,
    lineHeight: 1.0,
    letterSpacing: 0,
    drawBoldTextInBrightColors: true,
    fontWeightBold: "normal",
    cursorBlink: settings.blink,
    cursorStyle: settings.cursor,
    scrollback: 0,
    macOptionIsMeta: settings.optionAsAlt, // Option на Mac = Alt (Alt+X, Alt+Y …)
    macOptionClickForcesSelection: true,
    altClickMovesCursor: false,
    theme: themeFor(settings.palette)
  });
  var fit = new FitAddon.FitAddon();
  term.loadAddon(fit);

  // Не даём браузеру выполнить свои действия по клавишам, нужным GoldED+:
  // F1–F12, Ctrl+буква, Alt+буква, Tab, Esc. Cmd на Mac оставляем браузеру
  // (Cmd+C / Cmd+V — копирование и вставка).
  term.attachCustomKeyEventHandler(function (e) {
    if (e.type !== "keydown" || e.metaKey) return true;
    var fkey = /^F([1-9]|1[0-2])$/.test(e.key);
    if (fkey || e.ctrlKey || e.altKey || e.key === "Tab" || e.key === "Escape") {
      e.preventDefault();
    }
    return true;
  });

  var overlay = document.getElementById("overlay");
  var ovMsg = document.getElementById("ov-msg");
  var panel = document.getElementById("settings");
  var ws = null;
  var enc = new TextEncoder();

  function sendSize() {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
    }
  }

  function doFit() {
    if (settings.size === "fit") {
      document.body.classList.remove("fixed");
      try { fit.fit(); } catch (e) {}
    } else {
      var m = settings.size.split("x");
      document.body.classList.add("fixed");
      term.resize(+m[0], +m[1]);
    }
    sendSize();
  }

  function showOverlay(msg) {
    ovMsg.textContent = msg;
    overlay.hidden = false;
  }

  function connect() {
    overlay.hidden = true;
    term.reset();
    var proto = location.protocol === "https:" ? "wss://" : "ws://";
    ws = new WebSocket(proto + location.host + "/ws");
    ws.binaryType = "arraybuffer";
    ws.onopen = function () {
      doFit();
      term.focus();
    };
    ws.onmessage = function (ev) {
      if (typeof ev.data !== "string") term.write(new Uint8Array(ev.data));
    };
    ws.onclose = function () {
      ws = null;
      // Если сессия входа истекла, отправляем на страницу входа.
      fetch("/app.css", { redirect: "manual", cache: "no-store" }).then(function (r) {
        if (r.type === "opaqueredirect" || r.status === 401) location.href = "/login";
        else showOverlay(tr("Сеанс GoldED+ отключён (вход с другого места или выход из программы)."));
      }, function () {
        showOverlay(tr("Нет связи с сервером."));
      });
    };
  }

  term.onData(function (d) {
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(enc.encode(d));
  });
  term.onBinary(function (d) {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    var b = new Uint8Array(d.length);
    for (var i = 0; i < d.length; i++) b[i] = d.charCodeAt(i) & 255;
    ws.send(b);
  });

  window.addEventListener("resize", doFit);

  // Переподключение: Enter или щелчок по сообщению.
  document.addEventListener("keydown", function (e) {
    if (!overlay.hidden && panel.hidden && e.key === "Enter") { e.preventDefault(); connect(); }
  }, true);
  overlay.addEventListener("click", connect);

  // ── Полный экран с Keyboard Lock (Chrome/Edge) ─────────────────────
  // Браузер перестаёт перехватывать даже Ctrl+W, Ctrl+T, Ctrl+N и Esc.
  // Выход — удерживать Esc.
  function fullscreen() {
    if (document.fullscreenElement) { document.exitFullscreen(); return; }
    document.documentElement.requestFullscreen().then(function () {
      if (navigator.keyboard && navigator.keyboard.lock) navigator.keyboard.lock();
    }).catch(function () {});
  }
  document.addEventListener("fullscreenchange", function () {
    if (!document.fullscreenElement && navigator.keyboard && navigator.keyboard.unlock) {
      navigator.keyboard.unlock();
    }
    setTimeout(doFit, 100);
    term.focus();
  });
  document.getElementById("btn-full").addEventListener("click", fullscreen);
  document.getElementById("btn-mail").addEventListener("click", function () { location.href = "/"; });
  document.getElementById("btn-logout").addEventListener("click", function () {
    document.getElementById("logout").submit();
  });

  // ── Панель настроек ────────────────────────────────────────────────
  function $(id) { return document.getElementById(id); }

  function api(method, path, body) {
    var opt = { method: method, headers: { "X-WebDed": "1" }, cache: "no-store" };
    if (body !== undefined) {
      opt.headers["Content-Type"] = "application/json";
      opt.body = JSON.stringify(body);
    }
    return fetch(path, opt).then(function (r) {
      if (r.status === 401) { location.href = "/login"; throw new Error(tr("нужно войти заново")); }
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) throw new Error(j.error ? tr(j.error) : tr("ошибка {0}", r.status));
        return j;
      });
    });
  }

  function status(id, text, isErr) {
    var el = $(id);
    el.textContent = text;
    el.classList.toggle("err", !!isErr);
  }

  function showTab(name) {
    panel.querySelectorAll(".tabs button[data-tab]").forEach(function (b) {
      b.classList.toggle("active", b.dataset.tab === name);
    });
    panel.querySelectorAll("section[data-tab]").forEach(function (s) {
      s.hidden = s.dataset.tab !== name;
    });
    if (name === "files" && !filesLoaded) loadFileList();
  }

  function openPanel() {
    $("s-font").value = settings.fontSize;
    $("s-palette").value = settings.palette;
    $("s-size").value = settings.size;
    $("s-cursor").value = settings.cursor;
    $("s-blink").checked = settings.blink;
    $("s-meta").checked = settings.optionAsAlt;
    panel.hidden = false;
    panel.querySelector(".tabs button.active").focus();
  }

  function closePanel() {
    if (fileDirty && !confirm(tr("Изменения в файле не сохранены. Закрыть?"))) return;
    panel.hidden = true;
    term.focus();
  }

  $("btn-settings").addEventListener("click", openPanel);
  $("set-close").addEventListener("click", closePanel);
  panel.addEventListener("keydown", function (e) {
    if (e.key === "Escape") { e.preventDefault(); closePanel(); }
    e.stopPropagation(); // клавиши в панели не уходят в GoldED+
  });
  panel.querySelectorAll(".tabs button[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.dataset.tab); });
  });

  // Экран: применяем сразу.
  function applySetting(key, value) {
    settings[key] = value;
    saveSettings();
    switch (key) {
      case "fontSize": term.options.fontSize = value; break;
      case "palette": term.options.theme = themeFor(value); break;
      case "cursor": term.options.cursorStyle = value; break;
      case "blink": term.options.cursorBlink = value; break;
      case "optionAsAlt": term.options.macOptionIsMeta = value; break;
    }
    setTimeout(doFit, 0);
  }
  $("s-font").addEventListener("change", function () {
    var v = Math.min(40, Math.max(10, parseInt(this.value, 10) || DEFAULTS.fontSize));
    this.value = v;
    applySetting("fontSize", v);
  });
  $("s-palette").addEventListener("change", function () { applySetting("palette", this.value); });
  $("s-size").addEventListener("change", function () { applySetting("size", this.value); });
  $("s-cursor").addEventListener("change", function () { applySetting("cursor", this.value); });
  $("s-blink").addEventListener("change", function () { applySetting("blink", this.checked); });
  $("s-meta").addEventListener("change", function () { applySetting("optionAsAlt", this.checked); });
  $("s-lang").value = window.WebDedI18n.lang;
  $("s-lang").addEventListener("change", function () { window.WebDedI18n.setLang(this.value); });

  // Конфиги: редактор файлов, разрешённых на сервере параметром -edit.
  var filesLoaded = false, fileDirty = false, fileMtime = null, canRestart = false;

  function loadFileList() {
    api("GET", "/api/files").then(function (j) {
      filesLoaded = true;
      canRestart = j.restart;
      var sel = $("f-list");
      sel.innerHTML = "";
      if (!j.files.length) {
        status("f-status", tr("Нет файлов для правки. Добавьте их параметром -edit при запуске WebDed."), true);
        $("f-save").disabled = $("f-reload").disabled = true;
        return;
      }
      j.files.forEach(function (f) {
        var o = document.createElement("option");
        o.value = f.index;
        o.textContent = f.path;
        sel.appendChild(o);
      });
      loadFile();
    }).catch(function (e) { status("f-status", e.message, true); });
  }

  function loadFile() {
    api("GET", "/api/file?i=" + $("f-list").value).then(function (j) {
      $("f-text").value = j.text;
      fileMtime = j.mtime;
      fileDirty = false;
      status("f-status", tr("Открыт {0}. Ctrl+S — сохранить.", j.path));
    }).catch(function (e) { status("f-status", e.message, true); });
  }

  function saveFile() {
    var msg = tr("Сохранить {0}?", $("f-list").selectedOptions[0].textContent);
    if (canRestart) msg += tr("\nПосле сохранения GoldED+ будет перезапущен.");
    if (!confirm(msg)) return;
    api("PUT", "/api/file?i=" + $("f-list").value, { text: $("f-text").value, mtime: fileMtime })
      .then(function (j) {
        fileMtime = j.mtime;
        fileDirty = false;
        var t = tr("Сохранено. Резервная копия: {0}", j.backup);
        if (j.afterSave) t += "\n" + j.afterSave;
        if (j.afterSaveError) t += tr("\nКоманда после сохранения завершилась с ошибкой: {0}", j.afterSaveError);
        status("f-status", t, !!j.afterSaveError);
      })
      .catch(function (e) { status("f-status", e.message, true); });
  }

  $("f-list").addEventListener("change", function () {
    if (fileDirty && !confirm(tr("Изменения не сохранены. Открыть другой файл?"))) return;
    loadFile();
  });
  $("f-reload").addEventListener("click", function () {
    if (fileDirty && !confirm(tr("Отбросить несохранённые изменения?"))) return;
    loadFile();
  });
  $("f-save").addEventListener("click", saveFile);
  $("f-text").addEventListener("input", function () { fileDirty = true; });
  $("f-text").addEventListener("keydown", function (e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); saveFile(); }
    if (e.key === "Tab") { // Tab вставляет табуляцию, а не уводит фокус
      e.preventDefault();
      var t = this, s = t.selectionStart;
      t.setRangeText("\t", s, t.selectionEnd, "end");
      fileDirty = true;
    }
  });

  // Пароль
  $("p-save").addEventListener("click", function () {
    var cur = $("p-cur").value, n1 = $("p-new").value, n2 = $("p-new2").value;
    if (n1.length < 8) return status("p-status", tr("Новый пароль должен быть не короче 8 символов."), true);
    if (n1 !== n2) return status("p-status", tr("Новые пароли не совпадают."), true);
    status("p-status", tr("Проверка…"));
    api("POST", "/api/password", { current: cur, new: n1 }).then(function (j) {
      $("p-cur").value = $("p-new").value = $("p-new2").value = "";
      status("p-status", j.ok);
    }).catch(function (e) { status("p-status", e.message, true); });
  });
  $("p-logout-all").addEventListener("click", function () {
    api("POST", "/api/logout-all").then(function (j) { status("p-status", j.ok); })
      .catch(function (e) { status("p-status", e.message, true); });
  });

  // ── Название в строке состояния ────────────────────────────────────
  // GoldED+ пишет своё название в нижней строке («GoldED+/LNX 1.1.5 │ …»).
  // Поверх этих ячеек показываем «WebDed» теми же цветами. Поток данных не
  // меняется, поэтому теарлайны в тексте писем остаются как есть.
  var BRAND = "WebDed+";
  var brandRe = /GoldED\+\/[A-Z0-9]+ [0-9][0-9.]*\S*/;
  var brandEl = document.createElement("div");
  brandEl.id = "brand";
  brandEl.hidden = true;

  function cellColor(cell, fg) {
    var pal = PALETTES[settings.palette] || VGA;
    var isDefault = fg ? cell.isFgDefault() : cell.isBgDefault();
    var isPalette = fg ? cell.isFgPalette() : cell.isBgPalette();
    var v = fg ? cell.getFgColor() : cell.getBgColor();
    if (isDefault) return fg ? pal[7] : pal[0];
    if (isPalette) {
      if (v < 16) return pal[v];
      return null; // 256 цветов — оставляем как есть
    }
    return "#" + ("00000" + v.toString(16)).slice(-6);
  }

  function updateBrand() {
    var buf = term.buffer.active;
    var y = term.rows - 1;
    var line = buf.getLine(buf.viewportY + y);
    var text = line ? line.translateToString(false) : "";
    var m = brandRe.exec(text);
    var screenEl = term.element && term.element.querySelector(".xterm-screen");
    if (!m || !screenEl) { brandEl.hidden = true; return; }
    if (brandEl.parentNode !== screenEl) screenEl.appendChild(brandEl);

    var cell = line.getCell(m.index);
    var fg = cell.isInverse() ? cellColor(cell, false) : cellColor(cell, true);
    var bg = cell.isInverse() ? cellColor(cell, true) : cellColor(cell, false);
    var cw = screenEl.clientWidth / term.cols;
    var ch = screenEl.clientHeight / term.rows;
    var len = m[0].length;
    var label = BRAND.length <= len ? BRAND + " ".repeat(len - BRAND.length) : BRAND.slice(0, len);

    brandEl.textContent = label;
    brandEl.style.left = (m.index * cw) + "px";
    brandEl.style.top = (y * ch) + "px";
    brandEl.style.width = (len * cw) + "px";
    brandEl.style.height = ch + "px";
    brandEl.style.lineHeight = ch + "px";
    brandEl.style.fontSize = term.options.fontSize + "px";
    brandEl.style.color = fg || "";
    brandEl.style.background = bg || "";
    brandEl.style.fontWeight = cell.isBold() ? "bold" : "normal";
    brandEl.hidden = false;
  }

  var brandPending = false;
  function scheduleBrand() {
    if (brandPending) return;
    brandPending = true;
    requestAnimationFrame(function () { brandPending = false; updateBrand(); });
  }
  term.onRender(scheduleBrand);
  term.onResize(scheduleBrand);

  // ── Запуск ─────────────────────────────────────────────────────────
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(function () {});

  term.open(document.getElementById("term"));
  // Ждём загрузки шрифта, иначе xterm.js неверно рассчитает размер ячейки.
  Promise.all([
    document.fonts.load('18px "Terminus"'),
    document.fonts.load('bold 18px "Terminus"')
  ]).catch(function () {}).then(function () {
    term.options.fontFamily = '"Terminus", monospace';
    doFit();
    connect();
  });
})();

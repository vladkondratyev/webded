// WebDed+: веб-интерфейс почты Fidonet в стиле GoldED+.
// Экран — сетка символов (как текстовый режим 80×25 и больше), клавиши —
// по умолчанию GoldED+ (goldkeys.cfg). Данные — Go-бэкенд (/api/mail/*),
// который читает и пишет базы JAM.
(function () {
  "use strict";
  var tr = window.WebDedI18n.tr;

  // ── API ──────────────────────────────────────────────────────────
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
  function q(s) { return encodeURIComponent(s); }

  // ── Экран ────────────────────────────────────────────────────────
  var settings = { fontSize: 18 };
  try { Object.assign(settings, JSON.parse(localStorage.getItem("webded.settings") || "{}")); } catch (e) {}

  var screenEl = document.getElementById("screen");
  var S = { cols: 80, rows: 25, cw: 9, ch: 18, buf: [] };

  function C(fg, bg) { return "f" + fg + " b" + (bg || 0); }

  // Цвета в духе стандартной схемы GoldED+.
  var T = {
    // Цвета GoldED+ на чёрном фоне (как в терминале узла): синие рамки и
    // линии, тёмно-жёлтые заголовки, курсор и строка состояния — белым по
    // синему, окна — в красной рамке.
    text: C(7), bright: C(15), dim: C(8), title: C(6), frame: C(1),
    bar: C(15, 1), sel: C(15, 1), label: C(7), value: C(7), addr: C(7), date: C(7),
    attr: C(7), quote1: C(14), quote2: C(11), kludge: C(8), tear: C(11), origin: C(15),
    personal: C(10), popup: C(7, 0), popupFrame: C(4, 0), popupTitle: C(6, 0), popupSel: C(15, 1), popupDim: C(7, 0),
    unread: C(15), mark: C(15), err: C(12, 0), help: C(7, 0), scroll: C(1), scrollArrow: C(9, 1)
  };

  function measure() {
    var probe = document.createElement("span");
    probe.style.font = settings.fontSize + 'px "Terminus", monospace';
    probe.style.position = "absolute";
    probe.style.visibility = "hidden";
    probe.style.whiteSpace = "pre";
    probe.textContent = "WWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWW";
    document.body.appendChild(probe);
    var r = probe.getBoundingClientRect();
    document.body.removeChild(probe);
    S.cw = r.width / 40;
    S.ch = Math.ceil(r.height);
    // Экран занимает всё окно; GoldED+ рассчитан на 80×25 и больше, но в
    // маленьком окне лучше показать меньше, чем потерять строку состояния.
    S.cols = Math.max(40, Math.floor(window.innerWidth / S.cw));
    S.rows = Math.max(12, Math.floor(window.innerHeight / S.ch));
    screenEl.style.fontSize = settings.fontSize + "px";
    screenEl.style.lineHeight = S.ch + "px";
    screenEl.style.setProperty("--ch", S.ch + "px");
  }

  function clear(cls) {
    S.buf = [];
    for (var y = 0; y < S.rows; y++) {
      var row = [];
      for (var x = 0; x < S.cols; x++) row.push([" ", cls || T.text]);
      S.buf.push(row);
    }
  }

  // put пишет строку с обрезкой по краю экрана.
  function put(x, y, s, cls, maxw) {
    if (y < 0 || y >= S.rows) return;
    s = String(s);
    var chars = Array.from(s);
    if (maxw !== undefined) chars = chars.slice(0, Math.max(0, maxw));
    for (var i = 0; i < chars.length; i++) {
      var cx = x + i;
      if (cx < 0 || cx >= S.cols) continue;
      S.buf[y][cx] = [chars[i], cls];
    }
  }
  function fill(x, y, w, h, ch, cls) {
    for (var j = 0; j < h; j++) put(x, y + j, repeat(ch, w), cls);
  }
  function repeat(c, n) { return n > 0 ? new Array(n + 1).join(c) : ""; }
  function pad(s, n) {
    s = String(s);
    var l = Array.from(s).length;
    return l >= n ? Array.from(s).slice(0, n).join("") : s + repeat(" ", n - l);
  }
  function padl(s, n) {
    s = String(s);
    var l = Array.from(s).length;
    return l >= n ? s : repeat(" ", n - l) + s;
  }
  function box(x, y, w, h, cls, dbl) {
    var c = dbl ? "╔═╗║╚╝" : "┌─┐│└┘";
    put(x, y, c[0] + repeat(c[1], w - 2) + c[2], cls);
    for (var j = 1; j < h - 1; j++) { put(x, y + j, c[3], cls); put(x + w - 1, y + j, c[3], cls); }
    put(x, y + h - 1, c[4] + repeat(c[1], w - 2) + c[5], cls);
  }

  function esc(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }
  function render() {
    var out = [];
    for (var y = 0; y < S.rows; y++) {
      var row = S.buf[y], html = "", cur = null, run = "";
      for (var x = 0; x < S.cols; x++) {
        var c = row[x];
        if (c[1] !== cur) {
          if (cur !== null) html += '<span class="' + cur + '">' + esc(run) + "</span>";
          cur = c[1];
          run = "";
        }
        run += c[0];
      }
      html += '<span class="' + cur + '">' + esc(run) + "</span>";
      out.push(html);
    }
    screenEl.innerHTML = out.join("\n");
  }

  // ── Состояние ────────────────────────────────────────────────────
  var st = {
    view: "areas", info: {}, areas: [], areaSel: 0, areaTop: 0,
    area: null, msgs: [], cur: 0, msg: null, lines: [], scroll: 0,
    kludges: false, realNum: false, listSel: 0, listTop: 0,
    modal: null, flash: "", search: "", searchTime: 0, editor: null
  };

  function statusBar(text) {
    var y = S.rows - 1;
    fill(0, y, S.cols, 1, " ", T.bar);
    var left = "WebDed+ " + (st.info.version || "");
    put(0, y, left, T.bar);
    put(left.length + 1, y, "│ " + (st.flash || text || ""), T.bar, S.cols - left.length - 14);
    var now = new Date();
    var t = [now.getHours(), now.getMinutes(), now.getSeconds()].map(function (v) { return ("0" + v).slice(-2); }).join(":");
    put(S.cols - 11, y, "│ " + t + " ", T.bar);
  }

  function flash(msg) {
    st.flash = msg;
    draw();
    clearTimeout(flash.t);
    flash.t = setTimeout(function () { st.flash = ""; draw(); }, 4000);
  }

  function fail(e) { flash(tr("Ошибка: {0}", e.message)); }

  // ── Даты ─────────────────────────────────────────────────────────
  var MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  var DOW = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
  function parseDate(s) { // "2026-11-28 21:30:00" — время узла, без зоны
    var m = /^(\d+)-(\d+)-(\d+) (\d+):(\d+):(\d+)/.exec(s || "");
    if (!m) return null;
    return new Date(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]));
  }
  function fmtDate(s, withDow) {
    var d = parseDate(s);
    if (!d) return "";
    var p = function (v) { return ("0" + v).slice(-2); };
    return (withDow ? DOW[d.getUTCDay()] + " " : "") + p(d.getUTCDate()) + " " + MON[d.getUTCMonth()] + " " +
      p(d.getUTCFullYear() % 100) + "  " + p(d.getUTCHours()) + ":" + p(d.getUTCMinutes()) + ":" + p(d.getUTCSeconds());
  }
  function shortDate(s) {
    var d = parseDate(s);
    if (!d) return "";
    return ("0" + d.getUTCDate()).slice(-2) + " " + MON[d.getUTCMonth()] + " " + ("0" + d.getUTCFullYear() % 100).slice(-2);
  }

  // ── Список областей ──────────────────────────────────────────────
  function loadAreas(keepTag) {
    var cur = st.areas && st.areas[st.areaSel];
    if (!keepTag && cur) keepTag = cur.tag;
    return api("GET", "/api/mail/areas").then(function (a) {
      st.areas = sortAreas(a);
      if (keepTag) {
        for (var i = 0; i < a.length; i++) if (a[i].tag === keepTag) st.areaSel = i;
      }
      st.areaSel = Math.min(st.areaSel, Math.max(0, a.length - 1));
      draw();
    });
  }

  // Порядок списка областей как у GoldED+ по умолчанию: нетмейл, эхи,
  // локальные; внутри группы сначала области с новыми письмами (по числу
  // новых), затем остальные по алфавиту.
  function sortAreas(list) {
    var grp = function (a) { return a.type === "net" ? 0 : a.type === "echo" ? 1 : 2; };
    return list.slice().sort(function (a, b) {
      var d = grp(a) - grp(b);
      if (d) return d;
      var ua = a.unread > 0, ub = b.unread > 0;
      if (ua !== ub) return ua ? -1 : 1;
      if (ua && a.unread !== b.unread) return a.unread - b.unread;
      var ta = a.tag.toLowerCase(), tb = b.tag.toLowerCase();
      return ta < tb ? -1 : ta > tb ? 1 : 0;
    });
  }

  function drawAreas() {
    clear();
    put(0, 0, ">>Pick New Area:", T.text);
    var top = 1, h = S.rows - 2;
    box(0, top, S.cols, h, T.frame);
    var wNum = 5, wMsgs = 8, wNew = 7, wEcho = Math.min(24, Math.floor(S.cols / 5));
    var xDesc = 1 + wNum + 2, xEcho = S.cols - 1 - wEcho, xNew = xEcho - wNew - 2, xMsgs = xNew - wMsgs;
    var wDesc = xMsgs - xDesc - 1;
    put(1, top, "Area", T.title);
    put(xDesc, top, "Description", T.title);
    put(xMsgs + wMsgs - 4, top, "Msgs", T.title);
    put(xNew + wNew - 3, top, "New", T.title);
    put(xEcho, top, "EchoID", T.title);
    var listH = h - 2;
    if (st.areaSel < st.areaTop) st.areaTop = st.areaSel;
    if (st.areaSel >= st.areaTop + listH) st.areaTop = st.areaSel - listH + 1;
    for (var i = 0; i < listH; i++) {
      var k = st.areaTop + i;
      if (k >= st.areas.length) break;
      var a = st.areas[k], y = top + 1 + i, sel = k === st.areaSel;
      var cls = sel ? T.sel : T.text;
      if (sel) fill(1, y, S.cols - 2, 1, " ", T.sel);
      put(1, y, padl(k + 1, wNum - 1) + (a.unread > 0 ? ">" : " "), sel ? T.sel : (a.unread > 0 ? T.unread : T.text));
      put(xDesc, y, pad(a.desc || a.tag, wDesc), cls);
      put(xMsgs, y, padl(a.error ? "?" : a.count, wMsgs), cls);
      put(xNew, y, padl(a.unread, wNew), cls);
      put(xEcho, y, pad(a.tag, wEcho), cls);
    }
    // Полоса прокрутки в правой рамке, как в GoldED+.
    var xs = S.cols - 1;
    put(xs, top + 1, "▲", T.scrollArrow);
    for (var r = top + 2; r < top + h - 2; r++) put(xs, r, "█", T.scroll);
    put(xs, top + h - 2, "▼", T.scrollArrow);
    var a2 = st.areas[st.areaSel];
    statusBar(a2 ? a2.tag + ": " + a2.count + " msgs, " + a2.unread + " unread" + (a2.error ? " — " + tr(a2.error) : "") : tr("нет областей"));
  }

  function openArea(i, opts) {
    var a = st.areas[i];
    if (!a) return;
    st.areaSel = i;
    flash(tr("Открываю {0}…", a.tag));
    return api("GET", "/api/mail/list?area=" + q(a.tag)).then(function (r) {
      st.area = a;
      st.msgs = r.msgs;
      st.flash = "";
      if (!st.msgs.length) {
        st.view = "reader";
        st.msg = null;
        st.lines = [];
        draw();
        return;
      }
      var idx = st.msgs.length - 1;
      if (opts && opts.num) {
        idx = indexOfNum(opts.num);
      } else {
        for (var k = 0; k < st.msgs.length; k++) {
          if (st.msgs[k].num > r.lastread) { idx = k; break; }
        }
      }
      st.view = "reader";
      return showMsg(Math.max(0, idx));
    }).catch(fail);
  }

  function indexOfNum(n) {
    for (var k = 0; k < st.msgs.length; k++) if (st.msgs[k].num === n) return k;
    return -1;
  }

  // ── Чтение ───────────────────────────────────────────────────────
  // Префикс цитаты: до 11 символов, затем '>' (как в GoldED+).
  function quoteLevel(line) {
    var m = /^ {0,11}([^\s>]{0,10})(>+)/.exec(line);
    if (!m || line.indexOf(">") > 14) return 0;
    if (/^ {0,11}[^\s>]*[<]/.test(line)) return 0;
    return m[2].length;
  }

  function classify(l) {
    if (/^--- ?/.test(l) || l === "---") return T.tear;
    if (/^ \* Origin:/.test(l)) return T.origin;
    if (/^SEEN-BY:/.test(l)) return T.kludge;
    var lv = quoteLevel(l);
    if (lv) return lv % 2 ? T.quote1 : T.quote2;
    return T.text;
  }

  function wrap(text, width) {
    var out = [];
    var chars = Array.from(text);
    if (chars.length <= width) return [text];
    while (chars.length > width) {
      var cut = width;
      for (var i = width; i > width / 2; i--) if (chars[i] === " ") { cut = i; break; }
      out.push(chars.slice(0, cut).join(""));
      chars = chars.slice(cut);
      while (chars[0] === " " && chars.length) chars.shift();
    }
    if (chars.length) out.push(chars.join(""));
    return out;
  }

  function buildLines() {
    var m = st.msg, out = [];
    if (!m) { st.lines = out; return; }
    var w = S.cols - 1;
    var add = function (text, cls) { wrap(text, w).forEach(function (t) { out.push([t, cls]); }); };
    if (st.kludges) m.kludges.forEach(function (k) { add("@" + k, T.kludge); });
    m.lines.forEach(function (l) {
      if (/^SEEN-BY:/.test(l) && !st.kludges) return;
      add(l, classify(l));
    });
    if (st.kludges) {
      (m.seenby || []).forEach(function (k) { add(k, T.kludge); });
      (m.path || []).forEach(function (k) { add("@" + k, T.kludge); });
    }
    st.lines = out;
  }

  function bodyTop() { return 6; }
  function bodyH() { return S.rows - 1 - bodyTop(); }

  function showMsg(idx) {
    if (idx < 0 || idx >= st.msgs.length) return Promise.resolve();
    st.cur = idx;
    var h = st.msgs[idx];
    return api("GET", "/api/mail/msg?area=" + q(st.area.tag) + "&n=" + h.num).then(function (m) {
      st.msg = m;
      st.msgs[idx] = m.head;
      st.scroll = 0;
      buildLines();
      draw();
      setLastRead(h.num);
    }).catch(fail);
  }

  var lrTimer;
  function setLastRead(num) {
    var a = st.area;
    clearTimeout(lrTimer);
    lrTimer = setTimeout(function () {
      api("POST", "/api/mail/lastread", { area: a.tag, num: num }).then(function () {
        // Счётчик непрочитанных в списке областей.
        var unread = 0;
        st.msgs.forEach(function (m) { if (m.num > num) unread++; });
        a.unread = unread;
        a.lastread = num;
      }).catch(fail);
    }, 300);
  }

  function msgLabel(num) {
    if (st.realNum) return num;
    var i = indexOfNum(num);
    return i >= 0 ? i + 1 : num;
  }

  function drawHeader(h, opts) {
    opts = opts || {};
    var a = st.area;
    // «─ описание (адрес) ──────── EchoID ─», как в GoldED+.
    put(0, 0, repeat("─", S.cols), T.frame);
    var left = " " + (a.desc || a.tag) + (st.info.address ? " (" + st.info.address + ")" : "") + " ";
    var right = " " + a.tag + " ";
    put(1, 0, left, T.title, S.cols - 2);
    if (left.length + right.length + 4 < S.cols) put(S.cols - 1 - right.length, 0, right, T.title);
    var xName = 8, xAddr = 44;
    put(1, 1, "Msg  :", T.label);
    if (opts.edit) {
      put(xName, 1, "New message", T.value);
    } else if (h) {
      var s = msgLabel(h.num) + " of " + (st.realNum ? st.msgs[st.msgs.length - 1].num : st.msgs.length);
      if (h.replyTo) s += " -" + msgLabel(h.replyTo);
      if (h.reply1st) s += " +" + msgLabel(h.reply1st);
      if (h.replyNext) s += " *" + msgLabel(h.replyNext);
      put(xName, 1, s, T.value);
    }
    var attrs = (h && h.attrs ? h.attrs : []).join(" ");
    put(xAddr, 1, attrs, T.attr);
    put(1, 2, "From :", T.label);
    put(1, 3, "To   :", T.label);
    put(1, 4, "Subj :", T.label);
    if (h) {
      put(xName, 2, pad(h.from, 35), T.value);
      put(xAddr, 2, h.fromAddr || "", T.addr);
      var dt = fmtDate(h.date).replace("  ", " ");
      put(S.cols - 1 - dt.length, 2, dt, T.date);
      if (!opts.edit) {
        put(xName, 3, pad(h.to, 35), h.personal ? T.personal : T.value);
        put(xAddr, 3, h.toAddr || "", T.addr);
        if (st.msg && st.msg.received && st.msg.received !== h.date && st.msg.received.slice(0, 4) !== "1970") {
          var rd = fmtDate(st.msg.received).replace("  ", " ");
          put(S.cols - 1 - rd.length, 3, rd, T.dim);
        }
        put(xName, 4, h.subj, T.value, S.cols - xName - 1);
      }
    }
    put(0, 5, repeat("─", S.cols), T.frame);
    if (opts.edit && a.type === "net") put(S.cols - 17, 5, " F10: Nodelist ", T.title);
  }

  function drawReader() {
    clear();
    var h = st.msgs[st.cur];
    drawHeader(st.msg ? st.msg.head : h);
    if (!st.msgs.length) {
      put(2, bodyTop() + 1, tr("В области нет сообщений. Ins — написать новое, Esc — к списку областей."), T.text);
      statusBar(st.area.tag + ": 0 msgs");
      return;
    }
    var top = bodyTop(), hgt = bodyH();
    var max = Math.max(0, st.lines.length - hgt);
    if (st.scroll > max) st.scroll = max;
    for (var i = 0; i < hgt; i++) {
      var l = st.lines[st.scroll + i];
      if (!l) break;
      put(0, top + i, l[0], l[1]);
    }
    if (st.lines.length > hgt) {
      // Полоса прокрутки справа, как в GoldED+.
      var bar = Math.max(1, Math.floor(hgt * hgt / st.lines.length));
      var pos = Math.round((hgt - bar) * st.scroll / max);
      for (var j = 0; j < hgt; j++) put(S.cols - 1, top + j, j >= pos && j < pos + bar ? "█" : "░", T.scroll);
    }
    var unread = 0;
    st.msgs.forEach(function (m) { if (m.num > (st.msgs[st.cur] || {}).num) unread++; });
    statusBar(st.area.tag + ": " + st.msgs.length + " msgs, " + unread + " after this" +
      (st.msg ? "  [" + st.msg.charset + "]" : ""));
  }

  // ── Список сообщений ────────────────────────────────────────────
  function drawList() {
    clear();
    var a = st.area;
    put(0, 0, repeat("─", S.cols), T.frame);
    put(1, 0, " " + tr("{0} — список сообщений", a.tag) + " ", T.title, S.cols - 2);
    var top = 1, h = S.rows - 2;
    box(0, top, S.cols, h, T.frame);
    var wNum = 6, wDate = 9, wName = Math.floor((S.cols - 2 - wNum - wDate - 6) / 4);
    var xFrom = 1 + wNum + 1, xTo = xFrom + wName + 1, xSubj = xTo + wName + 1, xDate = S.cols - 1 - wDate;
    var wSubj = xDate - xSubj - 1;
    put(1, top, "Msg", T.title); put(xFrom, top, "From", T.title); put(xTo, top, "To", T.title);
    put(xSubj, top, "Subj", T.title); put(xDate, top, "Written", T.title);
    var listH = h - 2;
    if (st.listSel < st.listTop) st.listTop = st.listSel;
    if (st.listSel >= st.listTop + listH) st.listTop = st.listSel - listH + 1;
    var lr = a.lastread || 0;
    for (var i = 0; i < listH; i++) {
      var k = st.listTop + i;
      if (k >= st.msgs.length) break;
      var m = st.msgs[k], y = top + 1 + i, sel = k === st.listSel;
      var cls = sel ? T.sel : (m.personal ? T.personal : (m.num > lr ? T.unread : T.text));
      if (sel) fill(1, y, S.cols - 2, 1, " ", T.sel);
      put(1, y, padl(st.realNum ? m.num : k + 1, wNum - 1) + (k === st.cur ? "►" : " "), cls);
      put(xFrom, y, pad(m.from, wName), cls);
      put(xTo, y, pad(m.to, wName), cls);
      put(xSubj, y, pad(m.subj, wSubj), cls);
      put(xDate, y, shortDate(m.date), cls);
    }
    statusBar(tr("Enter — читать, Esc — назад"));
  }

  // ── Редактор ────────────────────────────────────────────────────
  var edTo = document.getElementById("ed-to");
  var edAddr = document.getElementById("ed-addr");
  var edSubj = document.getElementById("ed-subj");
  var edBody = document.getElementById("ed-body");

  function place(el, x, y, w, h) {
    el.style.left = (x * S.cw) + "px";
    el.style.top = (y * S.ch) + "px";
    el.style.width = (w * S.cw) + "px";
    el.style.height = ((h || 1) * S.ch) + "px";
    el.style.fontSize = settings.fontSize + "px";
    el.style.lineHeight = S.ch + "px";
  }

  // Начать письмо: mode = new | reply | quoted | comment; targetArea — где пишем.
  function compose(mode, targetArea) {
    var target = targetArea || st.area;
    var orig = st.msgs[st.cur];
    var req = { area: target.tag, mode: mode };
    if (mode !== "new") {
      if (!orig) return flash(tr("Нет письма для ответа"));
      req.origArea = st.area.tag;
      req.origNum = orig.num;
    }
    api("POST", "/api/mail/compose", req).then(function (c) {
      st.editor = {
        area: target, back: st.view === "editor" ? "reader" : st.view, c: c, mode: mode, req: req,
        attrs: target.type === "net" ? ["Pvt"] : [], dirty: false, tplTo: c.to || ""
      };
      st.view = "editor";
      edTo.value = c.to || "";
      edAddr.value = c.toAddr || "";
      edSubj.value = c.subj || "";
      edBody.value = (c.body || []).join("\n");
      draw();
      // Новое письмо — начинаем с получателя; ответ — с текста.
      if (mode === "new") {
        edTo.focus();
        edTo.select();
      } else {
        focusBodyAt(c.cursor);
      }
    }).catch(fail);
  }

  // Переход к тексту. Как в GoldED+, шаблон заполняется уже с введённым
  // получателем («Hello Dmitri!»), если текст ещё не трогали.
  function enterBody() {
    var ed = st.editor;
    var to = edTo.value.trim();
    if (ed.dirty || to === ed.tplTo || !to) return focusBodyAt(ed.c.cursor || 0);
    var req = Object.assign({}, ed.req, { to: to });
    api("POST", "/api/mail/compose", req).then(function (c) {
      ed.tplTo = to;
      ed.c.cursor = c.cursor;
      edBody.value = (c.body || []).join("\n");
      focusBodyAt(c.cursor);
    }).catch(function () { focusBodyAt(ed.c.cursor || 0); });
  }

  function focusBodyAt(line) {
    edBody.focus();
    var lines = edBody.value.split("\n"), pos = 0;
    for (var i = 0; i < Math.min(line, lines.length); i++) pos += lines[i].length + 1;
    edBody.setSelectionRange(pos, pos);
    var lh = S.ch;
    edBody.scrollTop = Math.max(0, line * lh - edBody.clientHeight / 2);
  }

  function drawEditor() {
    clear();
    var ed = st.editor, a = ed.area;
    var saveArea = st.area;
    st.area = a;
    drawHeader({ from: st.info.user, fromAddr: a.type === "local" ? "" : st.info.address, attrs: ed.attrs,
      date: nowStr() }, { edit: true });
    st.area = saveArea;
    var net = a.type === "net";
    place(edTo, 8, 3, 35);
    edTo.hidden = false;
    edAddr.hidden = !net;
    if (net) place(edAddr, 44, 3, Math.min(30, S.cols - 45));
    place(edSubj, 8, 4, S.cols - 9);
    edSubj.hidden = false;
    place(edBody, 0, bodyTop(), S.cols, bodyH());
    edBody.hidden = false;
    var hint = tr("Ctrl+Z/F2 — сохранить · Esc — меню") + (net ? tr(" · F10 — нодлист · Alt+P/C/K/H/D — атрибуты") : "");
    statusBar((a.tag) + " · " + hint);
    if (st.modal) {
      // Под всплывающим окном поля ввода прячем, а их текст рисуем в сетке.
      [edTo, edAddr, edSubj, edBody].forEach(function (e) { e.hidden = true; });
      put(8, 3, edTo.value, T.value, 35);
      if (net) put(44, 3, edAddr.value, T.addr);
      put(8, 4, edSubj.value, T.value, S.cols - 9);
      var top = Math.floor(edBody.scrollTop / S.ch);
      edBody.value.split("\n").slice(top, top + bodyH()).forEach(function (l, i) {
        put(0, bodyTop() + i, l, classify(l), S.cols);
      });
    }
  }

  function hideEditor() {
    [edTo, edAddr, edSubj, edBody].forEach(function (e) { e.hidden = true; });
    document.activeElement && document.activeElement.blur();
  }

  function nowStr() {
    var d = new Date();
    var p = function (v) { return ("0" + v).slice(-2); };
    return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate()) + " " + p(d.getHours()) + ":" + p(d.getMinutes()) + ":" + p(d.getSeconds());
  }

  function toggleAttr(name) {
    var ed = st.editor;
    if (ed.area.type !== "net") return;
    var i = ed.attrs.indexOf(name);
    if (i >= 0) ed.attrs.splice(i, 1); else ed.attrs.push(name);
    draw();
  }

  function saveMsg() {
    var ed = st.editor, c = ed.c;
    var req = {
      area: ed.area.tag, to: edTo.value.trim(), toAddr: edAddr.value.trim(), subj: edSubj.value,
      body: edBody.value, replyMsgID: c.replyMsgID || "", origArea: c.origArea || "", origNum: c.origNum || 0,
      attrs: ed.attrs
    };
    if (!req.to) { edTo.focus(); return flash(tr("Укажите получателя")); }
    if (ed.area.type === "net" && !req.toAddr) { edAddr.focus(); return flash(tr("Укажите адрес получателя (F10 — поиск в нодлисте)")); }
    api("POST", "/api/mail/save", req).then(function (r) {
      closeEditor();
      flash(tr("Письмо #{0} сохранено в {1}", r.num, ed.area.tag) + (ed.area.type !== "local" ? tr(". Alt+Y — отправить") : ""));
      loadAreas(st.area ? st.area.tag : null);
      if (st.area && st.area.tag === ed.area.tag) {
        // Перечитать список, остаться на текущем письме.
        var curNum = (st.msgs[st.cur] || {}).num;
        api("GET", "/api/mail/list?area=" + q(st.area.tag)).then(function (l) {
          st.msgs = l.msgs;
          var i = indexOfNum(curNum);
          if (st.view === "reader") showMsg(i >= 0 ? i : st.msgs.length - 1);
        });
      }
    }).catch(fail);
  }

  function closeEditor() {
    var back = st.editor ? st.editor.back : "areas";
    hideEditor();
    st.editor = null;
    st.view = back;
    draw();
  }

  function editorMenu() {
    menu(tr("Письмо"), [
      [tr("Сохранить"), saveMsg],
      [tr("Выбросить"), function () { confirmBox(tr("Выбросить письмо?"), closeEditor, null, true); }],
      [tr("Продолжить"), function () { edBody.focus(); }]
    ]);
  }

  // Поиск в нодлисте (F10).
  function lookup() {
    var qstr = (document.activeElement === edAddr ? edAddr.value : edTo.value).trim();
    if (!qstr) return flash(tr("Введите имя или адрес для поиска"));
    api("GET", "/api/mail/nodelist?q=" + q(qstr)).then(function (res) {
      if (!res.length) return flash(tr("В нодлисте не найдено: {0}", qstr));
      menu(tr("Нодлист: {0}", qstr), res.map(function (n) {
        return [pad(n.addr, 16) + " " + pad(n.sysop, 24) + " " + pad(n.system, 22) + " " + n.location, function () {
          edTo.value = n.sysop;
          edAddr.value = n.addr;
          edSubj.focus();
        }];
      }), { wide: true });
    }).catch(fail);
  }

  // ── Всплывающие окна ────────────────────────────────────────────
  // menu: items = [[текст, действие], …]
  function menu(title, items, opts) {
    st.modal = { kind: "menu", title: title, items: items, sel: 0, top: 0, opts: opts || {} };
    document.activeElement && document.activeElement.blur();
    draw();
  }
  // safe — курсор по умолчанию на «Нет» (для удаления и т. п.).
  function confirmBox(text, yes, no, safe) {
    st.modal = { kind: "confirm", text: text, yes: yes, no: no, sel: safe ? 1 : 0 };
    document.activeElement && document.activeElement.blur();
    draw();
  }
  function textWindow(title, lines) {
    st.modal = { kind: "text", title: title, lines: lines, top: 0 };
    document.activeElement && document.activeElement.blur();
    draw();
  }
  var promptEl = document.getElementById("prompt-input");
  function prompt(text, done) {
    st.modal = { kind: "prompt", text: text, done: done };
    promptEl.value = "";
    draw();
    promptEl.hidden = false;
    promptEl.focus();
  }

  function closeModal(restoreFocus) {
    st.modal = null;
    promptEl.hidden = true;
    draw();
    if (restoreFocus !== false && st.view === "editor") edBody.focus();
  }

  function drawModal() {
    var m = st.modal;
    if (!m) return;
    if (m.kind === "menu") {
      var w = 0;
      m.items.forEach(function (it) { w = Math.max(w, Array.from(it[0]).length); });
      w = Math.min(S.cols - 4, Math.max(w + 4, Array.from(m.title).length + 6));
      var vis = Math.min(m.items.length, S.rows - 6);
      var h = vis + 2, x = Math.floor((S.cols - w) / 2), y = Math.floor((S.rows - h) / 2);
      fill(x, y, w, h, " ", T.popup);
      box(x, y, w, h, T.popupFrame);
      put(x + Math.floor((w - Array.from(m.title).length - 2) / 2), y, " " + m.title + " ", T.popupTitle);
      if (m.sel < m.top) m.top = m.sel;
      if (m.sel >= m.top + vis) m.top = m.sel - vis + 1;
      for (var i = 0; i < vis; i++) {
        var k = m.top + i, sel = k === m.sel;
        if (sel) fill(x + 1, y + 1 + i, w - 2, 1, " ", T.popupSel);
        put(x + 2, y + 1 + i, m.items[k][0], sel ? T.popupSel : T.popup, w - 4);
      }
    } else if (m.kind === "confirm") {
      var txt = m.text, w2 = Math.max(Array.from(txt).length + 6, 24), x2 = Math.floor((S.cols - w2) / 2), y2 = Math.floor(S.rows / 2) - 2;
      fill(x2, y2, w2, 5, " ", T.popup);
      box(x2, y2, w2, 5, T.popupFrame);
      put(x2 + 3, y2 + 1, txt, T.popup);
      var yes = tr(" Да "), no = tr(" Нет "), bx = x2 + Math.floor((w2 - 12) / 2);
      put(bx, y2 + 3, yes, m.sel === 0 ? T.popupSel : T.popupDim);
      put(bx + 6, y2 + 3, no, m.sel === 1 ? T.popupSel : T.popupDim);
    } else if (m.kind === "text") {
      var w3 = S.cols - 8, h3 = S.rows - 4, x3 = 4, y3 = 2;
      fill(x3, y3, w3, h3, " ", T.help);
      box(x3, y3, w3, h3, T.popupFrame);
      put(x3 + Math.floor((w3 - Array.from(m.title).length - 2) / 2), y3, " " + m.title + " ", T.popupTitle);
      var maxTop = Math.max(0, m.lines.length - (h3 - 2));
      if (m.top > maxTop) m.top = maxTop;
      for (var j = 0; j < h3 - 2; j++) {
        var l = m.lines[m.top + j];
        if (l === undefined) break;
        put(x3 + 2, y3 + 1 + j, l, T.help, w3 - 4);
      }
      var ec = tr(" Esc — закрыть ");
      put(x3 + Math.floor((w3 - Array.from(ec).length) / 2), y3 + h3 - 1, ec, T.popupTitle);
    } else if (m.kind === "prompt") {
      var w4 = Math.min(S.cols - 4, 50), x4 = Math.floor((S.cols - w4) / 2), y4 = Math.floor(S.rows / 2) - 2;
      fill(x4, y4, w4, 4, " ", T.popup);
      box(x4, y4, w4, 4, T.popupFrame);
      put(x4 + 2, y4 + 1, m.text, T.popup);
      place(promptEl, x4 + 2, y4 + 2, w4 - 4);
    }
  }

  // ── Отрисовка ───────────────────────────────────────────────────
  function draw() {
    if (st.view === "areas") drawAreas();
    else if (st.view === "reader") drawReader();
    else if (st.view === "list") drawList();
    else if (st.view === "editor") drawEditor();
    if (st.view !== "editor") hideEditorFields();
    drawModal();
    render();
  }
  function hideEditorFields() {
    [edTo, edAddr, edSubj, edBody].forEach(function (e) { e.hidden = true; });
  }

  // ── Клавиши ─────────────────────────────────────────────────────
  // Имя клавиши в нотации goldkeys.cfg: @ — Alt, ^ — Ctrl, # — Shift.
  var KEYNAMES = {
    ArrowLeft: "Left", ArrowRight: "Right", ArrowUp: "Up", ArrowDown: "Down",
    PageUp: "PgUp", PageDown: "PgDn", Insert: "Ins", Delete: "Del", Escape: "Esc",
    Backspace: "BackSpace", " ": "Space", Enter: "Enter", Tab: "Tab", Home: "Home", End: "End"
  };
  function keyName(e) {
    var k = KEYNAMES[e.key];
    if (!k && /^F\d+$/.test(e.key)) k = e.key;
    if (!k && /^Key[A-Z]$/.test(e.code) && (e.altKey || e.ctrlKey)) k = e.code.slice(3);
    if (!k && /^Digit\d$/.test(e.code) && (e.altKey || e.ctrlKey)) k = e.code.slice(5);
    if (!k && e.key.length === 1) {
      // Без модификаторов — буква латинской раскладки по физической клавише,
      // чтобы клавиши работали и при русской раскладке (как в консоли).
      if (/^Key[A-Z]$/.test(e.code)) k = e.code.slice(3);
      else k = e.key;
      return (e.ctrlKey ? "^" : "") + k;
    }
    if (!k) return "";
    return (e.altKey ? "@" : "") + (e.ctrlKey ? "^" : "") + (e.shiftKey && k.length > 1 ? "#" : "") + k;
  }

  function bind(map, keys, fn) { keys.split(" ").forEach(function (k) { map[k] = fn; }); }

  var AREA = {}, READ = {}, LIST = {}, GLOBAL = {};
  bind(GLOBAL, "@X @F4 @F10", function () { confirmBox(tr("Выйти из WebDed+?"), function () { document.getElementById("logout").submit(); }); });
  bind(GLOBAL, "@Y", sendMail);
  bind(GLOBAL, "F1", help);
  bind(GLOBAL, "F12", webdedMenu);

  bind(AREA, "Up", function () { st.areaSel = Math.max(0, st.areaSel - 1); });
  bind(AREA, "Down", function () { st.areaSel = Math.min(st.areas.length - 1, st.areaSel + 1); });
  bind(AREA, "Home", function () { st.areaSel = 0; });
  bind(AREA, "End", function () { st.areaSel = st.areas.length - 1; });
  bind(AREA, "PgUp", function () { st.areaSel = Math.max(0, st.areaSel - (S.rows - 5)); });
  bind(AREA, "PgDn", function () { st.areaSel = Math.min(st.areas.length - 1, st.areaSel + (S.rows - 5)); });
  bind(AREA, "Enter Right", function () { openArea(st.areaSel); });
  bind(AREA, "Tab ^Enter", function () { // следующая область с новыми письмами
    for (var i = 1; i <= st.areas.length; i++) {
      var k = (st.areaSel + i) % st.areas.length;
      if (st.areas[k].unread > 0) { st.areaSel = k; return; }
    }
    flash(tr("Нет областей с новыми письмами"));
  });
  bind(AREA, "Esc", GLOBAL["@X"]);
  bind(AREA, "@S @P", function () { loadAreas(); flash(tr("Области пересканированы")); });
  bind(AREA, "@C", function () {
    var a = st.areas[st.areaSel];
    confirmBox(tr("Отметить все письма в {0} прочитанными?", a.tag), function () {
      api("POST", "/api/mail/lastread", { area: a.tag, num: a.last }).then(function () { loadAreas(a.tag); }).catch(fail);
    });
  });
  bind(AREA, "Ins", function () { // написать письмо в выбранную область
    var a = st.areas[st.areaSel];
    st.area = a;
    st.msgs = [];
    compose("new", a);
  });

  edBody.addEventListener("input", function () { if (st.editor) st.editor.dirty = true; });

  bind(READ, "Left", function () { if (st.cur > 0) showMsg(st.cur - 1); else flash(tr("Это первое письмо")); });
  bind(READ, "Right", function () { if (st.cur < st.msgs.length - 1) showMsg(st.cur + 1); else flash(tr("Это последнее письмо")); });
  bind(READ, "@Right @U @Down", function () { // следующее непрочитанное (после lastread)
    var lr = st.area.lastread || 0;
    for (var i = st.cur + 1; i < st.msgs.length; i++) if (st.msgs[i].num > lr) return showMsg(i);
    flash(tr("Непрочитанных писем больше нет"));
  });
  bind(READ, "@Left", function () {
    var lr = st.area.lastread || 0;
    for (var i = st.cur - 1; i >= 0; i--) if (st.msgs[i].num > lr) return showMsg(i);
    flash(tr("Непрочитанных писем раньше нет"));
  });
  bind(READ, "< ^Home", function () { showMsg(0); });
  bind(READ, "> ^End", function () { showMsg(st.msgs.length - 1); });
  bind(READ, "Up ^Up", function () { st.scroll = Math.max(0, st.scroll - 1); });
  bind(READ, "Down ^Down", function () { st.scroll++; });
  bind(READ, "PgUp", function () { st.scroll = Math.max(0, st.scroll - (bodyH() - 1)); });
  bind(READ, "PgDn", function () { st.scroll += bodyH() - 1; });
  bind(READ, "Home", function () { st.scroll = 0; });
  bind(READ, "End", function () { st.scroll = Math.max(0, st.lines.length - bodyH()); });
  bind(READ, "Enter", function () { // листать дальше, в конце — следующее письмо
    if (st.scroll + bodyH() < st.lines.length) st.scroll += bodyH() - 1;
    else READ.Right();
  });
  bind(READ, "Esc A @A ^F1", function () { st.view = "areas"; loadAreas(st.area.tag); });
  bind(READ, "L @L F9", function () { st.listSel = st.cur; st.view = "list"; });
  bind(READ, "Ins E @E", function () { compose("new"); });
  bind(READ, "R @R F3", function () { compose("reply"); });
  bind(READ, "Q @Q F4", function () { compose("quoted"); });
  bind(READ, "G @G", function () { compose("comment"); });
  bind(READ, "N @N F5 B @B", function () { // ответ в другой области
    menu(tr("Ответить в область"), st.areas.filter(function (a) { return a.type === "net" || a.type === "echo" || a.type === "local"; })
      .map(function (a) { return [pad(a.tag, 24) + " " + (a.desc || ""), function () { compose("quoted", a); }]; }));
  });
  bind(READ, "D @D Del", function () {
    var h = st.msgs[st.cur];
    if (!h) return;
    confirmBox(tr("Удалить письмо {0}?", msgLabel(h.num)), function () {
      api("POST", "/api/mail/delete", { area: st.area.tag, num: h.num }).then(function () {
        st.msgs.splice(st.cur, 1);
        flash(tr("Письмо удалено"));
        if (!st.msgs.length) { st.msg = null; draw(); return; }
        showMsg(Math.min(st.cur, st.msgs.length - 1));
      }).catch(fail);
    }, null, true);
  });
  bind(READ, "K @K ^F6 V @V ^F5", function () { st.kludges = !st.kludges; buildLines(); });
  // Alt+Y занят отправкой почты (как в консольной настройке узла).
  bind(READ, "Y ^F4", function () { st.realNum = !st.realNum; });
  bind(READ, "+ ^Right", function () { var h = st.msgs[st.cur]; goNum(h && h.reply1st, tr("Ответов нет")); });
  bind(READ, "- ^Left", function () { var h = st.msgs[st.cur]; goNum(h && h.replyTo, tr("Это не ответ")); });
  bind(READ, "*", function () { var h = st.msgs[st.cur]; goNum(h && h.replyNext, tr("Следующего ответа нет")); });
  bind(READ, "^G", function () {
    prompt(tr("Перейти к письму номер:"), function (v) {
      var n = parseInt(v, 10);
      if (!n) return;
      var i = st.realNum ? indexOfNum(n) : n - 1;
      if (i < 0 || i >= st.msgs.length) return flash(tr("Нет письма {0}", v));
      showMsg(i);
    });
  });
  bind(READ, "^N", function () { nextArea(1); });
  bind(READ, "^P", function () { nextArea(-1); });

  function goNum(n, msg) {
    if (!n) return flash(msg);
    var i = indexOfNum(n);
    if (i < 0) return flash(tr("Письмо {0} не найдено", n));
    showMsg(i);
  }
  function nextArea(dir) {
    var i = st.areaSel + dir;
    if (i < 0 || i >= st.areas.length) return flash(tr("Областей больше нет"));
    openArea(i);
  }

  bind(LIST, "Up ^PgUp", function () { st.listSel = Math.max(0, st.listSel - 1); });
  bind(LIST, "Down ^PgDn", function () { st.listSel = Math.min(st.msgs.length - 1, st.listSel + 1); });
  bind(LIST, "Home", function () { st.listSel = 0; });
  bind(LIST, "End", function () { st.listSel = st.msgs.length - 1; });
  bind(LIST, "PgUp", function () { st.listSel = Math.max(0, st.listSel - (S.rows - 5)); });
  bind(LIST, "PgDn", function () { st.listSel = Math.min(st.msgs.length - 1, st.listSel + (S.rows - 5)); });
  bind(LIST, "Enter", function () { st.view = "reader"; showMsg(st.listSel); });
  bind(LIST, "Esc", function () { st.view = "reader"; });

  function modalKey(e, k) {
    var m = st.modal;
    if (m.kind === "menu") {
      if (k === "Up") m.sel = Math.max(0, m.sel - 1);
      else if (k === "Down") m.sel = Math.min(m.items.length - 1, m.sel + 1);
      else if (k === "Home") m.sel = 0;
      else if (k === "End") m.sel = m.items.length - 1;
      else if (k === "PgUp") m.sel = Math.max(0, m.sel - 10);
      else if (k === "PgDn") m.sel = Math.min(m.items.length - 1, m.sel + 10);
      else if (k === "Enter") { var it = m.items[m.sel]; closeModal(false); it[1](); return; }
      else if (k === "Esc") { closeModal(); return; }
      else return;
    } else if (m.kind === "confirm") {
      if (k === "Left" || k === "Right" || k === "Tab") m.sel = 1 - m.sel;
      else if (k === "Y" || (k === "Enter" && m.sel === 0)) { closeModal(false); m.yes(); return; }
      else if (k === "N" || k === "Esc" || (k === "Enter" && m.sel === 1)) { closeModal(); if (m.no) m.no(); return; }
      else return;
    } else if (m.kind === "text") {
      if (k === "Up") m.top = Math.max(0, m.top - 1);
      else if (k === "Down") m.top++;
      else if (k === "PgUp") m.top = Math.max(0, m.top - 10);
      else if (k === "PgDn") m.top += 10;
      else if (k === "Esc" || k === "Enter" || k === "F1") { closeModal(); return; }
      else return;
    } else if (m.kind === "prompt") {
      if (k === "Enter") { var v = promptEl.value; closeModal(); m.done(v); return; }
      if (k === "Esc") { closeModal(); return; }
      return "pass";
    }
    draw();
  }

  function editorKey(e, k) {
    var inHeader = document.activeElement === edTo || document.activeElement === edAddr || document.activeElement === edSubj;
    if (k === "^Z" || k === "F2" || k === "@S") return saveMsg(), true;
    if (k === "Esc" || k === "@X" || k === "@F4") return editorMenu(), true;
    if (k === "F10" || k === "#F10" || k === "@L") return lookup(), true;
    if (k === "@Y") return sendMail(), true;
    if (k === "F1") return help(), true;
    if (inHeader) {
      var attrKey = { "@P": "Pvt", "@C": "Cra", "@K": "K/s", "@H": "Hld", "@D": "Dir", "@I": "Imm", "@F": "Frq" }[k];
      if (attrKey) return toggleAttr(attrKey), true;
      if (k === "Enter" || k === "Tab" || k === "Down") {
        var order = [edTo].concat(st.editor.area.type === "net" ? [edAddr] : []).concat([edSubj, edBody]);
        var i = order.indexOf(document.activeElement);
        // Нетмейл без адреса — Enter в поле «Кому» ищет в нодлисте.
        if (k === "Enter" && document.activeElement === edTo && st.editor.area.type === "net" && !edAddr.value.trim()) {
          lookup();
          return true;
        }
        var next = order[i + 1];
        if (next === edBody) enterBody(); else next.focus();
        return true;
      }
      if (k === "#Tab" || k === "Up") {
        var order2 = [edTo].concat(st.editor.area.type === "net" ? [edAddr] : []).concat([edSubj]);
        var j = order2.indexOf(document.activeElement);
        if (j > 0) order2[j - 1].focus();
        return true;
      }
      return false;
    }
    if (k === "@H") { edTo.focus(); return true; }
    if (k === "Tab") { // табуляция в тексте
      var s = edBody.selectionStart;
      edBody.setRangeText("        ".slice(0, 8 - (s - edBody.value.lastIndexOf("\n", s - 1) - 1) % 8), s, edBody.selectionEnd, "end");
      return true;
    }
    if (k === "^Y" || k === "@D") { // удалить строку
      var v = edBody.value, p = edBody.selectionStart;
      var a = v.lastIndexOf("\n", p - 1) + 1, b = v.indexOf("\n", p);
      b = b < 0 ? v.length : b + 1;
      edBody.setRangeText("", a, b, "start");
      return true;
    }
    return false;
  }

  document.addEventListener("keydown", function (e) {
    if (e.metaKey) return; // Cmd на Mac — браузеру (копирование и т. п.)
    var k = keyName(e);
    if (!k) return;
    if (st.modal) {
      if (modalKey(e, k) !== "pass") e.preventDefault();
      return;
    }
    if (st.view === "editor") {
      if (editorKey(e, k)) e.preventDefault();
      return;
    }
    var map = st.view === "areas" ? AREA : st.view === "reader" ? READ : LIST;
    var fn = map[k] || GLOBAL[k];
    if (!fn && st.view === "areas" && e.key.length === 1 && !e.ctrlKey && !e.altKey) {
      return quickSearch(e.key), e.preventDefault();
    }
    if (fn) {
      e.preventDefault();
      fn();
      draw();
    } else if (e.altKey || e.ctrlKey || /^F\d+$/.test(e.key)) {
      e.preventDefault();
    }
  });

  // Быстрый поиск области по первым буквам, как в GoldED+.
  function quickSearch(ch) {
    var now = Date.now();
    st.search = (now - st.searchTime < 1500 ? st.search : "") + ch.toLowerCase();
    st.searchTime = now;
    for (var i = 0; i < st.areas.length; i++) {
      if (st.areas[i].tag.toLowerCase().indexOf(st.search) === 0 ||
          (st.areas[i].desc || "").toLowerCase().indexOf(st.search) === 0) {
        st.areaSel = i;
        break;
      }
    }
    st.flash = tr("Поиск: {0}", st.search);
    draw();
  }

  // ── Отправка, помощь, меню ──────────────────────────────────────
  function sendMail() {
    if (!st.info.canSend) return flash(tr("Отправка не настроена (параметр -send-cmd)"));
    textWindow(tr("Отправка почты"), [tr("Экспорт, упаковка и сеанс с аплинком…")]);
    api("POST", "/api/mail/send").then(function (r) {
      var lines = (r.output || "").replace(/\r/g, "").split("\n");
      if (r.error) lines.push("", tr("Ошибка: {0}", tr(r.error)));
      if (st.modal && st.modal.kind === "text") { st.modal.lines = lines; st.modal.top = Math.max(0, lines.length - (S.rows - 6)); }
      draw();
      loadAreas(st.area ? st.area.tag : null);
    }).catch(function (e) {
      if (st.modal) st.modal.lines = [tr("Ошибка: {0}", e.message)];
      draw();
    });
  }

  function help() {
    var common = ["Alt+Y      отправить почту (экспорт, упаковка, сеанс с аплинком)",
      "Alt+X      выход", "F12        меню WebDed+ (шрифт, язык, консоль, выход)", ""];
    var byView = {
      areas: ["СПИСОК ОБЛАСТЕЙ", "Enter, →   открыть область", "Tab        следующая область с новыми",
        "Ins        новое письмо в область", "Alt+C      отметить всё прочитанным", "Alt+S      пересканировать",
        "Буквы     быстрый поиск по имени"],
      reader: ["ЧТЕНИЕ", "← →        предыдущее / следующее письмо", "Alt+→, Alt+U  следующее непрочитанное",
        "↑ ↓ PgUp PgDn Home End  прокрутка", "Enter      дальше / следующее письмо", "< >        первое / последнее",
        "Ctrl+G     перейти к номеру", "+ -  *     ответы / исходное / следующий ответ", "L, F9      список писем",
        "Ins, E     новое письмо", "R, F3      ответ без цитаты", "Q, F4      ответ с цитатой", "G          комментарий",
        "N, F5      ответ в другой области (например, нетмейлом)", "D, Del     удалить", "K, V       показать клуджи",
        "Y          настоящие номера писем", "Ctrl+N/P   следующая / предыдущая область", "Esc        к списку областей"],
      list: ["СПИСОК ПИСЕМ", "Enter      читать", "Esc        назад"],
      editor: ["РЕДАКТОР", "Ctrl+Z, F2, Alt+S  сохранить", "Esc        меню (сохранить / выбросить)",
        "F10        поиск в нодлисте", "Enter, Tab следующее поле", "Alt+H      к заголовку",
        "Alt+P/C/K/H/D/I  атрибуты нетмейла: Pvt/Crash/Kill/Hold/Direct/Imm", "Ctrl+Y     удалить строку"]
    };
    textWindow(tr("Помощь — WebDed+"), (byView[st.view] || []).concat([""]).concat(common).map(function (l) { return tr(l); }));
  }

  function webdedMenu() {
    menu("WebDed+", [
      [tr("Шрифт крупнее"), function () { setFont(settings.fontSize + 1); }],
      [tr("Шрифт мельче"), function () { setFont(settings.fontSize - 1); }],
      [tr("Язык: English"), function () { window.WebDedI18n.setLang(window.WebDedI18n.lang === "en" ? "ru" : "en"); }],
      [tr("Консоль (настоящий GoldED+ в терминале)"), function () { location.href = "/console"; }],
      [tr("Выход"), function () { document.getElementById("logout").submit(); }]
    ]);
  }
  function setFont(n) {
    settings.fontSize = Math.max(10, Math.min(40, n));
    try {
      var all = JSON.parse(localStorage.getItem("webded.settings") || "{}");
      all.fontSize = settings.fontSize;
      localStorage.setItem("webded.settings", JSON.stringify(all));
    } catch (e) {}
    relayout();
  }

  // ── Мышь ────────────────────────────────────────────────────────
  function cellAt(ev) {
    return { x: Math.floor(ev.clientX / S.cw), y: Math.floor(ev.clientY / S.ch) };
  }
  screenEl.addEventListener("click", function (ev) {
    if (st.modal) return;
    var c = cellAt(ev);
    if (st.view === "areas" && c.y >= 2 && c.y < S.rows - 2) {
      var k = st.areaTop + c.y - 2;
      if (k < st.areas.length) { if (k === st.areaSel) openArea(k); else { st.areaSel = k; draw(); } }
    } else if (st.view === "list" && c.y >= 2 && c.y < S.rows - 2) {
      var j = st.listTop + c.y - 2;
      if (j < st.msgs.length) { if (j === st.listSel) LIST.Enter(); else st.listSel = j; draw(); }
    }
  });
  screenEl.addEventListener("wheel", function (ev) {
    if (st.modal) return;
    var d = ev.deltaY > 0 ? 3 : -3;
    if (st.view === "reader") st.scroll = Math.max(0, st.scroll + d);
    else if (st.view === "areas") st.areaSel = Math.max(0, Math.min(st.areas.length - 1, st.areaSel + Math.sign(d)));
    else if (st.view === "list") st.listSel = Math.max(0, Math.min(st.msgs.length - 1, st.listSel + Math.sign(d)));
    draw();
    ev.preventDefault();
  }, { passive: false });

  // ── Запуск ──────────────────────────────────────────────────────
  function relayout() {
    measure();
    if (st.view === "reader") buildLines();
    draw();
  }
  window.addEventListener("resize", relayout);
  setInterval(function () { if (!st.modal || st.modal.kind !== "prompt") draw(); }, 1000);
  // Новая почта: раз в минуту пересчитываем области, пока открыт их список.
  setInterval(function () { if (st.view === "areas" && !st.modal) loadAreas(st.areas[st.areaSel] && st.areas[st.areaSel].tag); }, 60000);

  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(function () {});

  document.fonts.load(settings.fontSize + 'px "Terminus"').catch(function () {}).then(function () {
    measure();
    clear();
    render();
    return api("GET", "/api/mail/info");
  }).then(function (info) {
    st.info = info;
    return loadAreas();
  }).catch(fail);

  // Для отладки и тестов.
  window.__webded = { st: st, draw: draw };
})();

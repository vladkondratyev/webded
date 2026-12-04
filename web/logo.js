// Логотип WebDed+: контурные строчные буквы в стиле заставок консольных
// программ DOS. Каждая буква — пиксельная сетка; рисуется только контур
// закрашенных клеток, поэтому штрихи выглядят двойной линией.
(function (root) {
  "use strict";

  // '#' — закрашенная клетка. Высота 10 строк: 0–3 — выносные, 4–9 — основная часть.
  var GLYPHS = {
    w: ["", "", "", "",
        "#..#..#",
        "#..#..#",
        "#..#..#",
        "#..#..#",
        "#..#..#",
        "#######"],
    e: ["", "", "", "",
        "######",
        "#....#",
        "######",
        "#.....",
        "#.....",
        "######"],
    b: ["#.....",
        "#.....",
        "#.....",
        "#.....",
        "######",
        "#....#",
        "#....#",
        "#....#",
        "#....#",
        "######"],
    d: [".....#",
        ".....#",
        ".....#",
        ".....#",
        "######",
        "#....#",
        "#....#",
        "#....#",
        "#....#",
        "######"],
    "+": ["", "", "", "", "",
        ".#.",
        "###",
        ".#.",
        "",
        ""]
  };

  function cellsOf(text) {
    var cells = {}, x = 0;
    text.split("").forEach(function (ch) {
      var g = GLYPHS[ch];
      var w = 0;
      g.forEach(function (row) { w = Math.max(w, row.length); });
      g.forEach(function (row, y) {
        for (var i = 0; i < row.length; i++) if (row[i] === "#") cells[(x + i) + "," + y] = true;
      });
      x += w + 1;
    });
    return { cells: cells, width: x - 1, height: 10 };
  }

  // Рисует логотип. opts: {cell: размер клетки, color, text, lines: [строки подписи],
  // font, textColor, frame}
  function draw(canvas, opts) {
    opts = opts || {};
    var cw = opts.cell || 12, ch = Math.round((opts.cell || 12) * 1.25);
    var color = opts.color || "#aaaa00";
    var lg = cellsOf(opts.text || "webded+");
    var font = opts.font || '16px "Terminus", monospace';
    var lines = opts.lines || [];
    var pad = cw;
    var lineH = parseInt(font, 10) + 2;
    var ctx = canvas.getContext("2d");
    ctx.font = font;
    var textW = 0;
    lines.forEach(function (l) { textW = Math.max(textW, ctx.measureText(l).width); });

    var logoW = lg.width * cw, logoH = lg.height * ch;
    var W = Math.ceil(pad * 2 + Math.max(logoW, textW)), H = Math.ceil(pad * 2 + logoH + (lines.length ? lineH * lines.length + ch : 0));
    var dpr = opts.scale || window.devicePixelRatio || 1;
    canvas.width = W * dpr;
    canvas.height = H * dpr;
    canvas.style.width = W + "px";
    canvas.style.height = H + "px";
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = opts.background || "#000";
    ctx.fillRect(0, 0, W, H);

    if (opts.frame) {
      ctx.strokeStyle = opts.frame;
      ctx.lineWidth = 1;
      ctx.strokeRect(2.5, 2.5, W - 5, H - 5);
      ctx.strokeRect(5.5, 5.5, W - 11, H - 11);
    }

    // Контур: ребро клетки рисуется, если по другую сторону пусто.
    ctx.strokeStyle = color;
    ctx.lineWidth = Math.max(1, Math.round(cw / 6));
    ctx.lineCap = "square";
    var ox = pad, oy = pad;
    ctx.beginPath();
    Object.keys(lg.cells).forEach(function (k) {
      var p = k.split(","), x = +p[0], y = +p[1];
      var x0 = ox + x * cw, y0 = oy + y * ch, x1 = x0 + cw, y1 = y0 + ch;
      if (!lg.cells[x + "," + (y - 1)]) { ctx.moveTo(x0, y0); ctx.lineTo(x1, y0); }
      if (!lg.cells[x + "," + (y + 1)]) { ctx.moveTo(x0, y1); ctx.lineTo(x1, y1); }
      if (!lg.cells[(x - 1) + "," + y]) { ctx.moveTo(x0, y0); ctx.lineTo(x0, y1); }
      if (!lg.cells[(x + 1) + "," + y]) { ctx.moveTo(x1, y0); ctx.lineTo(x1, y1); }
    });
    ctx.stroke();

    // Подпись справа под логотипом, как в заставке.
    ctx.fillStyle = opts.textColor || "#ffffff";
    ctx.font = font;
    ctx.textBaseline = "top";
    lines.forEach(function (l, i) {
      var w = ctx.measureText(l).width;
      ctx.fillText(l, W - pad - w, pad + logoH + ch / 2 + i * lineH);
    });
  }

  root.WebDedLogo = { draw: draw };
})(window);

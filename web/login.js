(function () {
  var e = new URLSearchParams(location.search).get("e");
  var msg = { bad: "Неверный пароль.", locked: "Слишком много попыток. Подождите 5 минут." }[e];
  if (msg) {
    var el = document.getElementById("err");
    el.textContent = msg;
    el.hidden = false;
  }
  document.fonts.load('16px "Terminus"').catch(function () {}).then(function () {
    var c = document.getElementById("logo");
    var cell = Math.max(4, Math.min(10, Math.floor(window.innerWidth / 80)));
    WebDedLogo.draw(c, { cell: cell, color: "#aaaa00", font: '16px "Terminus", monospace',
      lines: ["GoldED+ в браузере"], textColor: "#aaaaaa" });
  });
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(function () {});
})();

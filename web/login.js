(function () {
  var e = new URLSearchParams(location.search).get("e");
  var msg = { bad: "Неверный пароль.", locked: "Слишком много попыток. Подождите 5 минут." }[e];
  if (msg) {
    var el = document.getElementById("err");
    el.textContent = msg;
    el.hidden = false;
  }
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(function () {});
})();

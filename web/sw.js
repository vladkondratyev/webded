// Минимальный service worker: нужен браузеру, чтобы предложить
// установить WebDed как приложение. Ничего не кеширует — все запросы
// идут на сервер.
self.addEventListener("install", function () { self.skipWaiting(); });
self.addEventListener("activate", function (e) { e.waitUntil(self.clients.claim()); });
self.addEventListener("fetch", function () {});

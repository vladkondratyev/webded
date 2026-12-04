// Переводы интерфейса WebDed+. Ключ — русский текст, значение — английский.
// tr("Письмо #{0} сохранено", 5) подставляет аргументы в {0}, {1}…
// Язык хранится в localStorage (webded.lang); по умолчанию — язык браузера.
(function () {
  var KEY = "webded.lang";
  var lang;
  try { lang = localStorage.getItem(KEY); } catch (e) {}
  if (lang !== "ru" && lang !== "en") {
    lang = /^ru|^uk|^be/i.test(navigator.language || "") ? "ru" : "en";
  }

  var EN = {
    // Вход
    "WebDed+ — вход": "WebDed+ — sign in",
    "GoldED+ в браузере": "GoldED+ in your browser",
    "Пароль:": "Password:",
    "[ Войти ]": "[ Sign in ]",
    "Неверный пароль.": "Wrong password.",
    "Слишком много попыток. Подождите 5 минут.": "Too many attempts. Wait 5 minutes.",

    // Почта: общие
    "нужно войти заново": "please sign in again",
    "ошибка {0}": "error {0}",
    "Ошибка: {0}": "Error: {0}",
    "нет областей": "no areas",
    "Открываю {0}…": "Opening {0}…",
    "В области нет сообщений. Ins — написать новое, Esc — к списку областей.":
      "No messages in this area. Ins — write a new one, Esc — back to areas.",
    "{0} — список сообщений": "{0} — message list",
    "Enter — читать, Esc — назад": "Enter — read, Esc — back",
    "Нет письма для ответа": "No message to reply to",
    "Ctrl+Z/F2 — сохранить · Esc — меню": "Ctrl+Z/F2 — save · Esc — menu",
    " · F10 — нодлист · Alt+P/C/K/H/D — атрибуты": " · F10 — nodelist · Alt+P/C/K/H/D — attributes",
    "Укажите получателя": "Enter the recipient",
    "Укажите адрес получателя (F10 — поиск в нодлисте)": "Enter the recipient's address (F10 — nodelist lookup)",
    "Письмо #{0} сохранено в {1}": "Message #{0} saved in {1}",
    ". Alt+Y — отправить": ". Alt+Y — send",
    "Письмо": "Message",
    "Сохранить": "Save",
    "Выбросить": "Discard",
    "Выбросить письмо?": "Discard this message?",
    "Продолжить": "Continue",
    "Введите имя или адрес для поиска": "Type a name or address to look up",
    "В нодлисте не найдено: {0}": "Not found in nodelist: {0}",
    "Нодлист: {0}": "Nodelist: {0}",
    " Да ": " Yes ",
    " Нет ": " No ",
    " Esc — закрыть ": " Esc — close ",
    "Выйти из WebDed+?": "Quit WebDed+?",
    "Нет областей с новыми письмами": "No areas with new mail",
    "Области пересканированы": "Areas rescanned",
    "Отметить все письма в {0} прочитанными?": "Mark all messages in {0} as read?",
    "Это первое письмо": "This is the first message",
    "Это последнее письмо": "This is the last message",
    "Непрочитанных писем больше нет": "No more unread messages",
    "Непрочитанных писем раньше нет": "No earlier unread messages",
    "Ответить в область": "Reply in area",
    "Удалить письмо {0}?": "Delete message {0}?",
    "Письмо удалено": "Message deleted",
    "Ответов нет": "No replies",
    "Это не ответ": "Not a reply",
    "Следующего ответа нет": "No next reply",
    "Перейти к письму номер:": "Go to message number:",
    "Нет письма {0}": "No message {0}",
    "Письмо {0} не найдено": "Message {0} not found",
    "Областей больше нет": "No more areas",
    "Поиск: {0}": "Search: {0}",
    "Отправка не настроена (параметр -send-cmd)": "Sending is not configured (-send-cmd option)",
    "Отправка почты": "Sending mail",
    "Экспорт, упаковка и сеанс с аплинком…": "Export, packing and session with the uplink…",
    "Помощь — WebDed+": "Help — WebDed+",
    "Шрифт крупнее": "Larger font",
    "Шрифт мельче": "Smaller font",
    "Консоль (настоящий GoldED+ в терминале)": "Console (real GoldED+ in a terminal)",
    "Выход": "Quit",
    "Язык: English": "Language: Русский",

    // Почта: помощь
    "Alt+Y      отправить почту (экспорт, упаковка, сеанс с аплинком)": "Alt+Y      send mail (export, pack, session with the uplink)",
    "Alt+X      выход": "Alt+X      quit",
    "F12        меню WebDed+ (шрифт, язык, консоль, выход)": "F12        WebDed+ menu (font, language, console, quit)",
    "СПИСОК ОБЛАСТЕЙ": "AREA LIST",
    "Enter, →   открыть область": "Enter, →   open area",
    "Tab        следующая область с новыми": "Tab        next area with new mail",
    "Ins        новое письмо в область": "Ins        new message in this area",
    "Alt+C      отметить всё прочитанным": "Alt+C      mark all as read",
    "Alt+S      пересканировать": "Alt+S      rescan",
    "Буквы     быстрый поиск по имени": "Letters    quick search by name",
    "ЧТЕНИЕ": "READER",
    "← →        предыдущее / следующее письмо": "← →        previous / next message",
    "Alt+→, Alt+U  следующее непрочитанное": "Alt+→, Alt+U  next unread",
    "↑ ↓ PgUp PgDn Home End  прокрутка": "↑ ↓ PgUp PgDn Home End  scroll",
    "Enter      дальше / следующее письмо": "Enter      page down / next message",
    "< >        первое / последнее": "< >        first / last",
    "Ctrl+G     перейти к номеру": "Ctrl+G     go to number",
    "+ -  *     ответы / исходное / следующий ответ": "+ -  *     replies / original / next reply",
    "L, F9      список писем": "L, F9      message list",
    "Ins, E     новое письмо": "Ins, E     new message",
    "R, F3      ответ без цитаты": "R, F3      reply without quote",
    "Q, F4      ответ с цитатой": "Q, F4      reply with quote",
    "G          комментарий": "G          comment",
    "N, F5      ответ в другой области (например, нетмейлом)": "N, F5      reply in another area (e.g. by netmail)",
    "D, Del     удалить": "D, Del     delete",
    "K, V       показать клуджи": "K, V       show kludges",
    "Y          настоящие номера писем": "Y          real message numbers",
    "Ctrl+N/P   следующая / предыдущая область": "Ctrl+N/P   next / previous area",
    "Esc        к списку областей": "Esc        back to area list",
    "СПИСОК ПИСЕМ": "MESSAGE LIST",
    "Enter      читать": "Enter      read",
    "Esc        назад": "Esc        back",
    "РЕДАКТОР": "EDITOR",
    "Ctrl+Z, F2, Alt+S  сохранить": "Ctrl+Z, F2, Alt+S  save",
    "Esc        меню (сохранить / выбросить)": "Esc        menu (save / discard)",
    "F10        поиск в нодлисте": "F10        nodelist lookup",
    "Enter, Tab следующее поле": "Enter, Tab next field",
    "Alt+H      к заголовку": "Alt+H      back to header",
    "Alt+P/C/K/H/D/I  атрибуты нетмейла: Pvt/Crash/Kill/Hold/Direct/Imm": "Alt+P/C/K/H/D/I  netmail attributes: Pvt/Crash/Kill/Hold/Direct/Imm",
    "Ctrl+Y     удалить строку": "Ctrl+Y     delete line",

    // Ответы сервера
    "неверный запрос": "bad request",
    "не указан получатель": "recipient is missing",
    "слишком длинное имя (до 35) или тема (до 71 символа)": "name too long (max 35) or subject too long (max 71)",
    "команда отправки не настроена (-send-cmd)": "send command is not configured (-send-cmd)",
    "запрос не с этой страницы": "request not from this page",
    "не JAM": "not JAM",
    "нет такого файла": "no such file",
    "файл изменён на сервере после открытия — откройте его заново": "the file changed on the server after opening — reopen it",
    "в тексте есть символы, которых нет в кодировке файла": "the text has characters that the file's charset can't encode",
    "запись не удалась": "write failed",
    "новый пароль должен быть не короче 8 символов": "the new password must be at least 8 characters",
    "текущий пароль неверен": "the current password is wrong",
    "слишком много попыток, подождите 5 минут": "too many attempts, wait 5 minutes",

    // Консоль (терминал) и её настройки
    "WebDed+ — консоль": "WebDed+ — console",
    "Соединение потеряно.": "Connection lost.",
    "Enter — переподключиться · GoldED+ продолжает работать на сервере": "Enter — reconnect · GoldED+ keeps running on the server",
    "Почта WebDed+ (веб-интерфейс)": "WebDed+ mail (web interface)",
    "Настройки WebDed+": "WebDed+ settings",
    "Полный экран: браузер не перехватывает клавиши (выход — удерживать Esc)": "Full screen: the browser doesn't grab keys (hold Esc to leave)",
    "Выйти из WebDed+": "Sign out of WebDed+",
    "╡ Настройки WebDed+ ╞": "╡ WebDed+ settings ╞",
    "Экран": "Screen",
    "Конфиги": "Configs",
    "Пароль": "Password",
    "Закрыть (Esc)": "Close (Esc)",
    "Размер шрифта": "Font size",
    "Палитра": "Palette",
    "VGA (как в DOS-консоли)": "VGA (like the DOS console)",
    "Консоль Linux": "Linux console",
    "Янтарный монитор": "Amber monitor",
    "Зелёный монитор": "Green monitor",
    "Размер экрана": "Screen size",
    "По размеру окна": "Fit to window",
    "Курсор": "Cursor",
    "Подчёркивание": "Underline",
    "Блок": "Block",
    "Черта": "Bar",
    "мигающий курсор": "blinking cursor",
    "Option на Mac работает как Alt": "Option on Mac acts as Alt",
    "Эти настройки хранятся в этом браузере.": "These settings are stored in this browser.",
    "Язык": "Language",
    "[ Открыть заново ]": "[ Reopen ]",
    "[ Сохранить ]": "[ Save ]",
    "Текущий пароль": "Current password",
    "Новый пароль": "New password",
    "Ещё раз": "Repeat",
    "[ Сменить пароль ]": "[ Change password ]",
    "[ Выйти на других устройствах ]": "[ Sign out other devices ]",
    "Сеанс GoldED+ отключён (вход с другого места или выход из программы).": "GoldED+ session closed (signed in elsewhere or the program exited).",
    "Нет связи с сервером.": "No connection to the server.",
    "Изменения в файле не сохранены. Закрыть?": "The file has unsaved changes. Close?",
    "Нет файлов для правки. Добавьте их параметром -edit при запуске WebDed.": "No files to edit. Add them with the -edit option when starting WebDed.",
    "Открыт {0}. Ctrl+S — сохранить.": "Opened {0}. Ctrl+S — save.",
    "Сохранить {0}?": "Save {0}?",
    "\nПосле сохранения GoldED+ будет перезапущен.": "\nGoldED+ will be restarted after saving.",
    "Сохранено. Резервная копия: {0}": "Saved. Backup: {0}",
    "\nКоманда после сохранения завершилась с ошибкой: {0}": "\nThe after-save command failed: {0}",
    "Изменения не сохранены. Открыть другой файл?": "Changes are not saved. Open another file?",
    "Отбросить несохранённые изменения?": "Discard unsaved changes?",
    "Новый пароль должен быть не короче 8 символов.": "The new password must be at least 8 characters.",
    "Новые пароли не совпадают.": "The new passwords don't match.",
    "Проверка…": "Checking…"
  };

  // Ответы сервера с переменной частью.
  var PATTERNS = [
    [/^нет области "(.*)"$/, 'no area "$1"'],
    [/^область (.*) не в формате JAM$/, "area $1 is not in JAM format"],
    [/^адрес получателя: (.*)$/, "recipient address: $1"],
    [/^адрес узла: (.*)$/, "node address: $1"],
    [/^не удалось перекодировать: (.*)$/, "charset conversion failed: $1"],
    [/^резервная копия: (.*)$/, "backup: $1"]
  ];

  function lookup(s) {
    if (lang !== "en" || !s) return s;
    if (Object.prototype.hasOwnProperty.call(EN, s)) return EN[s];
    for (var i = 0; i < PATTERNS.length; i++) {
      if (PATTERNS[i][0].test(s)) return s.replace(PATTERNS[i][0], PATTERNS[i][1]);
    }
    return s;
  }

  function tr(s) {
    var args = arguments;
    var out = lookup(String(s));
    return args.length < 2 ? out : out.replace(/\{(\d)\}/g, function (m, i) {
      var v = args[+i + 1];
      return v === undefined ? m : String(v);
    });
  }

  // Переводит статичный текст страницы: текстовые узлы, title,
  // aria-label, placeholder и заголовок окна.
  function translateDOM(root) {
    if (lang !== "en") return;
    var walker = document.createTreeWalker(root || document.body, NodeFilter.SHOW_TEXT);
    var n;
    while ((n = walker.nextNode())) {
      var t = n.nodeValue.trim();
      if (t && lookup(t) !== t) n.nodeValue = n.nodeValue.replace(t, lookup(t));
    }
    (root || document).querySelectorAll("[title],[aria-label],[placeholder]").forEach(function (el) {
      ["title", "aria-label", "placeholder"].forEach(function (a) {
        if (el.hasAttribute(a)) el.setAttribute(a, lookup(el.getAttribute(a)));
      });
    });
    document.title = lookup(document.title);
  }

  function setLang(l) {
    try { localStorage.setItem(KEY, l); } catch (e) {}
    location.reload();
  }

  document.documentElement.lang = lang;
  window.WebDedI18n = { lang: lang, tr: tr, setLang: setLang, translateDOM: translateDOM };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { translateDOM(); });
  } else {
    translateDOM();
  }
})();

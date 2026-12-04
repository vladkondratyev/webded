# WebDed+ — почта Fidonet в браузере в стиле GoldED+

<p align="center"><img src="docs/logo.png" alt="WebDed+" width="672"></p>

WebDed+ — веб-редактор почты Fidonet, который выглядит и управляется как [GoldED+](https://golded-plus.sourceforge.net/): тот же текстовый экран, те же цвета и те же клавиши. Он не запускает GoldED+. Фронтенд рисует экран в браузере, а бэкенд на Go сам читает и пишет базы сообщений JAM узла.

- **Общие базы с GoldED+ и HPT.** WebDed+ работает с теми же файлами `.jhr/.jdt/.jdx/.jlr`, блокирует их так же (`fcntl` на первый байт `.jhr`) и ведёт общий lastread: прочитанное в браузере считается прочитанным и в консольном GoldED+.
- **Настройки берутся из конфигов узла:** список областей — из fidoconfig (Husky), имя, адрес, Origin и шаблон письма — из `golded.cfg` и `golded.tpl`.
- **Письма совместимы с HPT:** `MSGID`, `REPLY`, `CHRS`, `TZUTC`, теарлайн и Origin; эхопочта отмечается в `echotosslog`, и `hpt scan` её экспортирует. Проверено на настоящем HPT 1.9.
- Интерфейс на русском и английском: переключатель RU/EN на странице входа, пункт в меню `F12` и в настройках консоли; выбор запоминается в браузере.
- Цвета и расположение как у GoldED+ на чёрном фоне: синие рамки, линии и курсор, тёмно-жёлтые заголовки, строка состояния белым по синему, окна в красной рамке; порядок областей как в GoldED+ (нетмейл, эхи с новой почтой, остальные по алфавиту, локальные).
- Вход по паролю, HTTPS (самоподписанный сертификат или Let's Encrypt, в том числе на IP; новый сертификат подхватывается без перезапуска), установка как приложения (PWA).

> WebDed+ — независимый проект, он не связан с авторами GoldED+ и не содержит их кода. Названия программ принадлежат их владельцам.

## Возможности

| Экран | Что умеет |
|---|---|
| Список областей | нетмейл, эхи, локальные, BAD, DUPE; число писем и непрочитанных; `>` у областей с новой почтой; быстрый поиск по буквам; «всё прочитано» |
| Чтение | заголовок (номер, от кого, кому, тема, адреса, даты, атрибуты), цитаты разными цветами, теарлайн и Origin, клуджи и SEEN-BY/PATH по `K`, цепочки ответов `+ - *`, перекодировка по `CHRS` (CP866, KOI8-R, UTF-8, CP1251, LATIN-1) |
| Список писем | от кого, кому, тема, дата; свои письма и непрочитанные выделены |
| Редактор | новое письмо, ответ, ответ с цитатой, комментарий, ответ в другой области; шаблон `golded.tpl` (`@pseudo`, `@ODate`, `@OName{I}{you}`, `@Quote`, `@CFName`…); поиск адреса в нодлисте; атрибуты нетмейла |
| Прочее | удаление писем, отправка почты по `Alt+Y` (команда `-send-cmd`), справка по `F1`, меню WebDed+ по `F12` |

## Клавиши

Раскладка как в стандартном `goldkeys.cfg` GoldED+. Буквенные команды работают и при русской раскладке.

| Где | Клавиши |
|---|---|
| Везде | `F1` помощь · `Alt+Y` отправить почту · `Alt+X` выход · `F12` меню WebDed+ |
| Области | `↑ ↓ PgUp PgDn Home End` · `Enter`/`→` открыть · `Tab` следующая с новыми · `Ins` новое письмо · `Alt+C` всё прочитано · `Alt+S` пересканировать · буквы — поиск |
| Чтение | `← →` письма · `Alt+→`/`Alt+U` следующее непрочитанное · `↑ ↓ PgUp PgDn Home End` прокрутка · `Enter` дальше · `< >` первое/последнее · `Ctrl+G` номер · `+ - *` цепочка ответов · `L`/`F9` список · `Ins`/`E` новое · `R`/`F3` ответ · `Q`/`F4` с цитатой · `G` комментарий · `N`/`F5` ответ в другой области · `D`/`Del` удалить · `K`/`V` клуджи · `Y` настоящие номера · `Ctrl+N/P` следующая/предыдущая область · `Esc` к областям |
| Редактор | `Ctrl+Z`/`F2`/`Alt+S` сохранить · `Esc` меню · `F10` нодлист · `Enter`/`Tab` следующее поле · `Alt+H` к заголовку · `Ctrl+Y` удалить строку · в заголовке нетмейла `Alt+P/C/K/H/D/I` — Pvt/Crash/Kill/Hold/Direct/Imm |

В Windows и Linux браузер оставляет себе `Ctrl+W`, `Ctrl+T` и `Ctrl+N`. В отдельном окне приложения (PWA) и в полноэкранном режиме перехватывается почти всё.

## Как устроено

```
Браузер: web/mail.js  ──HTTPS / JSON──▶  webded (Go)  ──▶  базы JAM, fidoconfig, golded.cfg, нодлист
                                              └─ hpt scan / ftn-send по Alt+Y
```

### Бэкенд (Go)

Один статический бинарник; фронтенд встроен через `go:embed`.

| Пакет / файл | Что делает |
|---|---|
| `internal/jam` | чтение и запись JAM: заголовки и подполя, текст, индекс, lastread (CRC32 имени в нижнем регистре, как в GoldED+), добавление письма, цепочки ответов (`ReplyTo`, `Reply1st`, `ReplyNext`), удаление, блокировка |
| `internal/config` | fidoconfig с `include` (области, `echotosslog`) и `golded.cfg` (`USERNAME`, `ADDRESS`, `ORIGIN` строкой или `@файлом`, `TEMPLATE`, `XLATEXPORT`, `NODEPATH`) |
| `internal/ftn` | кодировки по `CHRS`, адреса FTN, цитирование с инициалами (` IZ> `, ` IZ>> `), разворачивание шаблона `golded.tpl` |
| `internal/nodelist` | поиск по имени сисопа, названию станции или адресу в последнем `NODELIST.nnn` |
| `mail.go` | HTTP API почты |
| `auth.go`, `cert.go`, `api.go` | вход (bcrypt, блокировка IP), самоподписанный сертификат, настройки и смена пароля |
| `term.go` | запасной режим `/console`: настоящий GoldED+ в терминале xterm.js |

API (только после входа; изменяющие запросы — только со своей страницы, проверяются `Origin` и `X-WebDed: 1`):

| Запрос | Назначение |
|---|---|
| `GET /api/mail/info` | имя, адрес узла, версия, файл нодлиста |
| `GET /api/mail/areas` | области: число писем, непрочитанные, lastread |
| `GET /api/mail/list?area=` | заголовки писем области |
| `GET /api/mail/msg?area=&n=` | письмо: заголовок, строки текста в UTF-8, клуджи, SEEN-BY, PATH |
| `POST /api/mail/lastread` | отметить прочитанным до номера |
| `POST /api/mail/compose` | заготовка письма по шаблону (новое, ответ, с цитатой, комментарий) |
| `POST /api/mail/save` | записать письмо в базу (и в `echotosslog` для эх) |
| `POST /api/mail/delete` | пометить письмо удалённым |
| `POST /api/mail/send` | выполнить команду отправки (`-send-cmd`) |
| `GET /api/mail/nodelist?q=` | поиск в нодлисте |

### Фронтенд

Обычные HTML, CSS и JavaScript без сборки и без внешних CDN.

| Файл | Что делает |
|---|---|
| `web/mail.js`, `mail.css`, `index.html` | экран-сетка символов в 16 цветах VGA, экраны «области», «чтение», «список», «редактор», всплывающие окна, клавиши GoldED+ |
| `web/login.*`, `logo.js` | страница входа с логотипом |
| `web/i18n.js` | переводы интерфейса (русский, английский) и переключение языка |
| `web/console.html`, `app.js` | запасной режим: терминал xterm.js с настоящим GoldED+ |
| `web/fonts/` | шрифт [Terminus](https://terminus-font.sourceforge.net/) с кириллицей и псевдографикой |

## Установка

Нужен Linux-сервер с узлом на Husky (hpt) и базами JAM. GoldED+ для работы WebDed+ не нужен, но его `golded.cfg` и шаблон используются, если они есть.

### 1. Бинарник

Скачайте со страницы [Releases](../../releases):

```sh
curl -L -o /usr/local/bin/webded \
  https://github.com/vladkondratyev/webded/releases/latest/download/webded-linux-amd64
chmod 755 /usr/local/bin/webded
webded -version
```

Или соберите (Go 1.26+). На слабом сервере удобнее собрать у себя и скопировать:

```sh
git clone https://github.com/vladkondratyev/webded.git && cd webded
make test && make dist
scp dist/webded-linux-amd64 root@СЕРВЕР:/usr/local/bin/webded
```

### 2. Пароль

Запускайте от пользователя, которому принадлежат базы сообщений (в примере `ftn`):

```sh
install -d -o ftn -g ftn -m 700 /var/lib/webded
sudo -u ftn webded passwd -state /var/lib/webded
```

### 3. Служба systemd

```sh
cp deploy/webded.service /etc/systemd/system/
systemctl edit --full webded     # User, -hosts (IP сервера), пути к конфигам, -send-cmd
systemctl enable --now webded
journalctl -u webded -f
```

Если порт закрыт файрволом: `ufw allow 8443/tcp`.

### 4. Вход

Откройте `https://IP-СЕРВЕРА:8443`. Браузер один раз предупредит о самоподписанном сертификате. Чтобы предупреждения не было и работала установка как приложения, добавьте `/var/lib/webded/cert.pem` в доверенные:

- **macOS:** откройте файл в «Связке ключей» → сертификат WebDed → «Доверие» → «Всегда доверять»;
- **Windows:** `certutil -addstore -user Root webded.pem`;
- **Linux (Chrome):** Настройки → Безопасность → Управление сертификатами → Центры сертификации → Импорт.

Можно использовать сертификат Let's Encrypt, в том числе на IP-адрес (certbot 5.4+, профиль `shortlived`, срок около 6 дней). Пусть deploy-hook certbot копирует `fullchain.pem` и `privkey.pem` в `/var/lib/webded/cert.pem` и `key.pem` (владелец — пользователь службы). WebDed+ раз в 30 секунд проверяет файлы и подхватывает новый сертификат без перезапуска:

```sh
certbot certonly --webroot -w /var/www/letsencrypt --preferred-profile shortlived \
  --ip-address 192.0.2.10 --cert-name webded-ip \
  --deploy-hook 'install -o ftn -m 644 $RENEWED_LINEAGE/fullchain.pem /var/lib/webded/cert.pem; install -o ftn -m 600 $RENEWED_LINEAGE/privkey.pem /var/lib/webded/key.pem'
```

## Параметры

| Параметр | По умолчанию | Назначение |
|---|---|---|
| `-listen` | `:8443` | адрес и порт HTTPS |
| `-state` | `/var/lib/webded` | пароль, сертификат, счётчик MSGID |
| `-hosts` | — | IP и имена для самоподписанного сертификата |
| `-fidoconfig` | `/etc/ftn/config` | fidoconfig: список областей, `echotosslog` |
| `-golded-cfg` | `/var/spool/ftn/golded/golded.cfg` | имя, адрес, Origin, шаблон, путь к нодлисту |
| `-send-cmd` | — | команда для `Alt+Y`, например `/usr/local/bin/ftn-send` |
| `-cmd` | `/usr/local/bin/golded` | команда для запасного режима `/console` |
| `-edit` | — | файл, который можно править в настройках консоли; можно несколько раз |
| `-charset` | `koi8-r` | кодировка этих файлов |
| `-after-save` | — | команда после сохранения такого файла |
| `-insecure-http` | выкл. | HTTP без шифрования, только для отладки |
| `-version` | | показать версию |

`webded passwd -state КАТАЛОГ` задаёт пароль.

## Безопасность

- После входа доступна вся почта узла с правами пользователя службы. Не запускайте WebDed+ от root, выбирайте длинный пароль.
- После 5 неверных паролей IP блокируется на 5 минут. Сессии хранятся в памяти и сбрасываются при перезапуске.
- За обратным прокси WebDed+ видит IP прокси, и блокировка становится общей для всех.

## Разработка

```sh
make test   # vet и тесты: JAM, конфиги, шаблоны, нодлист, API почты, вход
go run . -insecure-http -listen 127.0.0.1:8080 -state ./tmp \
  -fidoconfig /путь/к/config -golded-cfg /путь/к/golded.cfg
```

## Лицензии

- WebDed+ — [MIT](LICENSE), включая логотип (`docs/logo.png`, рисуется `web/logo.js`).
- [xterm.js](https://github.com/xtermjs/xterm.js) и xterm-addon-fit — MIT, см. `web/vendor/LICENSE-*.txt`.
- [Terminus (TTF)](https://files.ax86.net/terminus-ttf/) — SIL Open Font License 1.1, см. `web/fonts/OFL-Terminus.txt`; шрифт без изменений.
- Go-библиотеки: creack/pty (MIT), gorilla/websocket (BSD-2-Clause), golang.org/x/crypto, x/term, x/text, x/sys (BSD-3-Clause).

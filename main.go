// WebDed: GoldED+ в браузере.
//
// WebDed не реализует GoldED+ заново. Он запускает настоящий GoldED+
// (команду /usr/local/bin/golded, которая подключается к сеансу screen
// "golded") в псевдотерминале и передаёт его в браузер через WebSocket.
// Поэтому интерфейс, клавиши, базы JAM, конфиги и нодлист те же, что
// при входе по SSH.
package main

import (
	"bufio"
	"crypto/tls"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

//go:embed web
var webFS embed.FS

var version = "dev"

type config struct {
	listen   string
	stateDir string
	command  string
	hosts    string
	insecure bool
	edit     multiFlag
	charset  string
	after    string
	fido     string
	golded   string
	sendCmd  string
}

// multiFlag — параметр, который можно указать несколько раз.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if len(os.Args) > 1 && os.Args[1] == "passwd" {
		setPassword(os.Args[2:])
		return
	}

	var cfg config
	flag.StringVar(&cfg.listen, "listen", ":8443", "адрес и порт HTTPS")
	flag.StringVar(&cfg.stateDir, "state", "/var/lib/webded", "каталог для пароля и сертификата")
	flag.StringVar(&cfg.command, "cmd", "/usr/local/bin/golded", "команда запуска GoldED+")
	flag.StringVar(&cfg.hosts, "hosts", "", "IP и имена для самоподписанного сертификата через запятую")
	flag.BoolVar(&cfg.insecure, "insecure-http", false, "работать по HTTP без TLS (только для отладки)")
	flag.Var(&cfg.edit, "edit", "файл, который можно править в настройках (можно указать несколько раз)")
	flag.StringVar(&cfg.charset, "charset", "koi8-r", "кодировка редактируемых файлов: koi8-r, koi8-u, cp866, cp1251, utf-8")
	flag.StringVar(&cfg.after, "after-save", "", "команда sh после сохранения файла (например, перезапуск GoldED+)")
	flag.StringVar(&cfg.fido, "fidoconfig", "/etc/ftn/config", "fidoconfig (Husky): список областей")
	flag.StringVar(&cfg.golded, "golded-cfg", "/var/spool/ftn/golded/golded.cfg", "golded.cfg: имя, адрес, Origin, шаблон")
	flag.StringVar(&cfg.sendCmd, "send-cmd", "", "команда «отправить почту» для Alt+Y (например /usr/local/bin/ftn-send)")
	showVersion := flag.Bool("version", false, "показать версию")
	flag.Parse()
	if *showVersion {
		fmt.Println("webded", version)
		return
	}

	enc, err := charsetByName(cfg.charset)
	if err != nil {
		log.Fatal(err)
	}

	passFile := filepath.Join(cfg.stateDir, "password")
	hash, err := os.ReadFile(passFile)
	if err != nil {
		log.Fatalf("нет пароля: %v\nзадайте его командой: webded passwd -state %s", err, cfg.stateDir)
	}
	auth := newAuth(strings.TrimSpace(string(hash)), !cfg.insecure)
	auth.passFile = passFile
	api := &api{auth: auth, files: cfg.edit, enc: enc, afterSave: cfg.after}
	mail := &mail{fidoPath: cfg.fido, goldedPath: cfg.golded, stateDir: cfg.stateDir, sendCmd: cfg.sendCmd}

	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           newHandler(auth, api, mail, cfg.command),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if cfg.insecure {
		log.Printf("WebDed слушает %s (HTTP, без шифрования!)", cfg.listen)
		log.Fatal(srv.ListenAndServe())
	}
	certs, err := newCertStore(cfg.stateDir, cfg.hosts)
	if err != nil {
		log.Fatalf("сертификат: %v", err)
	}
	srv.TLSConfig = &tls.Config{GetCertificate: certs.GetCertificate, MinVersion: tls.VersionTLS12}
	log.Printf("WebDed %s слушает %s (HTTPS)", version, cfg.listen)
	log.Fatal(srv.ListenAndServeTLS("", ""))
}

func newHandler(auth *auth, api *api, mail *mail, command string) http.Handler {
	static, _ := fs.Sub(webFS, "web")
	files := noCache(http.FileServerFS(static))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", serveFile(static, "login.html"))
	mux.HandleFunc("POST /login", auth.handleLogin)
	mux.HandleFunc("POST /logout", auth.handleLogout)
	// Без входа доступны только файлы, нужные странице входа и установке PWA.
	for _, p := range []string{"/fonts/", "/manifest.webmanifest", "/icon.svg", "/sw.js", "/login.css", "/login.js", "/logo.js", "/i18n.js"} {
		mux.Handle("GET "+p, files)
	}
	mux.Handle("GET /", auth.require(files))
	mux.Handle("GET /ws", auth.require(&termHandler{command: command}))
	api.routes(mux)
	if mail != nil {
		mail.routes(mux, auth)
	}
	mux.Handle("GET /console", auth.require(serveFile(static, "console.html")))
	return securityHeaders(mux)
}

func serveFile(fsys fs.FS, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, fsys, name)
	}
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}

// setPassword: webded passwd [-state DIR]. Читает пароль с терминала
// (дважды) или одну строку со стандартного ввода и сохраняет bcrypt-хеш.
func setPassword(args []string) {
	fl := flag.NewFlagSet("passwd", flag.ExitOnError)
	stateDir := fl.String("state", "/var/lib/webded", "каталог для пароля и сертификата")
	fl.Parse(args)

	var pw string
	if term.IsTerminal(int(syscall.Stdin)) {
		fmt.Fprint(os.Stderr, "Новый пароль WebDed: ")
		a, _ := term.ReadPassword(int(syscall.Stdin))
		fmt.Fprint(os.Stderr, "\nЕщё раз: ")
		b, _ := term.ReadPassword(int(syscall.Stdin))
		fmt.Fprintln(os.Stderr)
		if string(a) != string(b) {
			log.Fatal("пароли не совпадают")
		}
		pw = string(a)
	} else {
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		pw = strings.TrimRight(line, "\r\n")
	}
	if len(pw) < 8 {
		log.Fatal("пароль должен быть не короче 8 символов")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*stateDir, 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*stateDir, "password"), append(hash, '\n'), 0o600); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(os.Stderr, "Пароль сохранён. Перезапустите службу: systemctl restart webded")
}

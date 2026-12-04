package main

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/encoding/charmap"

	"github.com/vladkondratyev/webded/internal/jam"
)

func mailServer(t *testing.T) (*httptest.Server, *http.Client, string) {
	t.Helper()
	dir := t.TempDir()
	mb := filepath.Join(dir, "msgbase")
	os.MkdirAll(mb, 0o755)
	os.WriteFile(filepath.Join(dir, "config"), []byte(
		"sysop Vlad Kondratyev\naddress 2:5023/23\n"+
			"echotosslog "+filepath.Join(dir, "toss.log")+"\n"+
			"netmailarea NETMAIL "+mb+"/netmail -b jam\n"+
			"echoarea ru.test "+mb+"/ru.test -b jam -d \"Тест\"\n"), 0o644)
	koi := func(s string) []byte { b, _ := charmap.KOI8R.NewEncoder().String(s); return []byte(b) }
	os.WriteFile(filepath.Join(dir, "origins.txt"), koi("Калуга, тест\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "golded.tpl"), []byte(
		"Hello @pseudo!\n@New\n@Position\n@Quoted@ODate @OTime, @OName{I}{you} wrote to @DName{me}{you}:\n@Quoted@Position\n@Quote\n\n@CFName\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "golded.cfg"), koi(
		"USERNAME Vlad Kondratyev\nADDRESS 2:5023/23\nORIGIN @"+filepath.Join(dir, "origins.txt")+"\n"+
			"TEMPLATEPATH "+dir+"\nTEMPLATE golded.tpl \"Default\"\nXLATEXPORT CP866\n"), 0o644)

	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	au := newAuth(string(hash), false)
	ml := &mail{fidoPath: filepath.Join(dir, "config"), goldedPath: filepath.Join(dir, "golded.cfg"),
		stateDir: dir, sendCmd: "echo sent-ok"}
	srv := httptest.NewServer(newHandler(au, &api{auth: au, enc: charmap.KOI8R}, ml, "/bin/true"))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	login(t, srv, cl, "secret-pass")
	return srv, cl, dir
}

func TestMailFlow(t *testing.T) {
	srv, cl, dir := mailServer(t)
	call := func(method, path string, body any) map[string]any {
		t.Helper()
		code, m := apiCall(t, srv, cl, method, path, body, true)
		if code != 200 {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}

	// Новое письмо в пустую эху: база создаётся.
	c := call("POST", "/api/mail/compose", map[string]any{"area": "ru.test", "mode": "new"})
	if c["to"] != "All" || !strings.HasPrefix(c["body"].([]any)[0].(string), "Hello All!") {
		t.Fatalf("compose new: %v", c)
	}
	s := call("POST", "/api/mail/save", map[string]any{"area": "ru.test", "to": "All", "subj": "Проверка «кавычек»",
		"body": "Привет всем!\nВторая строка"})
	if s["num"].(float64) != 1 {
		t.Fatalf("save: %v", s)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "toss.log")); string(log) != "ru.test\n" {
		t.Fatalf("echotosslog: %q", log)
	}

	// Письмо читается: текст, теарлайн, Origin, кодировка, клуджи.
	m := call("GET", "/api/mail/msg?area=ru.test&n=1", nil)
	lines := m["lines"].([]any)
	joined := ""
	for _, l := range lines {
		joined += l.(string) + "\n"
	}
	if !strings.Contains(joined, "Привет всем!\nВторая строка\n\n--- WebDed+") ||
		!strings.Contains(joined, " * Origin: Калуга, тест (2:5023/23)") {
		t.Fatalf("текст:\n%s", joined)
	}
	h := m["head"].(map[string]any)
	if h["subj"] != "Проверка \"кавычек\"" || h["from"] != "Vlad Kondratyev" || m["charset"] != "CP866" {
		t.Fatalf("заголовок: %v %v", h, m["charset"])
	}
	kl := strings.Join(toStrings(m["kludges"]), "|")
	if !strings.Contains(kl, "MSGID: 2:5023/23 ") || !strings.Contains(kl, "CHRS: CP866 2") {
		t.Fatalf("клуджи: %s", kl)
	}

	// Ответ с цитатой по шаблону; ответ связывается с исходным письмом.
	c = call("POST", "/api/mail/compose", map[string]any{"area": "ru.test", "mode": "quoted", "origArea": "ru.test", "origNum": 1})
	body := strings.Join(toStrings(c["body"]), "\n")
	if !strings.Contains(body, "Hello Vlad!") || !strings.Contains(body, "you wrote to All:") && !strings.Contains(body, "I wrote to All:") ||
		!strings.Contains(body, " VK> Привет всем!") || strings.Contains(body, "Origin") {
		t.Fatalf("цитата:\n%s", body)
	}
	if c["subj"] != "Re: Проверка \"кавычек\"" {
		t.Fatalf("тема ответа: %v", c["subj"])
	}
	call("POST", "/api/mail/save", map[string]any{"area": "ru.test", "to": c["to"], "subj": c["subj"], "body": body,
		"replyMsgID": c["replyMsgID"], "origArea": "ru.test", "origNum": 1})
	m1 := call("GET", "/api/mail/msg?area=ru.test&n=1", nil)["head"].(map[string]any)
	m2 := call("GET", "/api/mail/msg?area=ru.test&n=2", nil)
	if m1["reply1st"].(float64) != 2 || m2["head"].(map[string]any)["replyTo"].(float64) != 1 {
		t.Fatalf("цепочка: %v / %v", m1, m2["head"])
	}
	if !strings.Contains(strings.Join(toStrings(m2["kludges"]), "|"), "REPLY: 2:5023/23 ") {
		t.Fatalf("REPLY: %v", m2["kludges"])
	}

	// Список областей и lastread.
	areas := call("GET", "/api/mail/areas", nil)
	_ = areas
	code, list := apiCall(t, srv, cl, "GET", "/api/mail/areas", nil, false)
	_ = list
	if code != 200 {
		t.Fatal(code)
	}
	call("POST", "/api/mail/lastread", map[string]any{"area": "ru.test", "num": 1})
	lr, _ := jam.GetLastRead(filepath.Join(dir, "msgbase", "ru.test"), jam.CRC("Vlad Kondratyev"))
	if lr.LastRead != 1 || lr.HighRead != 1 {
		t.Fatalf("lastread: %+v", lr)
	}

	// Нетмейл: адрес обязателен, атрибуты Pvt/Loc, без Origin.
	if code, _ := apiCall(t, srv, cl, "POST", "/api/mail/save", map[string]any{"area": "NETMAIL", "to": "Igor", "toAddr": "x", "subj": "s", "body": "b"}, true); code != 422 {
		t.Fatalf("плохой адрес: %d", code)
	}
	call("POST", "/api/mail/save", map[string]any{"area": "NETMAIL", "to": "Igor Zakharov", "toAddr": "5023/11", "subj": "hi", "body": "test", "attrs": []string{"Pvt"}})
	nm := call("GET", "/api/mail/msg?area=NETMAIL&n=1", nil)
	nh := nm["head"].(map[string]any)
	if nh["toAddr"] != "2:5023/11" || nh["fromAddr"] != "2:5023/23" || strings.Join(toStrings(nh["attrs"]), " ") != "Pvt Loc" ||
		strings.Contains(strings.Join(toStrings(nm["lines"]), "\n"), "Origin") {
		t.Fatalf("нетмейл: %v", nm)
	}

	// Удаление.
	call("POST", "/api/mail/delete", map[string]any{"area": "ru.test", "num": 2})
	if code, _ := apiCall(t, srv, cl, "GET", "/api/mail/msg?area=ru.test&n=2", nil, false); code != 404 {
		t.Fatalf("удалённое письмо читается: %d", code)
	}
	list2 := call("GET", "/api/mail/list?area=ru.test", nil)
	if n := len(list2["msgs"].([]any)); n != 1 {
		t.Fatalf("в списке %d писем", n)
	}

	// Отправка (Alt+Y).
	if out := call("POST", "/api/mail/send", nil)["output"]; out != "sent-ok\n" {
		t.Fatalf("send: %v", out)
	}
	// Изменения без Origin/X-WebDed отклоняются.
	if code, _ := apiCall(t, srv, cl, "POST", "/api/mail/delete", map[string]any{"area": "ru.test", "num": 1}, false); code != 403 {
		t.Fatalf("delete без Origin: %d", code)
	}
	_ = url.Values{}
}

func toStrings(v any) []string {
	var out []string
	if a, ok := v.([]any); ok {
		for _, x := range a {
			out = append(out, x.(string))
		}
	}
	return out
}

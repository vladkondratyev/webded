package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/encoding/charmap"
)

func testServer(t *testing.T, command string, files ...string) (*httptest.Server, *http.Client) {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	au := newAuth(string(hash), false)
	ap := &api{auth: au, files: files, enc: charmap.KOI8R, afterSave: "echo restarted $WEBDED_FILE"}
	srv := httptest.NewServer(newHandler(au, ap, nil, command))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return srv, cl
}

func login(t *testing.T, srv *httptest.Server, cl *http.Client, pw string) string {
	t.Helper()
	resp, err := cl.PostForm(srv.URL+"/login", url.Values{"password": {pw}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.Header.Get("Location")
}

func TestAuthAndStatic(t *testing.T) {
	srv, cl := testServer(t, "/bin/true")

	// Без входа: главная → /login, страница входа и шрифт доступны.
	resp, _ := cl.Get(srv.URL + "/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("/ без входа: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	for _, p := range []string{"/login", "/fonts/TerminusTTF.ttf", "/login.css", "/login.js", "/manifest.webmanifest"} {
		resp, _ = cl.Get(srv.URL + p)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", p, resp.StatusCode)
		}
	}
	resp, _ = cl.Get(srv.URL + "/app.js")
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("/app.js без входа доступен: %d", resp.StatusCode)
	}

	if loc := login(t, srv, cl, "wrong"); loc != "/login?e=bad" {
		t.Fatalf("неверный пароль: %s", loc)
	}
	if loc := login(t, srv, cl, "secret-pass"); loc != "/" {
		t.Fatalf("верный пароль: %s", loc)
	}
	resp, _ = cl.Get(srv.URL + "/")
	if resp.StatusCode != 200 {
		t.Fatalf("/ после входа: %d", resp.StatusCode)
	}
}

func TestLockout(t *testing.T) {
	srv, cl := testServer(t, "/bin/true")
	for i := 0; i < maxFailures; i++ {
		login(t, srv, cl, "wrong")
	}
	// Даже верный пароль не принимается, пока IP заблокирован.
	if loc := login(t, srv, cl, "secret-pass"); loc != "/login?e=locked" {
		t.Fatalf("ожидалась блокировка, получено %s", loc)
	}
}

func TestTerminal(t *testing.T) {
	// Вместо GoldED+ — скрипт, который печатает размер терминала и эхо ввода.
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-golded")
	os.WriteFile(script, []byte("#!/bin/sh\nread line\necho \"got:$line size:$(stty size)\"\n"), 0o755)

	srv, cl := testServer(t, script)
	login(t, srv, cl, "secret-pass")

	u, _ := url.Parse(srv.URL)
	hdr := http.Header{"Origin": {srv.URL}}
	for _, c := range cl.Jar.Cookies(u) {
		hdr.Add("Cookie", c.Name+"="+c.Value)
	}
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	// Чужой Origin отклоняется.
	if _, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {"https://evil.example"}, "Cookie": hdr["Cookie"]}); err == nil {
		t.Fatal("чужой Origin принят")
	}
	// Без cookie отклоняется.
	if _, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {srv.URL}}); err == nil {
		t.Fatal("WebSocket без входа принят")
	}

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","cols":100,"rows":30}`))
	time.Sleep(200 * time.Millisecond)
	conn.WriteMessage(websocket.BinaryMessage, []byte("привет\r"))

	var out strings.Builder
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		out.Write(data)
	}
	if !strings.Contains(out.String(), "got:привет size:30 100") {
		t.Fatalf("вывод терминала: %q", out.String())
	}
}

func apiCall(t *testing.T, srv *httptest.Server, cl *http.Client, method, path string, body any, origin bool) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	if origin {
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("X-WebDed", "1")
	}
	resp, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestEditFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "golded.cfg")
	koi, _ := charmap.KOI8R.NewEncoder().String("USERNAME Вася Пупкин\n")
	os.WriteFile(cfgPath, []byte(koi), 0o644)

	srv, cl := testServer(t, "/bin/true", cfgPath)
	if code, _ := apiCall(t, srv, cl, "GET", "/api/file?i=0", nil, false); code != 401 {
		t.Fatalf("API без входа: %d", code)
	}
	login(t, srv, cl, "secret-pass")

	code, m := apiCall(t, srv, cl, "GET", "/api/file?i=0", nil, false)
	if code != 200 || m["text"] != "USERNAME Вася Пупкин\n" {
		t.Fatalf("чтение: %d %v", code, m)
	}
	mtime := m["mtime"]

	if code, _ := apiCall(t, srv, cl, "GET", "/api/file?i=1", nil, false); code != 404 {
		t.Fatalf("чужой файл: %d", code)
	}
	if code, _ := apiCall(t, srv, cl, "PUT", "/api/file?i=0", map[string]any{"text": "x", "mtime": mtime}, false); code != 403 {
		t.Fatalf("PUT без Origin: %d", code)
	}
	if code, _ := apiCall(t, srv, cl, "PUT", "/api/file?i=0", map[string]any{"text": "x", "mtime": "1"}, true); code != 409 {
		t.Fatalf("PUT со старым mtime: %d", code)
	}
	if code, _ := apiCall(t, srv, cl, "PUT", "/api/file?i=0", map[string]any{"text": "日本", "mtime": mtime}, true); code != 422 {
		t.Fatalf("PUT с символами вне KOI8-R: %d", code)
	}
	code, m = apiCall(t, srv, cl, "PUT", "/api/file?i=0", map[string]any{"text": "USERNAME Пётр\r\n", "mtime": mtime}, true)
	if code != 200 {
		t.Fatalf("сохранение: %d %v", code, m)
	}
	raw, _ := os.ReadFile(cfgPath)
	want, _ := charmap.KOI8R.NewEncoder().String("USERNAME Пётр\n")
	if string(raw) != want {
		t.Fatalf("на диске: %q", raw)
	}
	bak, _ := os.ReadFile(m["backup"].(string))
	if string(bak) != koi {
		t.Fatalf("резервная копия: %q", bak)
	}
	if m["afterSave"] != "restarted "+cfgPath {
		t.Fatalf("after-save: %v", m["afterSave"])
	}
}

func TestChangePassword(t *testing.T) {
	srv, cl := testServer(t, "/bin/true")
	login(t, srv, cl, "secret-pass")

	// Второе устройство.
	_, cl2 := testServer(t, "/bin/true")
	cl2.Jar, _ = cookiejar.New(nil)
	login(t, srv, cl2, "secret-pass")

	if code, _ := apiCall(t, srv, cl, "POST", "/api/password", map[string]string{"current": "nope", "new": "new-password"}, true); code != 403 {
		t.Fatalf("неверный текущий пароль: %d", code)
	}
	if code, _ := apiCall(t, srv, cl, "POST", "/api/password", map[string]string{"current": "secret-pass", "new": "short"}, true); code != 422 {
		t.Fatalf("короткий пароль: %d", code)
	}
	if code, m := apiCall(t, srv, cl, "POST", "/api/password", map[string]string{"current": "secret-pass", "new": "new-password"}, true); code != 200 {
		t.Fatalf("смена пароля: %d %v", code, m)
	}
	// Текущее устройство остаётся, второе отключено.
	if resp, _ := cl.Get(srv.URL + "/"); resp.StatusCode != 200 {
		t.Fatalf("текущая сессия: %d", resp.StatusCode)
	}
	if resp, _ := cl2.Get(srv.URL + "/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("вторая сессия не отключена: %d", resp.StatusCode)
	}
	if loc := login(t, srv, cl2, "secret-pass"); loc != "/login?e=bad" {
		t.Fatalf("старый пароль принят: %s", loc)
	}
	if loc := login(t, srv, cl2, "new-password"); loc != "/" {
		t.Fatalf("новый пароль не принят: %s", loc)
	}
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// api обслуживает панель настроек (шестерёнка в интерфейсе):
// редактирование конфигов GoldED+ и смену пароля.
type api struct {
	auth      *auth
	files     []string // разрешённые для редактирования файлы (-edit)
	enc       encoding.Encoding
	afterSave string // команда после сохранения файла (sh -c)
}

func charsetByName(name string) (encoding.Encoding, error) {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "-")) {
	case "koi8-r", "koi8r":
		return charmap.KOI8R, nil
	case "koi8-u":
		return charmap.KOI8U, nil
	case "cp866", "ibm866":
		return charmap.CodePage866, nil
	case "cp1251", "windows-1251":
		return charmap.Windows1251, nil
	case "utf-8", "utf8":
		return unicode.UTF8, nil
	}
	return nil, fmt.Errorf("неизвестная кодировка %q (koi8-r, koi8-u, cp866, cp1251, utf-8)", name)
}

func (a *api) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/files", a.auth.require(http.HandlerFunc(a.listFiles)))
	mux.Handle("GET /api/file", a.auth.require(http.HandlerFunc(a.readFile)))
	mux.Handle("PUT /api/file", a.auth.require(sameOrigin(http.HandlerFunc(a.writeFile))))
	mux.Handle("POST /api/password", a.auth.require(sameOrigin(http.HandlerFunc(a.changePassword))))
	mux.Handle("POST /api/logout-all", a.auth.require(sameOrigin(http.HandlerFunc(a.logoutAll))))
}

// sameOrigin: изменяющие запросы принимаются только со своей страницы
// (в дополнение к cookie SameSite=Strict).
func sameOrigin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := url.Parse(r.Header.Get("Origin"))
		if err != nil || u.Host != r.Host || r.Header.Get("X-WebDed") != "1" {
			jsonError(w, http.StatusForbidden, "запрос не с этой страницы")
			return
		}
		h.ServeHTTP(w, r)
	})
}

func jsonError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (a *api) fileByIndex(r *http.Request) (string, error) {
	i, err := strconv.Atoi(r.URL.Query().Get("i"))
	if err != nil || i < 0 || i >= len(a.files) {
		return "", errors.New("нет такого файла")
	}
	return a.files[i], nil
}

func (a *api) listFiles(w http.ResponseWriter, r *http.Request) {
	type item struct {
		Index int    `json:"index"`
		Path  string `json:"path"`
	}
	out := []item{}
	for i, p := range a.files {
		out = append(out, item{i, p})
	}
	jsonOK(w, map[string]any{"files": out, "restart": a.afterSave != ""})
}

func (a *api) readFile(w http.ResponseWriter, r *http.Request) {
	path, err := a.fileByIndex(r)
	if err != nil {
		jsonError(w, http.StatusNotFound, err.Error())
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	text, err := a.enc.NewDecoder().Bytes(raw)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "не удалось перекодировать: "+err.Error())
		return
	}
	st, _ := os.Stat(path)
	jsonOK(w, map[string]any{"path": path, "text": string(text), "mtime": mtimeOf(st)})
}

func (a *api) writeFile(w http.ResponseWriter, r *http.Request) {
	path, err := a.fileByIndex(r)
	if err != nil {
		jsonError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Text  string `json:"text"`
		Mtime string `json:"mtime"` // строкой: наносекунды не помещаются в число JS
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Защита от затирания: файл изменили, пока он был открыт в браузере.
	if req.Mtime != mtimeOf(st) {
		jsonError(w, http.StatusConflict, "файл изменён на сервере после открытия — откройте его заново")
		return
	}
	text := strings.ReplaceAll(req.Text, "\r\n", "\n")
	raw, err := a.enc.NewEncoder().Bytes([]byte(text))
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, "в тексте есть символы, которых нет в кодировке файла")
		return
	}

	// Резервная копия рядом с файлом, затем атомарная замена.
	old, err := os.ReadFile(path)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	backup := path + ".bak-" + time.Now().Format("20060102-150405")
	if err := os.WriteFile(backup, old, st.Mode().Perm()); err != nil {
		jsonError(w, http.StatusInternalServerError, "резервная копия: "+err.Error())
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".webded-*")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		jsonError(w, http.StatusInternalServerError, "запись не удалась")
		return
	}
	os.Chmod(tmp.Name(), st.Mode().Perm())
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("%s: сохранён %s (копия %s)", clientIP(r), path, backup)

	resp := map[string]any{"backup": backup}
	if a.afterSave != "" {
		cmd := exec.Command("/bin/sh", "-c", a.afterSave)
		cmd.Env = append(os.Environ(), "WEBDED_FILE="+path)
		out, err := cmd.CombinedOutput()
		resp["afterSave"] = strings.TrimSpace(string(out))
		if err != nil {
			resp["afterSaveError"] = err.Error()
		}
	}
	if st2, err := os.Stat(path); err == nil {
		resp["mtime"] = mtimeOf(st2)
	}
	jsonOK(w, resp)
}

func (a *api) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	if len(req.New) < 8 {
		jsonError(w, http.StatusUnprocessableEntity, "новый пароль должен быть не короче 8 символов")
		return
	}
	switch err := a.auth.changePassword(r, req.Current, req.New); {
	case errors.Is(err, errBadPassword):
		jsonError(w, http.StatusForbidden, "текущий пароль неверен")
	case errors.Is(err, errLocked):
		jsonError(w, http.StatusTooManyRequests, "слишком много попыток, подождите 5 минут")
	case err != nil:
		jsonError(w, http.StatusInternalServerError, err.Error())
	default:
		jsonOK(w, map[string]string{"ok": "пароль изменён, остальные устройства отключены"})
	}
}

func (a *api) logoutAll(w http.ResponseWriter, r *http.Request) {
	a.auth.dropOtherSessions(r)
	jsonOK(w, map[string]string{"ok": "остальные устройства отключены"})
}

func mtimeOf(st os.FileInfo) string {
	return strconv.FormatInt(st.ModTime().UnixNano(), 10)
}

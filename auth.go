package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName  = "webded_session"
	sessionTTL  = 30 * 24 * time.Hour // скользящий срок: продлевается при каждом запросе
	maxFailures = 5                   // неудачных попыток с одного IP
	lockout     = 5 * time.Minute     // блокировка IP после maxFailures
)

var (
	errBadPassword = errors.New("bad password")
	errLocked      = errors.New("locked")
)

type failInfo struct {
	count int
	until time.Time
}

type auth struct {
	secure   bool
	passFile string // куда сохранять новый хеш; "" — не сохранять (тесты)

	mu       sync.Mutex
	hash     []byte
	sessions map[string]time.Time // токен -> истекает
	fails    map[string]*failInfo // IP -> неудачные попытки
}

func newAuth(hash string, secure bool) *auth {
	return &auth{
		hash:     []byte(hash),
		secure:   secure,
		sessions: map[string]time.Time{},
		fails:    map[string]*failInfo{},
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// checkPassword проверяет пароль с учётом блокировки IP.
func (a *auth) checkPassword(ip, pw string) error {
	now := time.Now()
	a.mu.Lock()
	if f := a.fails[ip]; f != nil && now.Before(f.until) {
		a.mu.Unlock()
		return errLocked
	}
	hash := a.hash
	a.mu.Unlock()

	if bcrypt.CompareHashAndPassword(hash, []byte(pw)) == nil {
		a.mu.Lock()
		delete(a.fails, ip)
		a.mu.Unlock()
		return nil
	}

	a.mu.Lock()
	f := a.fails[ip]
	if f == nil || (f.count >= maxFailures && now.After(f.until)) {
		f = &failInfo{}
		a.fails[ip] = f
	}
	f.count++
	if f.count >= maxFailures {
		f.until = now.Add(lockout)
	}
	a.mu.Unlock()
	log.Printf("неверный пароль с %s", ip)
	time.Sleep(time.Second)
	return errBadPassword
}

func (a *auth) token(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (a *auth) valid(r *http.Request) bool {
	t := a.token(r)
	if t == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[t]
	if !ok || time.Now().After(exp) {
		delete(a.sessions, t)
		return false
	}
	a.sessions[t] = time.Now().Add(sessionTTL)
	return true
}

func (a *auth) require(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.valid(r) {
			if r.URL.Path == "/ws" || len(r.URL.Path) > 4 && r.URL.Path[:5] == "/api/" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			} else {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			}
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (a *auth) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	switch a.checkPassword(ip, r.PostFormValue("password")) {
	case errLocked:
		http.Redirect(w, r, "/login?e=locked", http.StatusSeeOther)
		return
	case errBadPassword:
		http.Redirect(w, r, "/login?e=bad", http.StatusSeeOther)
		return
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	token := hex.EncodeToString(buf)
	now := time.Now()

	a.mu.Lock()
	a.sessions[token] = now.Add(sessionTTL)
	for t, exp := range a.sessions { // чистка истёкших
		if now.After(exp) {
			delete(a.sessions, t)
		}
	}
	a.mu.Unlock()

	log.Printf("вход с %s", ip)
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *auth) handleLogout(w http.ResponseWriter, r *http.Request) {
	if t := a.token(r); t != "" {
		a.mu.Lock()
		delete(a.sessions, t)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// dropOtherSessions завершает все сессии, кроме текущей.
func (a *auth) dropOtherSessions(r *http.Request) {
	keep := a.token(r)
	a.mu.Lock()
	for t := range a.sessions {
		if t != keep {
			delete(a.sessions, t)
		}
	}
	a.mu.Unlock()
	log.Printf("%s: остальные сессии завершены", clientIP(r))
}

func (a *auth) changePassword(r *http.Request, current, newPw string) error {
	if err := a.checkPassword(clientIP(r), current); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPw), 12)
	if err != nil {
		return err
	}
	if a.passFile != "" {
		if err := writeFileAtomic(a.passFile, append(hash, '\n'), 0o600); err != nil {
			return err
		}
	}
	a.mu.Lock()
	a.hash = hash
	a.mu.Unlock()
	a.dropOtherSessions(r)
	log.Printf("%s: пароль изменён", clientIP(r))
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

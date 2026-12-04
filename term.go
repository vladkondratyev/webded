package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
)

// termHandler запускает GoldED+ в псевдотерминале и соединяет его с
// браузером. Двоичные сообщения WebSocket — байты терминала в обе
// стороны, текстовые — управляющие команды в JSON (размер окна).
//
// Команда golded подключается к сеансу screen "golded" с ключами -D -R:
// новое подключение (из браузера или по SSH) отключает предыдущее, а сам
// GoldED+ продолжает работать. Закрытие вкладки только отключает screen.
type termHandler struct {
	command string
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 32768,
	CheckOrigin: func(r *http.Request) bool {
		u, err := url.Parse(r.Header.Get("Origin"))
		return err == nil && u.Host == r.Host
	},
}

type ctrlMsg struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

func (h *termHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	ip := clientIP(r)

	cmd := exec.Command(h.command)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 25})
	if err != nil {
		log.Printf("%s: не удалось запустить %s: %v", ip, h.command, err)
		conn.WriteMessage(websocket.BinaryMessage, []byte("\r\nWebDed: не удалось запустить GoldED+: "+err.Error()+"\r\n"))
		return
	}
	log.Printf("%s: подключён, pid %d", ip, cmd.Process.Pid)

	var wmu sync.Mutex
	write := func(t int, b []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
		return conn.WriteMessage(t, b)
	}

	done := make(chan struct{})

	// pty -> браузер
	go func() {
		defer close(done)
		buf := make([]byte, 32768)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				if write(websocket.BinaryMessage, buf[:n]) != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// keepalive
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if write(websocket.PingMessage, nil) != nil {
					return
				}
			}
		}
	}()

	// браузер -> pty
	conn.SetReadLimit(1 << 20)
	conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})
	go func() {
		for {
			t, data, err := conn.ReadMessage()
			if err != nil {
				break
			}
			conn.SetReadDeadline(time.Now().Add(90 * time.Second))
			switch t {
			case websocket.BinaryMessage:
				if _, err := ptmx.Write(data); err != nil {
					break
				}
			case websocket.TextMessage:
				var m ctrlMsg
				if json.Unmarshal(data, &m) == nil && m.Type == "resize" &&
					m.Cols > 0 && m.Rows > 0 && m.Cols < 1000 && m.Rows < 1000 {
					pty.Setsize(ptmx, &pty.Winsize{Cols: m.Cols, Rows: m.Rows})
				}
			}
		}
		// Браузер ушёл: отключаем клиент screen (GoldED+ продолжает работать).
		cmd.Process.Signal(syscall.SIGHUP)
	}()

	<-done
	ptmx.Close()
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		<-exited
	}
	write(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "session ended"))
	log.Printf("%s: отключён", ip)
}

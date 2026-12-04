package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	fidocfg "github.com/vladkondratyev/webded/internal/config"
	"github.com/vladkondratyev/webded/internal/ftn"
	"github.com/vladkondratyev/webded/internal/jam"
	"github.com/vladkondratyev/webded/internal/nodelist"
)

// mail — веб-интерфейс почты: работает с базами JAM напрямую.
type mail struct {
	fidoPath   string // fidoconfig (/etc/ftn/config)
	goldedPath string // golded.cfg
	stateDir   string // для счётчика MSGID
	sendCmd    string // команда «отправить почту» (Alt+Y)

	mu    sync.Mutex // запись в базы и счётчик MSGID
	nodes *nodelist.List
}

const deletedCRC = 0xFFFFFFFF

func (m *mail) routes(mux *http.ServeMux, a *auth) {
	get := func(p string, h http.HandlerFunc) { mux.Handle("GET "+p, a.require(h)) }
	post := func(p string, h http.HandlerFunc) { mux.Handle("POST "+p, a.require(sameOrigin(h))) }
	get("/api/mail/info", m.info)
	get("/api/mail/areas", m.areas)
	get("/api/mail/list", m.list)
	get("/api/mail/msg", m.msg)
	get("/api/mail/nodelist", m.nodelist)
	post("/api/mail/lastread", m.setLastRead)
	post("/api/mail/compose", m.compose)
	post("/api/mail/save", m.save)
	post("/api/mail/delete", m.deleteMsg)
	post("/api/mail/send", m.send)
}

type env struct {
	fido   *fidocfg.Fido
	golded *fidocfg.GoldED
	me     string
	myAddr ftn.Addr
}

func (m *mail) load() (*env, error) {
	f, err := fidocfg.ReadFido(m.fidoPath)
	if err != nil {
		return nil, fmt.Errorf("fidoconfig: %w", err)
	}
	e := &env{fido: f, golded: &fidocfg.GoldED{ExportSet: "CP866", LocalSet: "KOI8-R"}}
	if m.goldedPath != "" {
		if g, err := fidocfg.ReadGoldED(m.goldedPath); err == nil {
			e.golded = g
		} else {
			log.Printf("golded.cfg: %v", err)
		}
	}
	e.me = e.golded.UserName
	if e.me == "" {
		e.me = f.Sysop
	}
	addr := e.golded.Address
	if addr == "" {
		addr = f.Address
	}
	if e.myAddr, err = ftn.ParseAddr(addr, ftn.Addr{}); err != nil {
		return nil, fmt.Errorf("адрес узла: %w", err)
	}
	if m.nodes == nil {
		dir := e.golded.NodePath
		if dir == "" {
			dir = "/var/spool/ftn/nodelist"
		}
		m.nodes = &nodelist.List{Dir: dir}
	}
	return e, nil
}

func (e *env) area(tag string) (*fidocfg.Area, error) {
	for i := range e.fido.Areas {
		if strings.EqualFold(e.fido.Areas[i].Tag, tag) {
			a := &e.fido.Areas[i]
			if !a.JAM {
				return nil, fmt.Errorf("область %s не в формате JAM", a.Tag)
			}
			return a, nil
		}
	}
	return nil, fmt.Errorf("нет области %q", tag)
}

func (m *mail) fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, jam.ErrNotFound) {
		code = http.StatusNotFound
	}
	jsonError(w, code, err.Error())
}

func (m *mail) info(w http.ResponseWriter, r *http.Request) {
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	jsonOK(w, map[string]any{
		"user": e.me, "address": e.myAddr.String(), "version": version,
		"canSend": m.sendCmd != "", "nodelist": m.nodes.File(),
	})
}

type areaInfo struct {
	Tag      string `json:"tag"`
	Type     string `json:"type"`
	Desc     string `json:"desc"`
	Count    int    `json:"count"`
	Unread   int    `json:"unread"`
	LastRead uint32 `json:"lastread"`
	First    uint32 `json:"first"`
	Last     uint32 `json:"last"`
	Error    string `json:"error,omitempty"`
}

func scanArea(a *fidocfg.Area, me string) areaInfo {
	ai := areaInfo{Tag: a.Tag, Type: a.Type, Desc: a.Desc}
	if !a.JAM {
		ai.Error = "не JAM"
		return ai
	}
	b, err := jam.Open(a.Path, false)
	if err != nil {
		if os.IsNotExist(err) {
			return ai // база ещё не создана — пустая область
		}
		ai.Error = err.Error()
		return ai
	}
	defer b.Close()
	h, err := b.Header()
	if err != nil {
		ai.Error = err.Error()
		return ai
	}
	idx, err := b.Indexes()
	if err != nil {
		ai.Error = err.Error()
		return ai
	}
	lr, _ := jam.GetLastRead(a.Path, jam.CRC(me))
	ai.LastRead = lr.LastRead
	for i, ix := range idx {
		if ix.HdrOffset == 0xFFFFFFFF || ix.UserCRC == deletedCRC {
			continue
		}
		n := h.BaseMsgNum + uint32(i)
		if ai.First == 0 {
			ai.First = n
		}
		ai.Last = n
		ai.Count++
		if n > lr.LastRead {
			ai.Unread++
		}
	}
	return ai
}

func (m *mail) areas(w http.ResponseWriter, r *http.Request) {
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	out := []areaInfo{}
	for i := range e.fido.Areas {
		out = append(out, scanArea(&e.fido.Areas[i], e.me))
	}
	jsonOK(w, out)
}

// attrNames — атрибуты в сокращениях GoldED+.
func attrNames(a uint32) []string {
	var out []string
	for _, x := range []struct {
		bit  uint32
		name string
	}{
		{jam.AttrPrivate, "Pvt"}, {jam.AttrCrash, "Cra"}, {jam.AttrRead, "Rcv"}, {jam.AttrSent, "Snt"},
		{jam.AttrFileAttach, "Att"}, {jam.AttrInTransit, "Trs"}, {jam.AttrOrphan, "Orp"},
		{jam.AttrKillSent, "K/s"}, {jam.AttrLocal, "Loc"}, {jam.AttrHold, "Hld"},
		{jam.AttrFileRequest, "Frq"}, {jam.AttrReceiptReq, "Rrq"}, {jam.AttrConfirmReq, "Cfm"},
		{jam.AttrDirect, "Dir"}, {jam.AttrImmediate, "Imm"}, {jam.AttrLocked, "Lok"},
		{jam.AttrArchiveSent, "A/s"}, {jam.AttrDeleted, "Del"},
	} {
		if a&x.bit != 0 {
			out = append(out, x.name)
		}
	}
	return out
}

type msgHead struct {
	Num      uint32   `json:"num"`
	From     string   `json:"from"`
	FromAddr string   `json:"fromAddr,omitempty"`
	To       string   `json:"to"`
	ToAddr   string   `json:"toAddr,omitempty"`
	Subj     string   `json:"subj"`
	Date     string   `json:"date"` // "2006-01-02 15:04:05" — локальное время узла
	Attrs    []string `json:"attrs"`
	Personal bool     `json:"personal,omitempty"`
	ReplyTo  uint32   `json:"replyTo,omitempty"`
	Reply1st uint32   `json:"reply1st,omitempty"`
	Next     uint32   `json:"replyNext,omitempty"`
}

func head(msg *jam.Message, me string) msgHead {
	chrs := msg.Chrs()
	dec := func(id uint16) string { return ftn.Decode([]byte(msg.Field(id)), chrs) }
	h := msgHead{
		Num: msg.MessageNumber, From: dec(jam.SubSenderName), To: dec(jam.SubReceiverName),
		Subj: dec(jam.SubSubject), FromAddr: msg.Field(jam.SubOAddress), ToAddr: msg.Field(jam.SubDAddress),
		Date:  jam.Time(msg.DateWritten).Format("2006-01-02 15:04:05"),
		Attrs: attrNames(msg.Attribute), ReplyTo: msg.ReplyTo, Reply1st: msg.Reply1st, Next: msg.ReplyNext,
	}
	h.Personal = strings.EqualFold(h.To, me)
	if h.Attrs == nil {
		h.Attrs = []string{}
	}
	return h
}

func (m *mail) openArea(r *http.Request) (*env, *fidocfg.Area, error) {
	e, err := m.load()
	if err != nil {
		return nil, nil, err
	}
	a, err := e.area(r.URL.Query().Get("area"))
	return e, a, err
}

// list — заголовки всех сообщений области (для списка сообщений, L).
func (m *mail) list(w http.ResponseWriter, r *http.Request) {
	e, a, err := m.openArea(r)
	if err != nil {
		m.fail(w, err)
		return
	}
	b, err := jam.Open(a.Path, false)
	if err != nil {
		if os.IsNotExist(err) {
			jsonOK(w, map[string]any{"msgs": []msgHead{}, "lastread": 0})
			return
		}
		m.fail(w, err)
		return
	}
	defer b.Close()
	idx, err := b.Indexes()
	if err != nil {
		m.fail(w, err)
		return
	}
	out := make([]msgHead, 0, len(idx))
	for _, ix := range idx {
		if ix.HdrOffset == 0xFFFFFFFF || ix.UserCRC == deletedCRC {
			continue
		}
		msg, err := b.ReadAt(ix.HdrOffset, false)
		if err != nil || msg.Deleted() {
			continue
		}
		out = append(out, head(msg, e.me))
	}
	lr, _ := jam.GetLastRead(a.Path, jam.CRC(e.me))
	jsonOK(w, map[string]any{"msgs": out, "lastread": lr.LastRead})
}

// msg — одно сообщение с текстом.
func (m *mail) msg(w http.ResponseWriter, r *http.Request) {
	e, a, err := m.openArea(r)
	if err != nil {
		m.fail(w, err)
		return
	}
	n, _ := strconv.ParseUint(r.URL.Query().Get("n"), 10, 32)
	b, err := jam.Open(a.Path, false)
	if err != nil {
		m.fail(w, err)
		return
	}
	defer b.Close()
	msg, err := b.Read(uint32(n), true)
	if err != nil {
		m.fail(w, err)
		return
	}
	chrs := msg.Chrs()
	cs, _ := ftn.CharsetFor(chrs)
	var lines, kludges []string
	for _, k := range msg.Kludges() {
		kludges = append(kludges, ftn.Decode([]byte(k), chrs))
	}
	text := strings.ReplaceAll(ftn.Decode(msg.Text, chrs), "\n", "")
	for _, l := range strings.Split(text, "\r") {
		if strings.HasPrefix(l, "\x01") {
			kludges = append(kludges, l[1:])
			continue
		}
		lines = append(lines, l)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	seen, path := msg.SeenByPath()
	jsonOK(w, map[string]any{
		"head": head(msg, e.me), "lines": lines, "kludges": kludges,
		"seenby": seen, "path": path, "charset": cs,
		"msgid": msg.Field(jam.SubMsgID), "received": jam.Time(msg.DateProcessed).Format("2006-01-02 15:04:05"),
	})
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func (m *mail) setLastRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Area string `json:"area"`
		Num  uint32 `json:"num"`
	}
	if err := readJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	a, err := e.area(req.Area)
	if err != nil {
		m.fail(w, err)
		return
	}
	if _, err := os.Stat(a.Path + ".jhr"); err != nil {
		m.fail(w, err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	crc := jam.CRC(e.me)
	lr, err := jam.GetLastRead(a.Path, crc)
	if err != nil {
		m.fail(w, err)
		return
	}
	lr.LastRead = req.Num
	if req.Num > lr.HighRead {
		lr.HighRead = req.Num
	}
	if err := jam.SetLastRead(a.Path, lr); err != nil {
		m.fail(w, err)
		return
	}
	jsonOK(w, map[string]any{"lastread": lr.LastRead})
}

// compose — заготовка письма по шаблону golded.tpl.
func (m *mail) compose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Area     string `json:"area"`     // область, где пишем
		Mode     string `json:"mode"`     // new, reply, quoted, comment
		OrigArea string `json:"origArea"` // область исходного письма (для ответа)
		OrigNum  uint32 `json:"origNum"`
		To       string `json:"to"` // получатель, если уже введён
	}
	if err := readJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	a, err := e.area(req.Area)
	if err != nil {
		m.fail(w, err)
		return
	}
	d := ftn.TemplateData{Mode: req.Mode, Me: e.me, MyAddr: e.myAddr.String(), To: "All"}
	resp := map[string]any{"from": e.me, "fromAddr": e.myAddr.String(), "to": "All", "toAddr": "", "subj": "", "type": a.Type}
	if a.Type == fidocfg.Net {
		resp["to"], d.To = "", ""
	}
	if req.Mode != ftn.ModeNew {
		oa, err := e.area(req.OrigArea)
		if err != nil {
			m.fail(w, err)
			return
		}
		b, err := jam.Open(oa.Path, false)
		if err != nil {
			m.fail(w, err)
			return
		}
		orig, err := b.Read(req.OrigNum, true)
		b.Close()
		if err != nil {
			m.fail(w, err)
			return
		}
		h := head(orig, e.me)
		d.To, d.OName, d.OAddr, d.ODName, d.OEcho = h.From, h.From, h.FromAddr, h.To, oa.Tag
		d.ODate = jam.Time(orig.DateWritten)
		d.Moved = !strings.EqualFold(oa.Tag, a.Tag)
		subj := h.Subj
		if !strings.HasPrefix(strings.ToLower(subj), "re:") {
			subj = "Re: " + subj
		}
		d.Subject = subj
		if req.Mode == ftn.ModeQuoted || req.Mode == ftn.ModeComment {
			chrs := orig.Chrs()
			text := strings.ReplaceAll(ftn.Decode(orig.Text, chrs), "\n", "")
			d.Quote = ftn.Quote(strings.Split(text, "\r"), ftn.Initials(h.From))
		}
		resp["to"], resp["toAddr"], resp["subj"] = h.From, h.FromAddr, subj
		resp["replyMsgID"] = orig.Field(jam.SubMsgID)
		resp["origArea"], resp["origNum"] = oa.Tag, req.OrigNum
	}
	if req.To != "" {
		d.To = req.To
		resp["to"] = req.To
	}
	tpl, err := e.golded.ReadTemplate()
	if err != nil {
		tpl = []string{"Hello @pseudo!", "@New", "@Position", "@Quoted@ODate @OTime, @OName{I}{you} wrote to @DName{me}{you}:", "@Quoted@Position", "@Quote", "", "@CFName"}
	}
	lines, cursor := ftn.Expand(tpl, d)
	resp["body"], resp["cursor"] = lines, cursor
	jsonOK(w, resp)
}

// msgidSerial выдаёт возрастающий серийный номер MSGID (не меньше
// текущего времени), сохраняя последний в stateDir.
func (m *mail) msgidSerial() uint32 {
	file := filepath.Join(m.stateDir, "msgid.serial")
	last := uint64(0)
	if b, err := os.ReadFile(file); err == nil {
		last, _ = strconv.ParseUint(strings.TrimSpace(string(b)), 16, 32)
	}
	s := uint64(time.Now().Unix())
	if s <= last {
		s = last + 1
	}
	s &= 0xFFFFFFFF
	os.WriteFile(file, []byte(fmt.Sprintf("%08x\n", s)), 0o600)
	return uint32(s)
}

func (m *mail) save(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Area       string   `json:"area"`
		To         string   `json:"to"`
		ToAddr     string   `json:"toAddr"`
		Subj       string   `json:"subj"`
		Body       string   `json:"body"`
		ReplyMsgID string   `json:"replyMsgID"`
		OrigArea   string   `json:"origArea"`
		OrigNum    uint32   `json:"origNum"`
		Attrs      []string `json:"attrs"` // Pvt, Cra, Hld, Dir, Imm, K/s, Frq, Att
	}
	if err := readJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	a, err := e.area(req.Area)
	if err != nil {
		m.fail(w, err)
		return
	}
	req.To = strings.TrimSpace(req.To)
	if req.To == "" {
		jsonError(w, http.StatusUnprocessableEntity, "не указан получатель")
		return
	}
	if len(req.To) > 35 || len(req.Subj) > 71 {
		jsonError(w, http.StatusUnprocessableEntity, "слишком длинное имя (до 35) или тема (до 71 символа)")
		return
	}

	_, enc := ftn.CharsetFor(e.golded.ExportSet)
	chrsName, _ := ftn.CharsetFor(e.golded.ExportSet)
	nm := &jam.NewMessage{
		From:      string(ftn.Encode(e.me, enc)),
		To:        string(ftn.Encode(req.To, enc)),
		Subject:   string(ftn.Encode(req.Subj, enc)),
		OrigAddr:  e.myAddr.String(),
		Written:   localNow(),
		Attribute: jam.AttrLocal,
	}
	switch a.Type {
	case fidocfg.Net:
		dest, err := ftn.ParseAddr(req.ToAddr, e.myAddr)
		if err != nil {
			jsonError(w, http.StatusUnprocessableEntity, "адрес получателя: "+err.Error())
			return
		}
		nm.DestAddr = dest.String()
		nm.Attribute |= jam.AttrTypeNet
	case fidocfg.Echo:
		nm.Attribute |= jam.AttrTypeEcho
	default:
		nm.Attribute |= jam.AttrTypeLocal
		nm.OrigAddr = ""
	}
	for _, at := range req.Attrs {
		nm.Attribute |= map[string]uint32{"Pvt": jam.AttrPrivate, "Cra": jam.AttrCrash, "Hld": jam.AttrHold,
			"Dir": jam.AttrDirect, "Imm": jam.AttrImmediate, "K/s": jam.AttrKillSent,
			"Frq": jam.AttrFileRequest, "Att": jam.AttrFileAttach}[at]
	}
	if a.Type != fidocfg.Net {
		nm.Attribute &^= jam.AttrPrivate | jam.AttrCrash | jam.AttrHold | jam.AttrDirect | jam.AttrImmediate
	}

	// Текст: строки через CR, теарлайн, Origin (в эхах).
	body := strings.TrimRight(strings.ReplaceAll(req.Body, "\r\n", "\n"), "\n ")
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		lines = append(lines, strings.TrimRight(l, " \t\r"))
	}
	lines = append(lines, "", "--- WebDed+ "+version)
	if a.Type == fidocfg.Echo {
		origin := e.golded.RandomOrigin()
		if origin == "" {
			origin = e.me
		}
		lines = append(lines, " * Origin: "+origin+" ("+e.myAddr.String()+")")
	}
	nm.Text = ftn.Encode(strings.Join(lines, "\r")+"\r", enc)

	m.mu.Lock()
	defer m.mu.Unlock()
	if a.Type != fidocfg.Local {
		nm.MsgID = fmt.Sprintf("%s %08x", e.myAddr, m.msgidSerial())
	}
	nm.ReplyID = req.ReplyMsgID
	nm.Kludges = []string{"CHRS: " + chrsName + " 2", "TZUTC: " + tzutc()}
	if strings.EqualFold(req.OrigArea, a.Tag) {
		nm.ReplyTo = req.OrigNum
	}

	if err := ensureBase(a.Path); err != nil {
		m.fail(w, err)
		return
	}
	b, err := jam.Open(a.Path, true)
	if err != nil {
		m.fail(w, err)
		return
	}
	defer b.Close()
	if err := b.Lock(10 * time.Second); err != nil {
		m.fail(w, err)
		return
	}
	num, err := b.Append(nm)
	b.Unlock()
	if err != nil {
		m.fail(w, err)
		return
	}
	// Эхопочту отметить для экспорта (hpt scan читает echotosslog).
	if a.Type == fidocfg.Echo && e.fido.EchoTossLog != "" {
		if f, err := os.OpenFile(e.fido.EchoTossLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o664); err == nil {
			fmt.Fprintln(f, a.Tag)
			f.Close()
		} else {
			log.Printf("echotosslog: %v", err)
		}
	}
	log.Printf("%s: письмо #%d в %s для %s", clientIP(r), num, a.Tag, req.To)
	jsonOK(w, map[string]any{"num": num, "msgid": nm.MsgID})
}

// ensureBase создаёт пустую базу JAM, если её ещё нет.
func ensureBase(path string) error {
	if _, err := os.Stat(path + ".jhr"); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o775); err != nil {
		return err
	}
	hdr := make([]byte, 1024)
	copy(hdr, "JAM\x00")
	now := uint32(time.Now().Unix())
	for i, v := range []uint32{now, 0, 0, 0xFFFFFFFF, 1} {
		hdr[4+i*4], hdr[5+i*4], hdr[6+i*4], hdr[7+i*4] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	if err := os.WriteFile(path+".jhr", hdr, 0o664); err != nil {
		return err
	}
	for _, ext := range []string{".jdt", ".jdx", ".jlr"} {
		f, err := os.OpenFile(path+ext, os.O_CREATE|os.O_WRONLY, 0o664)
		if err != nil {
			return err
		}
		f.Close()
	}
	return nil
}

// localNow — «настенное» время узла в виде, принятом в JAM.
func localNow() time.Time {
	now := time.Now()
	_, off := now.Zone()
	return now.Add(time.Duration(off) * time.Second).UTC()
}

func tzutc() string {
	_, off := time.Now().Zone()
	sign := ""
	if off < 0 {
		sign, off = "-", -off
	}
	return fmt.Sprintf("%s%02d%02d", sign, off/3600, off%3600/60)
}

func (m *mail) deleteMsg(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Area string `json:"area"`
		Num  uint32 `json:"num"`
	}
	if err := readJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	e, err := m.load()
	if err != nil {
		m.fail(w, err)
		return
	}
	a, err := e.area(req.Area)
	if err != nil {
		m.fail(w, err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	b, err := jam.Open(a.Path, true)
	if err != nil {
		m.fail(w, err)
		return
	}
	defer b.Close()
	if err := b.Lock(10 * time.Second); err != nil {
		m.fail(w, err)
		return
	}
	err = b.SetAttribute(req.Num, jam.AttrDeleted, 0)
	b.Unlock()
	if err != nil {
		m.fail(w, err)
		return
	}
	log.Printf("%s: удалено письмо #%d в %s", clientIP(r), req.Num, a.Tag)
	jsonOK(w, map[string]any{"ok": true})
}

func (m *mail) nodelist(w http.ResponseWriter, r *http.Request) {
	if _, err := m.load(); err != nil {
		m.fail(w, err)
		return
	}
	res, err := m.nodes.Search(r.URL.Query().Get("q"), 50)
	if err != nil {
		m.fail(w, err)
		return
	}
	if res == nil {
		res = []nodelist.Node{}
	}
	jsonOK(w, res)
}

// send — «отправить почту» (Alt+Y): экспорт, упаковка и сеанс с аплинком.
func (m *mail) send(w http.ResponseWriter, r *http.Request) {
	if m.sendCmd == "" {
		jsonError(w, http.StatusNotImplemented, "команда отправки не настроена (-send-cmd)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/sh", "-c", m.sendCmd).CombinedOutput()
	resp := map[string]any{"output": string(out)}
	if err != nil {
		resp["error"] = err.Error()
	}
	log.Printf("%s: отправка почты (%v)", clientIP(r), err)
	jsonOK(w, resp)
}

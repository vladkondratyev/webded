// Package jam читает и пишет базы сообщений JAM (формат JAM(mbp) 1993,
// как его используют GoldED+ и HPT/smapi).
//
// Файлы базы: .jhr — заголовки, .jdt — текст, .jdx — индекс, .jlr —
// lastread. Все числа little-endian. Запись защищается так же, как в
// GoldED+ и smapi: fcntl-блокировка первого байта .jhr.
package jam

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
)

// Атрибуты сообщения (поле Attribute).
const (
	AttrLocal       uint32 = 0x00000001
	AttrInTransit   uint32 = 0x00000002
	AttrPrivate     uint32 = 0x00000004
	AttrRead        uint32 = 0x00000008
	AttrSent        uint32 = 0x00000010
	AttrKillSent    uint32 = 0x00000020
	AttrArchiveSent uint32 = 0x00000040
	AttrHold        uint32 = 0x00000080
	AttrCrash       uint32 = 0x00000100
	AttrImmediate   uint32 = 0x00000200
	AttrDirect      uint32 = 0x00000400
	AttrGate        uint32 = 0x00000800
	AttrFileRequest uint32 = 0x00001000
	AttrFileAttach  uint32 = 0x00002000
	AttrTruncFile   uint32 = 0x00004000
	AttrKillFile    uint32 = 0x00008000
	AttrReceiptReq  uint32 = 0x00010000
	AttrConfirmReq  uint32 = 0x00020000
	AttrOrphan      uint32 = 0x00040000
	AttrEncrypt     uint32 = 0x00080000
	AttrCompress    uint32 = 0x00100000
	AttrEscaped     uint32 = 0x00200000
	AttrFPU         uint32 = 0x00400000
	AttrTypeLocal   uint32 = 0x00800000
	AttrTypeEcho    uint32 = 0x01000000
	AttrTypeNet     uint32 = 0x02000000
	AttrNoDisp      uint32 = 0x20000000
	AttrLocked      uint32 = 0x40000000
	AttrDeleted     uint32 = 0x80000000
)

// Идентификаторы подполей.
const (
	SubOAddress     = 0
	SubDAddress     = 1
	SubSenderName   = 2
	SubReceiverName = 3
	SubMsgID        = 4
	SubReplyID      = 5
	SubSubject      = 6
	SubPID          = 7
	SubTrace        = 8
	SubEnclFile     = 9
	SubFTSKludge    = 2000
	SubSeenBy2D     = 2001
	SubPath2D       = 2002
	SubFlags        = 2003
	SubTZUTCInfo    = 2004
)

const (
	baseHeaderSize = 1024
	msgHeaderSize  = 76
	indexSize      = 8
	lastReadSize   = 16
	noOffset       = 0xFFFFFFFF
)

var signature = [4]byte{'J', 'A', 'M', 0}

// ErrNotFound — сообщения с таким номером нет или оно удалено.
var ErrNotFound = errors.New("jam: message not found")

// CRC считает CRC32 по правилам JAM: строка в нижнем регистре (ASCII),
// начальное значение 0xFFFFFFFF, без финального инвертирования.
func CRC(s string) uint32 {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return ^crc32.ChecksumIEEE(b)
}

// BaseHeader — заголовок базы (первые 1024 байта .jhr).
type BaseHeader struct {
	Signature   [4]byte
	DateCreated uint32
	ModCounter  uint32
	ActiveMsgs  uint32
	PasswordCRC uint32
	BaseMsgNum  uint32
	HighWater   uint32 // smapi хранит здесь highwater (поле Reserved)
	Reserved    [996]byte
}

// MsgHeader — фиксированная часть заголовка сообщения.
type MsgHeader struct {
	Signature     [4]byte
	Revision      uint16
	ReservedWord  uint16
	SubfieldLen   uint32
	TimesRead     uint32
	MsgIDCRC      uint32
	ReplyCRC      uint32
	ReplyTo       uint32
	Reply1st      uint32
	ReplyNext     uint32
	DateWritten   uint32
	DateReceived  uint32
	DateProcessed uint32
	MessageNumber uint32
	Attribute     uint32
	Attribute2    uint32
	TxtOffset     uint32
	TxtLen        uint32
	PasswordCRC   uint32
	Cost          uint32
}

// Subfield — подполе заголовка. Data — сырые байты (кодировка сообщения).
type Subfield struct {
	ID   uint16
	Data []byte
}

// Message — заголовок сообщения с подполями и (если запрошен) текстом.
type Message struct {
	MsgHeader
	Subfields []Subfield
	Text      []byte // CR-разделённые строки, без подполей-клуджей
}

// Field возвращает первое подполе с данным ID.
func (m *Message) Field(id uint16) string {
	for _, s := range m.Subfields {
		if s.ID == id {
			return string(s.Data)
		}
	}
	return ""
}

// Fields возвращает все подполя с данным ID.
func (m *Message) Fields(id uint16) []string {
	var out []string
	for _, s := range m.Subfields {
		if s.ID == id {
			out = append(out, string(s.Data))
		}
	}
	return out
}

// Deleted сообщает, помечено ли сообщение удалённым.
func (m *Message) Deleted() bool { return m.Attribute&AttrDeleted != 0 }

// Time переводит время JAM (локальное время узла в секундах с 1970) в
// time.Time. Зона не известна, поэтому время возвращается «как есть» в UTC.
func Time(v uint32) time.Time { return time.Unix(int64(v), 0).UTC() }

// Base — открытая база JAM. Path — путь без расширения.
type Base struct {
	Path string
	hdr  *os.File
	txt  *os.File
	idx  *os.File
}

// Open открывает базу на чтение (write=false) или на чтение и запись.
func Open(path string, write bool) (*Base, error) {
	flag := os.O_RDONLY
	if write {
		flag = os.O_RDWR
	}
	b := &Base{Path: path}
	var err error
	if b.hdr, err = os.OpenFile(path+".jhr", flag, 0); err != nil {
		return nil, err
	}
	if b.txt, err = os.OpenFile(path+".jdt", flag, 0); err != nil {
		b.Close()
		return nil, err
	}
	if b.idx, err = os.OpenFile(path+".jdx", flag, 0); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

// Close закрывает файлы базы (и снимает блокировку, если она была).
func (b *Base) Close() error {
	for _, f := range []*os.File{b.hdr, b.txt, b.idx} {
		if f != nil {
			f.Close()
		}
	}
	return nil
}

// Lock ставит блокировку записи на первый байт .jhr, как GoldED+ и smapi.
// Ждёт до timeout.
func (b *Base) Lock(timeout time.Duration) error {
	fl := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: io.SeekStart, Start: 0, Len: 1}
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.FcntlFlock(b.hdr.Fd(), syscall.F_SETLK, &fl)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("jam: база %s занята другой программой", b.Path)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Unlock снимает блокировку.
func (b *Base) Unlock() {
	fl := syscall.Flock_t{Type: syscall.F_UNLCK, Whence: io.SeekStart, Start: 0, Len: 1}
	syscall.FcntlFlock(b.hdr.Fd(), syscall.F_SETLK, &fl)
}

// Header читает заголовок базы.
func (b *Base) Header() (BaseHeader, error) {
	var h BaseHeader
	if err := binary.Read(io.NewSectionReader(b.hdr, 0, baseHeaderSize), binary.LittleEndian, &h); err != nil {
		return h, err
	}
	if h.Signature != signature {
		return h, fmt.Errorf("jam: %s.jhr: неверная сигнатура", b.Path)
	}
	return h, nil
}

func (b *Base) writeHeader(h *BaseHeader) error {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, h)
	_, err := b.hdr.WriteAt(buf.Bytes(), 0)
	return err
}

// Count — число записей в индексе (включая удалённые).
func (b *Base) Count() (uint32, error) {
	st, err := b.idx.Stat()
	if err != nil {
		return 0, err
	}
	return uint32(st.Size() / indexSize), nil
}

// Index — запись индекса.
type Index struct {
	UserCRC   uint32
	HdrOffset uint32
}

// Indexes читает весь индекс одной операцией.
func (b *Base) Indexes() ([]Index, error) {
	data, err := io.ReadAll(io.NewSectionReader(b.idx, 0, 1<<40))
	if err != nil {
		return nil, err
	}
	out := make([]Index, len(data)/indexSize)
	for i := range out {
		out[i].UserCRC = binary.LittleEndian.Uint32(data[i*8:])
		out[i].HdrOffset = binary.LittleEndian.Uint32(data[i*8+4:])
	}
	return out, nil
}

// ReadAt читает заголовок сообщения по смещению в .jhr; text — читать ли текст.
func (b *Base) ReadAt(off uint32, text bool) (*Message, error) {
	var m Message
	r := io.NewSectionReader(b.hdr, int64(off), 1<<31)
	if err := binary.Read(r, binary.LittleEndian, &m.MsgHeader); err != nil {
		return nil, err
	}
	if m.Signature != signature {
		return nil, fmt.Errorf("jam: %s: битый заголовок по смещению %d", b.Path, off)
	}
	if m.SubfieldLen > 1<<20 {
		return nil, fmt.Errorf("jam: %s: слишком длинные подполя", b.Path)
	}
	sf := make([]byte, m.SubfieldLen)
	if _, err := io.ReadFull(r, sf); err != nil {
		return nil, err
	}
	for p := 0; p+8 <= len(sf); {
		id := binary.LittleEndian.Uint16(sf[p:])
		n := int(binary.LittleEndian.Uint32(sf[p+4:]))
		p += 8
		if n < 0 || p+n > len(sf) {
			break
		}
		m.Subfields = append(m.Subfields, Subfield{ID: id, Data: sf[p : p+n]})
		p += n
	}
	if text && m.TxtLen > 0 {
		if m.TxtLen > 16<<20 {
			return nil, fmt.Errorf("jam: %s: слишком длинный текст", b.Path)
		}
		m.Text = make([]byte, m.TxtLen)
		if _, err := b.txt.ReadAt(m.Text, int64(m.TxtOffset)); err != nil && err != io.EOF {
			return nil, err
		}
		// Текст может быть дополнен нулями.
		if i := bytes.IndexByte(m.Text, 0); i >= 0 {
			m.Text = m.Text[:i]
		}
	}
	return &m, nil
}

// Read читает сообщение по номеру.
func (b *Base) Read(num uint32, text bool) (*Message, error) {
	h, err := b.Header()
	if err != nil {
		return nil, err
	}
	if num < h.BaseMsgNum {
		return nil, ErrNotFound
	}
	var ib [indexSize]byte
	if _, err := b.idx.ReadAt(ib[:], int64(num-h.BaseMsgNum)*indexSize); err != nil {
		return nil, ErrNotFound
	}
	off := binary.LittleEndian.Uint32(ib[4:])
	if off == noOffset {
		return nil, ErrNotFound
	}
	m, err := b.ReadAt(off, text)
	if err != nil {
		return nil, err
	}
	if m.Deleted() {
		return nil, ErrNotFound
	}
	return m, nil
}

// LastRead — запись lastread.
type LastRead struct {
	UserCRC  uint32
	UserID   uint32
	LastRead uint32
	HighRead uint32
}

// GetLastRead ищет lastread пользователя (по CRC имени в нижнем регистре).
func GetLastRead(path string, userCRC uint32) (LastRead, error) {
	data, err := os.ReadFile(path + ".jlr")
	if err != nil {
		if os.IsNotExist(err) {
			return LastRead{UserCRC: userCRC, UserID: userCRC}, nil
		}
		return LastRead{}, err
	}
	for p := 0; p+lastReadSize <= len(data); p += lastReadSize {
		if binary.LittleEndian.Uint32(data[p:]) == userCRC {
			return LastRead{
				UserCRC:  userCRC,
				UserID:   binary.LittleEndian.Uint32(data[p+4:]),
				LastRead: binary.LittleEndian.Uint32(data[p+8:]),
				HighRead: binary.LittleEndian.Uint32(data[p+12:]),
			}, nil
		}
	}
	return LastRead{UserCRC: userCRC, UserID: userCRC}, nil
}

// SetLastRead записывает lastread (запись пользователя обновляется на месте
// или добавляется в конец), как это делает GoldED+.
func SetLastRead(path string, lr LastRead) error {
	f, err := os.OpenFile(path+".jlr", os.O_RDWR|os.O_CREATE, 0o664)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	pos := int64(len(data) / lastReadSize * lastReadSize)
	for p := 0; p+lastReadSize <= len(data); p += lastReadSize {
		if binary.LittleEndian.Uint32(data[p:]) == lr.UserCRC {
			pos = int64(p)
			break
		}
	}
	var rec [lastReadSize]byte
	binary.LittleEndian.PutUint32(rec[0:], lr.UserCRC)
	binary.LittleEndian.PutUint32(rec[4:], lr.UserID)
	binary.LittleEndian.PutUint32(rec[8:], lr.LastRead)
	binary.LittleEndian.PutUint32(rec[12:], lr.HighRead)
	_, err = f.WriteAt(rec[:], pos)
	return err
}

// NewMessage — данные для нового сообщения. Строки уже в кодировке,
// в которой они будут записаны в базу.
type NewMessage struct {
	From, To, Subject string
	OrigAddr          string // "2:5023/23" (пусто для локальных эх)
	DestAddr          string // только для нетмейла
	MsgID, ReplyID    string // без "MSGID: "
	PID               string
	Kludges           []string // прочие клуджи без ^A, например "CHRS: CP866 2"
	Text              []byte   // строки через CR
	Attribute         uint32
	Written           time.Time // локальное время
	ReplyTo           uint32    // номер сообщения, на которое отвечаем (0 — нет)
}

// Append добавляет сообщение в конец базы и возвращает его номер.
// Вызывающий должен держать блокировку (Lock).
func (b *Base) Append(nm *NewMessage) (uint32, error) {
	h, err := b.Header()
	if err != nil {
		return 0, err
	}
	count, err := b.Count()
	if err != nil {
		return 0, err
	}
	num := h.BaseMsgNum + count

	var sf bytes.Buffer
	add := func(id uint16, s string) {
		if s == "" {
			return
		}
		binary.Write(&sf, binary.LittleEndian, id)
		binary.Write(&sf, binary.LittleEndian, uint16(0))
		binary.Write(&sf, binary.LittleEndian, uint32(len(s)))
		sf.WriteString(s)
	}
	add(SubSenderName, nm.From)
	add(SubOAddress, nm.OrigAddr)
	add(SubReceiverName, nm.To)
	add(SubDAddress, nm.DestAddr)
	add(SubSubject, nm.Subject)
	add(SubMsgID, nm.MsgID)
	add(SubReplyID, nm.ReplyID)
	add(SubPID, nm.PID)
	for _, k := range nm.Kludges {
		add(SubFTSKludge, k)
	}

	txtEnd, err := b.txt.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	hdrEnd, err := b.hdr.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if hdrEnd < baseHeaderSize {
		return 0, fmt.Errorf("jam: %s.jhr короче заголовка базы", b.Path)
	}

	written := uint32(nm.Written.Unix())
	mh := MsgHeader{
		Signature:     signature,
		Revision:      1,
		SubfieldLen:   uint32(sf.Len()),
		MsgIDCRC:      0xFFFFFFFF,
		ReplyCRC:      0xFFFFFFFF,
		ReplyTo:       nm.ReplyTo,
		DateWritten:   written,
		DateProcessed: written,
		MessageNumber: num,
		Attribute:     nm.Attribute,
		TxtOffset:     uint32(txtEnd),
		TxtLen:        uint32(len(nm.Text)),
		PasswordCRC:   0xFFFFFFFF,
	}
	if nm.MsgID != "" {
		mh.MsgIDCRC = CRC(nm.MsgID)
	}
	if nm.ReplyID != "" {
		mh.ReplyCRC = CRC(nm.ReplyID)
	}

	// Порядок как у GoldED+: текст, заголовок, индекс, заголовок базы.
	if _, err := b.txt.WriteAt(nm.Text, txtEnd); err != nil {
		return 0, err
	}
	var hb bytes.Buffer
	binary.Write(&hb, binary.LittleEndian, &mh)
	hb.Write(sf.Bytes())
	if _, err := b.hdr.WriteAt(hb.Bytes(), hdrEnd); err != nil {
		return 0, err
	}
	var ib [indexSize]byte
	binary.LittleEndian.PutUint32(ib[0:], CRC(nm.To))
	binary.LittleEndian.PutUint32(ib[4:], uint32(hdrEnd))
	if _, err := b.idx.WriteAt(ib[:], int64(count)*indexSize); err != nil {
		return 0, err
	}
	h.ActiveMsgs++
	h.ModCounter++
	if err := b.writeHeader(&h); err != nil {
		return 0, err
	}

	// Связать с исходным сообщением цепочку ответов.
	if nm.ReplyTo != 0 {
		b.linkReply(nm.ReplyTo, num)
	}
	return num, nil
}

// linkReply дописывает num в цепочку ответов на сообщение parent
// (Reply1st у родителя, затем ReplyNext у последнего ответа).
func (b *Base) linkReply(parent, num uint32) {
	off, ok := b.offsetOf(parent)
	if !ok {
		return
	}
	m, err := b.ReadAt(off, false)
	if err != nil {
		return
	}
	if m.Reply1st == 0 {
		b.putUint32(off+28, num) // поле Reply1st
		return
	}
	cur := m.Reply1st
	for i := 0; i < 10000; i++ {
		coff, ok := b.offsetOf(cur)
		if !ok {
			return
		}
		cm, err := b.ReadAt(coff, false)
		if err != nil {
			return
		}
		if cm.ReplyNext == 0 {
			b.putUint32(coff+32, num) // поле ReplyNext
			return
		}
		cur = cm.ReplyNext
	}
}

func (b *Base) offsetOf(num uint32) (uint32, bool) {
	h, err := b.Header()
	if err != nil || num < h.BaseMsgNum {
		return 0, false
	}
	var ib [indexSize]byte
	if _, err := b.idx.ReadAt(ib[:], int64(num-h.BaseMsgNum)*indexSize); err != nil {
		return 0, false
	}
	off := binary.LittleEndian.Uint32(ib[4:])
	return off, off != noOffset
}

func (b *Base) putUint32(off uint32, v uint32) error {
	var x [4]byte
	binary.LittleEndian.PutUint32(x[:], v)
	_, err := b.hdr.WriteAt(x[:], int64(off))
	return err
}

// SetAttribute меняет атрибуты сообщения (например, снимает пометку
// прочитанности или помечает удалённым). При удалении обновляет индекс и
// счётчик активных сообщений, как GoldED+ (без жёсткого удаления).
// Вызывающий должен держать блокировку.
func (b *Base) SetAttribute(num uint32, set, clear uint32) error {
	off, ok := b.offsetOf(num)
	if !ok {
		return ErrNotFound
	}
	m, err := b.ReadAt(off, false)
	if err != nil {
		return err
	}
	wasDeleted := m.Deleted()
	attr := (m.Attribute | set) &^ clear
	if err := b.putUint32(off+52, attr); err != nil { // поле Attribute
		return err
	}
	nowDeleted := attr&AttrDeleted != 0
	h, err := b.Header()
	if err != nil {
		return err
	}
	if nowDeleted && !wasDeleted {
		if h.ActiveMsgs > 0 {
			h.ActiveMsgs--
		}
		var x [4]byte
		binary.LittleEndian.PutUint32(x[:], 0xFFFFFFFF)
		b.idx.WriteAt(x[:], int64(num-h.BaseMsgNum)*indexSize) // UserCRC
	} else if wasDeleted && !nowDeleted {
		h.ActiveMsgs++
	}
	h.ModCounter++
	return b.writeHeader(&h)
}

// SplitKludges разбирает подполя-клуджи в строки вида "MSGID: ...",
// в том порядке, в каком их показывает GoldED+.
func (m *Message) Kludges() []string {
	var out []string
	for _, s := range m.Subfields {
		d := string(s.Data)
		switch s.ID {
		case SubMsgID:
			out = append(out, "MSGID: "+d)
		case SubReplyID:
			out = append(out, "REPLY: "+d)
		case SubPID:
			out = append(out, "PID: "+d)
		case SubTrace:
			out = append(out, "Via "+d)
		case SubFTSKludge:
			out = append(out, d)
		case SubFlags:
			out = append(out, "FLAGS "+d)
		case SubTZUTCInfo:
			out = append(out, "TZUTC: "+d)
		}
	}
	return out
}

// SeenByPath возвращает строки SEEN-BY и PATH.
func (m *Message) SeenByPath() (seen, path []string) {
	for _, s := range m.Subfields {
		switch s.ID {
		case SubSeenBy2D:
			seen = append(seen, "SEEN-BY: "+string(s.Data))
		case SubPath2D:
			path = append(path, "PATH: "+string(s.Data))
		}
	}
	return
}

// Chrs возвращает значение клуджа CHRS (или CHARSET), например "CP866 2".
func (m *Message) Chrs() string {
	for _, s := range m.Subfields {
		if s.ID != SubFTSKludge {
			continue
		}
		d := string(s.Data)
		for _, p := range []string{"CHRS: ", "CHRS:", "CHARSET: "} {
			if strings.HasPrefix(strings.ToUpper(d), p) {
				return strings.TrimSpace(d[len(p):])
			}
		}
	}
	// Клудж может оказаться и в тексте.
	for _, line := range bytes.Split(m.Text, []byte{'\r'}) {
		if len(line) > 6 && line[0] == 1 && bytes.HasPrefix(bytes.ToUpper(line[1:]), []byte("CHRS:")) {
			return strings.TrimSpace(string(line[6:]))
		}
	}
	return ""
}

// Package ftn — общие вещи Fidonet: кодировки по клуджу CHRS, адреса,
// цитирование в стиле GoldED+.
package ftn

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// CharsetFor возвращает кодировку по значению клуджа CHRS ("CP866 2").
// Без CHRS считаем CP866 — так в golded.cfg задано XLATIMPORT CP866, и так
// пишут почти все русские узлы.
func CharsetFor(chrs string) (name string, enc encoding.Encoding) {
	f := strings.Fields(strings.ToUpper(chrs))
	if len(f) == 0 {
		return "CP866", charmap.CodePage866
	}
	switch f[0] {
	case "UTF-8", "UTF8":
		return "UTF-8", nil
	case "KOI8-R", "KOI8":
		return "KOI8-R", charmap.KOI8R
	case "KOI8-U":
		return "KOI8-U", charmap.KOI8U
	case "CP1251", "WINDOWS-1251":
		return "CP1251", charmap.Windows1251
	case "LATIN-1", "ISO-8859-1", "CP1252":
		return "LATIN-1", charmap.ISO8859_1
	case "CP437":
		return "CP437", charmap.CodePage437
	default: // CP866, +7_FIDO, IBMPC, ALT и прочее — в RU-зоне это CP866
		return "CP866", charmap.CodePage866
	}
}

// Decode перекодирует байты сообщения в UTF-8.
func Decode(b []byte, chrs string) string {
	_, enc := CharsetFor(chrs)
	if enc == nil {
		if utf8.Valid(b) {
			return string(b)
		}
		enc = charmap.CodePage866
	}
	s, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

// Encode перекодирует UTF-8 в кодировку для записи; символы, которых в
// ней нет, заменяются похожими или '?'.
func Encode(s string, enc encoding.Encoding) []byte {
	if enc == nil {
		return []byte(s)
	}
	e := enc.NewEncoder()
	var out []byte
	for _, r := range s {
		b, err := e.Bytes([]byte(string(r)))
		if err != nil {
			b = []byte(fallback(r))
		}
		out = append(out, b...)
	}
	return out
}

func fallback(r rune) string {
	switch r {
	case '«', '»', '„', '“', '”':
		return "\""
	case '‘', '’', '‚':
		return "'"
	case '—', '–', '−':
		return "-"
	case '…':
		return "..."
	case '№':
		return "N"
	case 'ё':
		return "е"
	case 'Ё':
		return "Е"
	case ' ':
		return " "
	}
	return "?"
}

// Addr — адрес FTN zone:net/node.point@domain.
type Addr struct {
	Zone, Net, Node, Point int
}

// ParseAddr разбирает "2:5023/23", "2:5023/23.1", "2:5023/23@fidonet",
// а также "5023/23" и "/23" относительно base.
func ParseAddr(s string, base Addr) (Addr, error) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	a := base
	a.Point = 0
	if s == "" {
		return a, fmt.Errorf("пустой адрес")
	}
	num := func(x string) (int, error) {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 || n > 65535 {
			return 0, fmt.Errorf("неверный адрес %q", s)
		}
		return n, nil
	}
	rest := s
	var err error
	if i := strings.IndexByte(rest, ':'); i >= 0 {
		if a.Zone, err = num(rest[:i]); err != nil {
			return a, err
		}
		rest = rest[i+1:]
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		if i > 0 {
			if a.Net, err = num(rest[:i]); err != nil {
				return a, err
			}
		}
		rest = rest[i+1:]
	} else if strings.Contains(s, ":") {
		return a, fmt.Errorf("неверный адрес %q", s)
	}
	if i := strings.IndexByte(rest, '.'); i >= 0 {
		if a.Point, err = num(rest[i+1:]); err != nil {
			return a, err
		}
		rest = rest[:i]
	}
	if rest != "" {
		if a.Node, err = num(rest); err != nil {
			return a, err
		}
	}
	if a.Zone == 0 || a.Net == 0 {
		return a, fmt.Errorf("неверный адрес %q", s)
	}
	return a, nil
}

func (a Addr) String() string {
	s := fmt.Sprintf("%d:%d/%d", a.Zone, a.Net, a.Node)
	if a.Point != 0 {
		s += fmt.Sprintf(".%d", a.Point)
	}
	return s
}

// Initials — инициалы для цитаты, как в GoldED+: "Igor Zakharov" → "IZ".
func Initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(w)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, unicode.ToUpper(r))
		}
		if len(out) == 3 {
			break
		}
	}
	if len(out) == 0 {
		return "XX"
	}
	return string(out)
}

// QuotePrefix — найденный в строке префикс цитаты (" IZ> ", " IZ>> ") и
// уровень вложенности. Если строка не цитата, level = 0.
func QuotePrefix(line string) (prefix string, level int) {
	// Цитата: до 11 символов, без пробелов внутри инициалов, затем '>'.
	i := 0
	for i < len(line) && i < 12 && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && j-i < 10 && line[j] != '>' && line[j] != '<' && line[j] != ' ' {
		j++
	}
	if j >= len(line) || line[j] != '>' {
		return "", 0
	}
	k := j
	for k < len(line) && line[k] == '>' {
		k++
	}
	level = k - j
	if k < len(line) && line[k] == ' ' {
		k++
	}
	return line[:k], level
}

// Quote цитирует текст в стиле GoldED+: " IZ> строка"; уже цитированные
// строки получают ещё один '>' (" IZ>> строка"); пустые строки остаются
// пустыми; клуджи, теарлайн, Origin и SEEN-BY не цитируются.
func Quote(lines []string, initials string) []string {
	var out []string
	for _, l := range lines {
		t := strings.TrimRight(l, " ")
		switch {
		case t == "":
			out = append(out, "")
			continue
		case strings.HasPrefix(t, "\x01"),
			strings.HasPrefix(t, "SEEN-BY:"),
			t == "---" || strings.HasPrefix(t, "--- "),
			strings.HasPrefix(t, " * Origin:"):
			continue
		}
		if p, lvl := QuotePrefix(t); lvl > 0 {
			// Добавляем ещё один '>' после существующих.
			trim := strings.TrimRight(p, " ")
			out = append(out, trim+">"+" "+strings.TrimPrefix(t, p))
			continue
		}
		out = append(out, " "+initials+"> "+t)
	}
	// Убираем пустые строки в конце.
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

package ftn

import (
	"strings"
	"time"
)

// Режимы шаблона, как в GoldED+.
const (
	ModeNew     = "new"     // новое письмо (Ins, E)
	ModeReply   = "reply"   // ответ без цитаты (R)
	ModeQuoted  = "quoted"  // ответ с цитатой (Q)
	ModeComment = "comment" // комментарий (G)
)

// TemplateData — подстановки для шаблона.
type TemplateData struct {
	Mode   string
	Moved  bool   // ответ в другую область (N)
	Me     string // текущий пользователь (CName)
	MyAddr string
	To     string // получатель нового письма (DName нового письма)
	// Исходное письмо (для ответов).
	OName, OAddr, ODName string // от кого, адрес, кому было адресовано
	OEcho                string
	ODate                time.Time
	Quote                []string // уже процитированный текст
	Subject              string
}

// cursorMark — позиция курсора (@Position) в результате.
const cursorMark = "\x00CURSOR\x00"

// Expand разворачивает шаблон GoldED+ (golded.tpl). Возвращает строки и
// номер строки, где должен стоять курсор (@Position).
//
// Поддерживаются: комментарии ';', условные строки @New/@Reply/@Quoted/
// @Comment/@Moved (строки @Changed/@Forward/@Quotebuf/@Message пропускаются),
// @Position, @Quote, @pseudo/@CFName/@CName/@CAddr/@OName/@OAddr/@ODate/
// @OTime/@DName/@OEcho/@Subject с вариантами {me}{you}.
func Expand(tpl []string, d TemplateData) (lines []string, cursor int) {
	cursor = -1
	for _, raw := range tpl {
		if strings.HasPrefix(raw, ";") {
			continue
		}
		line := raw
		// Условные префиксы (могут идти подряд: "@Reply@Position").
		keep := true
		for {
			low := strings.ToLower(line)
			matched := false
			for _, c := range []struct {
				tok string
				ok  bool
			}{
				// Длинные маркеры раньше коротких (@quotebuf раньше @quoted).
				{"@loadlanguage", false},
				{"@quotebuf", false},
				{"@quoted", d.Mode == ModeQuoted},
				{"@comment", d.Mode == ModeComment},
				{"@changed", false},
				{"@forward", false},
				{"@message", false},
				{"@reply", d.Mode == ModeReply},
				{"@moved", d.Moved},
				{"@new", d.Mode == ModeNew},
			} {
				// Как в GoldED+: маркер распознаётся по началу строки, сразу
				// за ним может идти текст («@ReplyAnswering a msg…»).
				if strings.HasPrefix(low, c.tok) {
					if !c.ok {
						keep = false
					}
					line = line[len(c.tok):]
					matched = true
					break
				}
			}
			if !matched || !keep {
				break
			}
		}
		if !keep {
			continue
		}
		// @Quote — вставка цитаты целиком.
		if strings.EqualFold(strings.TrimSpace(line), "@quote") {
			if d.Mode == ModeQuoted || d.Mode == ModeComment {
				lines = append(lines, d.Quote...)
			}
			continue
		}
		lines = append(lines, substitute(line, d))
	}
	for i, l := range lines {
		if strings.Contains(l, cursorMark) {
			lines[i] = strings.ReplaceAll(l, cursorMark, "")
			if cursor < 0 {
				cursor = i
			}
		}
	}
	if cursor < 0 {
		cursor = len(lines)
	}
	return lines, cursor
}

func isTokenChar(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func firstName(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return name
	}
	return f[0]
}

// variant: @OName{me}{you} — первый вариант, если это я; второй, если это
// получатель нового письма; иначе само имя.
func variant(name string, d TemplateData, a, b string) string {
	switch {
	case strings.EqualFold(name, d.Me):
		return a
	case strings.EqualFold(name, d.To):
		return b
	}
	return name
}

func substitute(line string, d TemplateData) string {
	var out strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '@' {
			out.WriteByte(line[i])
			i++
			continue
		}
		j := i + 1
		for j < len(line) && isTokenChar(strings.ToLower(line), j) {
			j++
		}
		tok := strings.ToLower(line[i+1 : j])
		// Необязательные варианты {a}{b}.
		var alts []string
		k := j
		for len(alts) < 2 && k < len(line) && line[k] == '{' {
			e := strings.IndexByte(line[k:], '}')
			if e < 0 {
				break
			}
			alts = append(alts, line[k+1:k+e])
			k += e + 1
		}
		val, ok := "", true
		withAlts := func(name string) string {
			if len(alts) == 2 {
				return variant(name, d, alts[0], alts[1])
			}
			return name
		}
		switch tok {
		case "position":
			val = cursorMark
		case "pseudo":
			val = firstName(d.To)
		case "cfname":
			val = firstName(d.Me)
		case "cname":
			val = d.Me
		case "caddr":
			val = d.MyAddr
		case "oname":
			val = withAlts(d.OName)
		case "ofname":
			val = firstName(d.OName)
		case "oaddr":
			val = d.OAddr
		case "dname":
			val = withAlts(d.ODName)
		case "dfname":
			val = firstName(d.ODName)
		case "odate":
			val = d.ODate.Format("02 Jan 06")
		case "otime":
			val = d.ODate.Format("15:04")
		case "oecho":
			val = d.OEcho
		case "subject":
			val = d.Subject
		case "cdate":
			val = time.Now().Format("02 Jan 06")
		case "ctime":
			val = time.Now().Format("15:04")
		default:
			ok = false
		}
		if !ok {
			out.WriteByte('@')
			i++
			continue
		}
		out.WriteString(val)
		if len(alts) > 0 && (tok == "oname" || tok == "dname") {
			i = k
		} else {
			i = j
		}
	}
	return out.String()
}

// Package config читает настройки узла: список областей из fidoconfig
// (Husky) и пользовательские настройки из golded.cfg.
package config

import (
	"bufio"
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// Типы областей.
const (
	Net   = "net"
	Echo  = "echo"
	Local = "local"
	Bad   = "bad"
	Dupe  = "dupe"
)

// Area — область сообщений.
type Area struct {
	Tag   string
	Type  string
	Path  string // путь к базе без расширения
	Desc  string
	JAM   bool // поддерживается только JAM
	Group string
}

// Areas — области из fidoconfig: нетмейл, эхи, локальные, BAD, DUPE —
// в порядке появления в конфиге, сгруппированные по типу.
// EchoTossLog — путь из echotosslog (для экспорта новых писем hpt).
type Fido struct {
	Areas       []Area
	EchoTossLog string
	Sysop       string
	Address     string
}

// ReadFido читает fidoconfig с учётом include.
func ReadFido(path string) (*Fido, error) {
	f := &Fido{}
	var byType = map[string][]Area{}
	if err := readFidoFile(path, f, byType, 0); err != nil {
		return nil, err
	}
	for _, t := range []string{Net, Echo, Local, Bad, Dupe} {
		f.Areas = append(f.Areas, byType[t]...)
	}
	return f, nil
}

func readFidoFile(path string, f *Fido, byType map[string][]Area, depth int) error {
	if depth > 10 {
		return fmt.Errorf("fidoconfig: слишком глубокие include")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		words := splitWords(line)
		if len(words) == 0 {
			continue
		}
		kw := strings.ToLower(words[0])
		switch kw {
		case "include":
			if len(words) > 1 {
				inc := words[1]
				if !filepath.IsAbs(inc) {
					inc = filepath.Join(filepath.Dir(path), inc)
				}
				if err := readFidoFile(inc, f, byType, depth+1); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
		case "echotosslog":
			if len(words) > 1 {
				f.EchoTossLog = words[1]
			}
		case "sysop":
			f.Sysop = strings.Join(words[1:], " ")
		case "address":
			if f.Address == "" && len(words) > 1 {
				f.Address = words[1]
			}
		case "netmailarea", "echoarea", "localarea", "badarea", "dupearea":
			if len(words) < 3 {
				continue
			}
			a := Area{Tag: words[1], Path: words[2]}
			a.Type = map[string]string{"netmailarea": Net, "echoarea": Echo, "localarea": Local,
				"badarea": Bad, "dupearea": Dupe}[kw]
			for i := 3; i < len(words); i++ {
				switch strings.ToLower(words[i]) {
				case "-b":
					if i+1 < len(words) {
						a.JAM = strings.EqualFold(words[i+1], "jam")
						i++
					}
				case "-d":
					if i+1 < len(words) {
						a.Desc = words[i+1]
						i++
					}
				case "-g":
					if i+1 < len(words) {
						a.Group = words[i+1]
						i++
					}
				}
			}
			if strings.EqualFold(a.Path, "passthrough") {
				continue
			}
			byType[a.Type] = append(byType[a.Type], a)
		}
	}
	return sc.Err()
}

// splitWords делит строку на слова с учётом кавычек.
func splitWords(s string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	has := false
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
			has = true
		case (r == ' ' || r == '\t') && !inQ:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

// GoldED — нужные WebDed настройки из golded.cfg.
type GoldED struct {
	UserName  string
	Address   string
	AKAs      []string
	Origins   []string // строки Origin (ORIGIN "..." или @файл)
	Template  string   // полный путь к шаблону
	NodePath  string
	LocalSet  string // XLATLOCALSET, кодировка golded.cfg и файлов шаблонов
	ExportSet string // XLATEXPORT, кодировка исходящих писем
}

// ReadGoldED читает golded.cfg. Файл в кодировке XLATLOCALSET (обычно KOI8-R).
func ReadGoldED(path string) (*GoldED, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	g := &GoldED{LocalSet: "KOI8-R", ExportSet: "CP866"}
	text := decodeLocal(raw, "KOI8-R")
	var templatePath, templateFile string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || line[0] == ';' || line[0] == '/' {
			continue
		}
		kw, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToUpper(kw) {
		case "USERNAME":
			if g.UserName == "" {
				g.UserName = strings.Trim(strings.SplitN(rest, ",", 2)[0], "\" ")
			}
		case "ADDRESS":
			if g.Address == "" {
				g.Address = strings.Fields(rest + " x")[0]
			}
		case "AKA":
			g.AKAs = append(g.AKAs, strings.Fields(rest + " x")[0])
		case "ORIGIN":
			if strings.HasPrefix(rest, "@") {
				if lines, err := readLines(strings.TrimPrefix(rest, "@"), g.LocalSet); err == nil {
					g.Origins = append(g.Origins, lines...)
				}
			} else {
				g.Origins = append(g.Origins, strings.Trim(rest, "\""))
			}
		case "TEMPLATEPATH":
			templatePath = rest
		case "TEMPLATE":
			if templateFile == "" {
				templateFile = splitWords(rest)[0]
			}
		case "NODEPATH":
			g.NodePath = rest
		case "XLATLOCALSET":
			g.LocalSet = rest
		case "XLATEXPORT":
			g.ExportSet = rest
		}
	}
	if templateFile != "" {
		if !filepath.IsAbs(templateFile) {
			templateFile = filepath.Join(templatePath, templateFile)
		}
		g.Template = templateFile
	}
	return g, nil
}

// RandomOrigin — случайная строка Origin (как ORIGIN @файл в GoldED+).
func (g *GoldED) RandomOrigin() string {
	if len(g.Origins) == 0 {
		return ""
	}
	return g.Origins[rand.IntN(len(g.Origins))]
}

// ReadTemplate читает шаблон сообщения в UTF-8.
func (g *GoldED) ReadTemplate() ([]string, error) {
	if g.Template == "" {
		return nil, os.ErrNotExist
	}
	return readLinesRaw(g.Template, g.LocalSet)
}

func readLines(path, set string) ([]string, error) {
	lines, err := readLinesRaw(path, set)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

func readLinesRaw(path, set string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(decodeLocal(raw, set), "\r", "")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n"), nil
}

func decodeLocal(b []byte, set string) string {
	var cm *charmap.Charmap
	switch strings.ToUpper(set) {
	case "KOI8-R", "KOI8":
		cm = charmap.KOI8R
	case "CP866", "IBMPC":
		cm = charmap.CodePage866
	case "CP1251":
		cm = charmap.Windows1251
	default:
		return string(b)
	}
	s, err := cm.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

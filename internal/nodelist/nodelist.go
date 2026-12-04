// Package nodelist ищет узлы в текстовом нодлисте Fidonet (NODELIST.nnn).
package nodelist

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/encoding/charmap"
)

// Node — запись нодлиста.
type Node struct {
	Addr     string `json:"addr"`
	System   string `json:"system"`
	Location string `json:"location"`
	Sysop    string `json:"sysop"`
	Status   string `json:"status,omitempty"` // Hub, Host, Pvt, Hold, Down…
}

// List — нодлист в памяти; перечитывается, когда меняется файл.
type List struct {
	Dir  string
	mu   sync.Mutex
	file string
	mod  time.Time
	all  []Node
}

// latest — самый свежий NODELIST.* в каталоге (по времени изменения).
func (l *List) latest() (string, time.Time) {
	matches, _ := filepath.Glob(filepath.Join(l.Dir, "[Nn][Oo][Dd][Ee][Ll][Ii][Ss][Tt].[0-9]*"))
	var best string
	var bt time.Time
	for _, m := range matches {
		if st, err := os.Stat(m); err == nil && st.Mode().IsRegular() && st.ModTime().After(bt) {
			best, bt = m, st.ModTime()
		}
	}
	return best, bt
}

func (l *List) load() error {
	file, mod := l.latest()
	if file == "" {
		l.all = nil
		return nil
	}
	if file == l.file && mod.Equal(l.mod) {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := charmap.CodePage866.NewDecoder()
	var all []Node
	zone, net := 0, 0
	sc := bufio.NewScanner(dec.Reader(f))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r\x1a")
		if line == "" || line[0] == ';' {
			continue
		}
		p := strings.Split(line, ",")
		if len(p) < 5 {
			continue
		}
		num, err := strconv.Atoi(p[1])
		if err != nil {
			continue
		}
		kw := p[0]
		node := num
		switch strings.ToLower(kw) {
		case "zone":
			zone, net, node = num, num, 0
		case "region", "host":
			net, node = num, 0
		}
		clean := func(s string) string { return strings.ReplaceAll(s, "_", " ") }
		all = append(all, Node{
			Addr:     strconv.Itoa(zone) + ":" + strconv.Itoa(net) + "/" + strconv.Itoa(node),
			System:   clean(p[2]),
			Location: clean(p[3]),
			Sysop:    clean(p[4]),
			Status:   kw,
		})
	}
	if err := sc.Err(); err != nil {
		return err
	}
	l.file, l.mod, l.all = file, mod, all
	return nil
}

// Search ищет по точному адресу или по части имени сисопа / названия станции.
// Совпадения по имени с начала идут первыми.
func (l *List) Search(q string, limit int) ([]Node, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.load(); err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	lq := strings.ToLower(q)
	type hit struct {
		n     Node
		score int
	}
	var hits []hit
	for _, n := range l.all {
		s := strings.ToLower(n.Sysop)
		switch {
		case n.Addr == q:
			hits = append(hits, hit{n, 0})
		case s == lq:
			hits = append(hits, hit{n, 1})
		case strings.HasPrefix(s, lq):
			hits = append(hits, hit{n, 2})
		case strings.Contains(s, lq):
			hits = append(hits, hit{n, 3})
		case strings.Contains(strings.ToLower(n.System), lq):
			hits = append(hits, hit{n, 4})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Node, len(hits))
	for i, h := range hits {
		out[i] = h.n
	}
	return out, nil
}

// File — имя используемого файла нодлиста.
func (l *List) File() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.load()
	return filepath.Base(l.file)
}

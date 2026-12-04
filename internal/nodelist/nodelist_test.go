package nodelist

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	text := ";A test\r\nZone,2,Europe,Somewhere,Zone_Coord,-Unpublished-,300\r\n" +
		"Region,50,Russia,Moscow,Reg_Coord,-Unpublished-,300\r\n" +
		"Host,5023,Kaluga_Net,Kaluga,Igor_Zakharov,-Unpublished-,300\r\n" +
		",11,ZIV_&_Co,Kaluga,Igor_Zakharov,-Unpublished-,300,IBN\r\n" +
		",23,Keep_calm,Калуга,Vlad_Kondratyev,-Unpublished-,300,IBN\r\n" +
		"Pvt,24,Dima,Kaluga,Dmitri_Kamenski,-Unpublished-,300\r\n"
	raw, _ := charmap.CodePage866.NewEncoder().String(text)
	os.WriteFile(filepath.Join(dir, "NODELIST.296"), []byte(raw), 0o644)
	l := &List{Dir: dir}
	res, err := l.Search("vlad", 10)
	if err != nil || len(res) != 1 || res[0].Addr != "2:5023/23" || res[0].Location != "Калуга" {
		t.Fatalf("%+v %v", res, err)
	}
	res, _ = l.Search("Igor Zakharov", 10)
	if len(res) != 2 || res[0].Addr != "2:5023/0" || res[1].Addr != "2:5023/11" {
		t.Fatalf("%+v", res)
	}
	res, _ = l.Search("2:5023/24", 10)
	if len(res) != 1 || res[0].Sysop != "Dmitri Kamenski" || res[0].Status != "Pvt" {
		t.Fatalf("%+v", res)
	}
	if l.File() != "NODELIST.296" {
		t.Fatal(l.File())
	}
}

func TestSnapshot(t *testing.T) {
	dir := os.Getenv("WEBDED_NODELIST")
	if dir == "" {
		t.Skip()
	}
	l := &List{Dir: dir}
	for _, q := range []string{"Igor Zakharov", "Kamenski", "2:5023/11"} {
		r, err := l.Search(q, 3)
		t.Logf("%s → %+v %v", q, r, err)
	}
}

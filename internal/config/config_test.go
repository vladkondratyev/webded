package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFido(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "areas"), []byte(
		"EchoArea ru.test /mb/ru.test -b jam -d \"Тестовая эха\" 2:5023/11\n"+
			"EchoArea pass passthrough 2:5023/11\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "config"), []byte(
		"# comment\nsysop Vlad\naddress 2:5023/23\necho TossLog /log/toss.log\n"+
			"EchoTossLog /log/toss.log\n"+
			"include "+filepath.Join(dir, "links-missing")+"\n"+
			"BadArea BAD /mb/bad -b jam\n"+
			"NetmailArea NETMAIL /mb/netmail -b jam\n"+
			"include "+filepath.Join(dir, "areas")+"\n"), 0o644)
	f, err := ReadFido(filepath.Join(dir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	var tags []string
	for _, a := range f.Areas {
		tags = append(tags, a.Tag+":"+a.Type)
	}
	if strings.Join(tags, " ") != "NETMAIL:net ru.test:echo BAD:bad" {
		t.Fatalf("области: %v", tags)
	}
	if f.Areas[1].Desc != "Тестовая эха" || !f.Areas[1].JAM || f.EchoTossLog != "/log/toss.log" || f.Address != "2:5023/23" {
		t.Fatalf("%+v %+v", f.Areas[1], f)
	}
}

// WEBDED_SNAPSHOT_ETC — каталог с config, areas и golded.cfg из снимка узла.
func TestSnapshotConfig(t *testing.T) {
	dir := os.Getenv("WEBDED_SNAPSHOT_ETC")
	if dir == "" {
		t.Skip()
	}
	f, err := ReadFido(filepath.Join(dir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range f.Areas {
		t.Logf("%-20s %-5s jam=%v %s", a.Tag, a.Type, a.JAM, a.Path)
	}
	t.Logf("echotosslog=%s", f.EchoTossLog)
	g, err := ReadGoldED(filepath.Join(dir, "golded.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("user=%q addr=%q origins=%d first=%q template=%s export=%s", g.UserName, g.Address, len(g.Origins), g.Origins[0], g.Template, g.ExportSet)
	tpl, err := g.ReadTemplate()
	t.Logf("template lines=%d err=%v", len(tpl), err)
}

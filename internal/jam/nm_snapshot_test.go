package jam

import (
	"os"
	"strings"
	"testing"
)

func TestSnapshotMyNetmail(t *testing.T) {
	dir := os.Getenv("WEBDED_SNAPSHOT")
	if dir == "" {
		t.Skip()
	}
	b, _ := Open(dir+"/netmail", false)
	defer b.Close()
	idx, _ := b.Indexes()
	n := 0
	for _, ix := range idx {
		m, err := b.ReadAt(ix.HdrOffset, true)
		if err != nil || m.Field(SubSenderName) != "Vlad Kondratyev" || strings.EqualFold(m.Field(SubReceiverName), "areafix") {
			continue
		}
		n++
		if n > 2 {
			break
		}
		t.Logf("#%d attr=%08x %s -> %s (%s) subj=%q kl=%q", m.MessageNumber, m.Attribute, m.Field(SubOAddress), m.Field(SubDAddress), m.Field(SubReceiverName), m.Field(SubSubject), m.Kludges())
		txt := string(m.Text)
		if i := strings.Index(txt, "\r---"); i >= 0 {
			t.Logf("   tail=%q", txt[i:])
		}
	}
}

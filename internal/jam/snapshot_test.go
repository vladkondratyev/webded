package jam

import (
	"os"
	"strings"
	"testing"
)

// Проверка на реальном снимке баз: WEBDED_SNAPSHOT=/путь/к/msgbase go test -run Snapshot -v
func TestSnapshot(t *testing.T) {
	dir := os.Getenv("WEBDED_SNAPSHOT")
	if dir == "" {
		t.Skip("WEBDED_SNAPSHOT не задан")
	}
	me := CRC("Vlad Kondratyev")
	for _, area := range []string{"netmail", "klg.talk", "ru.fidonet.today"} {
		b, err := Open(dir+"/"+area, false)
		if err != nil {
			t.Fatal(err)
		}
		h, _ := b.Header()
		idx, _ := b.Indexes()
		bad := 0
		var last *Message
		for i, ix := range idx {
			if ix.HdrOffset == noOffset {
				continue
			}
			m, err := b.ReadAt(ix.HdrOffset, true)
			if err != nil {
				t.Fatalf("%s #%d: %v", area, i, err)
			}
			if !m.Deleted() && ix.UserCRC != CRC(m.Field(SubReceiverName)) {
				bad++
			}
			last = m
		}
		lr, _ := GetLastRead(dir+"/"+area, me)
		t.Logf("%s: base=%d active=%d idx=%d crcMismatch=%d lastread=%+v", area, h.BaseMsgNum, h.ActiveMsgs, len(idx), bad, lr)
		if last != nil {
			t.Logf("  last #%d attr=%08x from=%q to=%q subj=%q chrs=%q", last.MessageNumber, last.Attribute,
				last.Field(SubSenderName), last.Field(SubReceiverName), last.Field(SubSubject), last.Chrs())
			t.Logf("  kludges=%q", last.Kludges())
			txt := strings.ReplaceAll(string(last.Text), "\r", "\n")
			if len(txt) > 300 {
				txt = txt[:300]
			}
			t.Logf("  text(raw)=%q", txt)
		}
		b.Close()
	}
}

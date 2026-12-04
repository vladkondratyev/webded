package jam

import (
	"testing"
	"unsafe"
)

// Смещения полей, которые пишутся точечно (putUint32), должны совпадать
// с раскладкой MsgHeader.
func TestHeaderOffsets(t *testing.T) {
	var h MsgHeader
	for name, got := range map[string]uintptr{
		"Reply1st":  unsafe.Offsetof(h.Reply1st),
		"ReplyNext": unsafe.Offsetof(h.ReplyNext),
		"Attribute": unsafe.Offsetof(h.Attribute),
	} {
		want := map[string]uintptr{"Reply1st": 28, "ReplyNext": 32, "Attribute": 52}[name]
		if got != want {
			t.Errorf("%s: %d, ожидалось %d", name, got, want)
		}
	}
	if unsafe.Sizeof(h) != msgHeaderSize {
		t.Errorf("размер MsgHeader %d", unsafe.Sizeof(h))
	}
}

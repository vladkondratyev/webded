package ftn

import (
	"reflect"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestAddr(t *testing.T) {
	base := Addr{2, 5023, 23, 0}
	for in, want := range map[string]string{
		"2:5023/11":         "2:5023/11",
		"2:5023/11.1":       "2:5023/11.1",
		"2:5023/11@fidonet": "2:5023/11",
		"5020/1":            "2:5020/1",
		"/24":               "2:5023/24",
		"2:50/0":            "2:50/0",
	} {
		a, err := ParseAddr(in, base)
		if err != nil || a.String() != want {
			t.Errorf("%q → %v %v, ожидалось %s", in, a, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "2:x/1", "2:5023"} {
		if _, err := ParseAddr(bad, base); err == nil {
			t.Errorf("%q принят", bad)
		}
	}
}

func TestCharset(t *testing.T) {
	cp866 := Encode("Привет, мир — «ok»", charmap.CodePage866)
	if got := Decode(cp866, ""); got != "Привет, мир - \"ok\"" {
		t.Errorf("CP866 по умолчанию: %q", got)
	}
	if got := Decode(cp866, "CP866 2"); got != "Привет, мир - \"ok\"" {
		t.Errorf("CHRS CP866: %q", got)
	}
	koi := Encode("Ёлка", charmap.KOI8R)
	if got := Decode(koi, "KOI8-R 2"); got != "Ёлка" {
		t.Errorf("KOI8-R: %q", got)
	}
	if got := Decode([]byte("Юникод ✓"), "UTF-8 4"); got != "Юникод ✓" {
		t.Errorf("UTF-8: %q", got)
	}
}

func TestQuote(t *testing.T) {
	if Initials("Igor Zakharov") != "IZ" || Initials("Vlad") != "V" || Initials("Игорь Захаров") != "ИЗ" {
		t.Error("инициалы")
	}
	in := []string{
		"Привет!",
		"",
		" VK> старая цитата",
		" VK>> ещё старее",
		"",
		"--- GoldED+/LNX 1.1.5",
		" * Origin: test (2:5023/23)",
	}
	want := []string{
		" IZ> Привет!",
		"",
		" VK>> старая цитата",
		" VK>>> ещё старее",
	}
	if got := Quote(in, "IZ"); !reflect.DeepEqual(got, want) {
		t.Errorf("Quote:\n%q\nожидалось\n%q", got, want)
	}
	if _, l := QuotePrefix("Обычная строка > со стрелкой"); l != 0 {
		t.Error("обычная строка принята за цитату")
	}
}

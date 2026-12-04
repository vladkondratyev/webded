package ftn

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Фрагмент стандартного golded.tpl.
var tpl = strings.Split(`; comment
@LoadLanguage gedlngus.cfg
@Moved*** Answering a msg posted in area @OEcho.
@Forward* Forwarded by @CName
@Message
Hello @pseudo!
@New
@Position
@ReplyAnswering a msg of <@ODate>, from @OName{me}{you} to @DName{me}{you}:
@Reply@Position
@Quoted@ODate @OTime, @OName{I}{you} wrote to @DName{me}{you}:
@Quoted@Position
@Quote

@CFName
`, "\n")

func TestExpandQuoted(t *testing.T) {
	d := TemplateData{
		Mode: ModeQuoted, Me: "Vlad Kondratyev", To: "Igor Zakharov",
		OName: "Igor Zakharov", ODName: "All",
		ODate: time.Date(2026, 11, 28, 21, 30, 0, 0, time.UTC),
		Quote: []string{" IZ> Привет"},
	}
	lines, cur := Expand(tpl, d)
	// Так выглядит реальное письмо, написанное GoldED+ с этим шаблоном.
	want := "Hello Igor!\n\n28 Nov 26 21:30, you wrote to All:\n\n IZ> Привет\n\nVlad\n"
	if got := strings.Join(lines, "\n"); got != want {
		t.Fatalf("получено:\n%s\nожидалось:\n%s", got, want)
	}
	if cur != 1 && lines[cur] != "" {
		t.Fatalf("курсор на строке %d", cur)
	}
}

func TestExpandNewAndReply(t *testing.T) {
	lines, cur := Expand(tpl, TemplateData{Mode: ModeNew, Me: "Vlad Kondratyev", To: "All"})
	if got := strings.Join(lines, "|"); got != "Hello All!||||Vlad|" {
		t.Fatalf("новое: %q", got)
	}
	if cur != 2 {
		t.Fatalf("курсор нового письма: %d", cur)
	}
	lines, _ = Expand(tpl, TemplateData{Mode: ModeReply, Me: "Vlad Kondratyev", To: "Igor Zakharov",
		OName: "Igor Zakharov", ODName: "Vlad Kondratyev", ODate: time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)})
	if lines[2] != "Answering a msg of <28 Nov 26>, from you to me:" {
		t.Fatalf("ответ: %q", lines)
	}
}

func TestExpandRealTemplate(t *testing.T) {
	p := os.Getenv("WEBDED_TEMPLATE")
	if p == "" {
		t.Skip()
	}
	raw, _ := os.ReadFile(p)
	lines, cur := Expand(strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n"), TemplateData{
		Mode: ModeQuoted, Me: "Vlad Kondratyev", To: "Igor Zakharov", OName: "Igor Zakharov", ODName: "All",
		ODate: time.Date(2026, 11, 28, 21, 30, 0, 0, time.UTC), Quote: []string{" IZ> Привет"},
	})
	t.Logf("cursor=%d\n%s", cur, strings.Join(lines, "\n"))
}

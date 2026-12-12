package app

import (
	"path/filepath"
	"testing"
	"time"

	"tapescript/internal/textfix"
	"tapescript/locales"
)

func TestPolish(t *testing.T) {
	a := New(Host{Post: func(fn func()) {}}, Options{Models: t.TempDir(), Settings: returning(t)})
	a.setSettings(func(set *Settings) {
		set.RemoveFillers = true
		set.Replacements = []textfix.Replacement{{Heard: "cloud code", Typed: "Claude Code"}}
	})
	if got := a.polish("Um, open cloud code.", "en"); got != "Open Claude Code." {
		t.Errorf("got %q", got)
	}
	if got := a.polish("嗯，后来我们吃面。", ""); got != "后来我们吃面。" {
		t.Errorf("simplified: got %q", got)
	}
	a.setSettings(func(set *Settings) { set.Chinese = "traditional" })
	if got := a.polish("后来我们吃面。", "zh"); got != "後來我們吃麵。" {
		t.Errorf("traditional: got %q", got)
	}
	if got := a.polish("学校に行きます。", ""); got != "学校に行きます。" {
		t.Errorf("Japanese changed: %q", got)
	}
	if got := a.polish("后来", "en"); got != "后来" {
		t.Errorf("English changed: %q", got)
	}
}

func TestHistoryKept(t *testing.T) {
	history := filepath.Join(t.TempDir(), "history.json")
	o := Options{Models: t.TempDir(), Settings: returning(t), History: history}
	a := New(Host{Post: func(fn func()) {}}, o)
	a.remember(spoken{Text: "two", At: time.Now()})
	a.remember(spoken{Text: "one", At: time.Now().Add(-time.Minute)})
	b := New(Host{Post: func(fn func()) {}}, o)
	h := b.dict.results.Peek()
	if len(h) != 2 || h[0].Text != "two" || h[1].Text != "one" {
		t.Fatalf("history %v", h)
	}
	b.forget(h[0])
	b.clearHistory()
	c := New(Host{Post: func(fn func()) {}}, o)
	if len(c.dict.results.Peek()) != 0 {
		t.Errorf("cleared history came back: %v", c.dict.results.Peek())
	}
}

func TestToggleArgument(t *testing.T) {
	a, _ := plainTester(t, Host{})
	a.Open([]string{"--toggle"}, t.TempDir())
	// No model: dictation says so instead of recording.
	if a.dict.err.Peek() != locales.DictateNoModel() || len(a.jobs.Peek()) != 0 {
		t.Errorf("error %q, jobs %d", a.dict.err.Peek(), len(a.jobs.Peek()))
	}
}

func TestReplacementsEditor(t *testing.T) {
	a, tt := plainTester(t, Host{})
	a.page.Set(pageSettings)
	tt.Resize(900, 3000)
	tt.Frame()
	for label, text := range map[string]string{locales.ReplaceHeard(): "cloud code", locales.ReplaceTyped(): "Claude Code"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Type(text)
	}
	if err := tt.Click(locales.ReplaceAdd()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	rs := a.settings.Peek().Replacements
	if len(rs) != 1 || rs[0] != (textfix.Replacement{Heard: "cloud code", Typed: "Claude Code"}) || !tt.HasText("Claude Code") {
		t.Fatalf("replacements %v: %q", rs, tt.Texts())
	}
	if err := tt.Click(locales.ActionRemove()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.Peek().Replacements) != 0 {
		t.Errorf("not removed")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Khmer comes in syllables, Chinese in characters, English and Korean in
// words.
func TestTinyWords(t *testing.T) {
	for _, c := range []struct {
		piece, text string
		words       []string
	}{
		{`[{"text":"Hello,","start":0.52,"end":0.9},{"text":"you.","start":1,"end":1.2}]`, "Hello, you.", []string{"Hello,", "you."}},
		{`[{"text":"年","start":0,"end":0.1},{"text":"8","start":0.1,"end":0.2,"join":true},{"text":"月","start":0.2,"end":0.3,"join":true}]`, "年8月", []string{"年", "8", "月"}},
		{`[{"text":"មួយ","start":0,"end":0.1},{"text":"ចំ","start":0.1,"end":0.2,"join":true},{"text":"នួន","start":0.5,"end":0.6}]`, "មួយចំ នួន", []string{"មួយចំ", "នួន"}},
		{`[{"text":"전쟁","start":0,"end":0.1},{"text":"이","start":0.1,"end":0.2,"join":true},{"text":"시작","start":0.5,"end":0.6}]`, "전쟁이 시작", []string{"전쟁이", "시작"}},
	} {
		var r Result
		if err := r.add(c.piece); err != nil {
			t.Fatal(err)
		}
		var words []string
		for _, w := range r.Words {
			words = append(words, w.Text)
		}
		if r.Text != c.text || !slices.Equal(words, c.words) {
			t.Errorf("%s: %q, %q", c.piece, r.Text, words)
		}
	}
	var r Result
	r.add(`[{"text":"One","start":0.52,"end":0.9}]`)
	r.add(`[{"text":"two","start":1.25,"end":1.5}]`)
	if r.Text != "One two" || r.Words[1] != (Word{1250 * time.Millisecond, 1500 * time.Millisecond, "two"}) {
		t.Errorf("%+v", r)
	}
}

// A recording stays in its language when a part of it sounds like a close
// relative, and changes with the speaker, or once it is clearer.
func TestLanguageHeard(t *testing.T) {
	type part struct {
		code string
		p    float32
		want string
	}
	for _, parts := range [][]part{
		{{"lo", .92, "lo"}, {"th", .85, "lo"}, {"lo", .96, "lo"}},
		{{"bs", .53, "bs"}, {"sr", .52, "bs"}, {"sr", .82, "sr"}, {"bs", .6, "sr"}},
		{{"my", .63, "my"}, {"zh", .68, "my"}},
		{{"my", .63, "my"}, {"my", .8, "my"}, {"zh", .85, "my"}},
		{{"en", .97, "en"}, {"zh", .95, "zh"}, {"en", .93, "en"}},
	} {
		var l Language
		for _, p := range parts {
			if got := l.hear(p.code, p.p); got != p.want {
				t.Errorf("%v: %v heard as %s", parts, p, got)
			}
		}
		l.Tell("")
		if l.heard == "" {
			t.Error("told the same, it forgot")
		}
		if l.Tell("ja"); l != (Language{Code: "ja"}) {
			t.Errorf("told another: %+v", l)
		}
	}
}

// Speech a pack makes nothing of is heard in the next likeliest language,
// and one that gave no text is not remembered.
func TestLanguageTriesTheNext(t *testing.T) {
	likely := []string{"zh", "ja", "my", "ko"}
	for _, c := range []struct {
		speaks string
		speech bool
		tried  int
		heard  string
	}{
		{"zh", true, 1, "zh"},
		{"my", true, 3, "my"},
		{"ko", true, tries, "en"},
		{"my", false, 1, "en"},
	} {
		l := Language{heard: "en", sure: .5}
		tried := 0
		r, err := l.try(func(l *Language, not []string) (string, bool) {
			if len(not) != tried {
				t.Errorf("%s: after %d tries not %q", c.speaks, tried, not)
			}
			return l.hear(likely[len(not)], .95), c.speech
		}, func(language string) (Result, error) {
			tried++
			if language == c.speaks {
				return Result{Text: "text"}, nil
			}
			return Result{}, nil
		})
		if err != nil || tried != c.tried || l.heard != c.heard || (r.Text != "") != (c.heard == c.speaks) {
			t.Errorf("%s: %d tries, %+v, %+v, %v", c.speaks, tried, r, l, err)
		}
	}
}

// The languages of a folder are those of its packs, and it tells them
// apart itself only when there are several.
func TestTinyInfo(t *testing.T) {
	dir := t.TempDir()
	add := func(name string) { os.WriteFile(filepath.Join(dir, name), nil, 0o644) }
	add("zh.tzf.gz")
	add("other.tzf.gz")
	if info := tinyInfo(dir); info.Detects || !slices.Equal(info.Languages, []string{"zh"}) {
		t.Errorf("%+v", info)
	}
	add("en-ru-uk.tzf.gz")
	add("en-km.tzf.gz")
	if info := tinyInfo(dir); !info.Detects || !slices.Equal(info.Languages, []string{"en", "ru", "uk", "zh", "km"}) {
		t.Errorf("%+v", info)
	}
}

// The library in TRANSCRIBE_LIB loads, and is the version the app expects.
func TestTinyLoads(t *testing.T) {
	dir := os.Getenv("TRANSCRIBE_LIB")
	if dir == "" {
		t.Skip("TRANSCRIBE_LIB is not set")
	}
	if err := loadTinyLibrary(dir); err != nil {
		t.Error(err)
	}
}

// TestTiny runs TinyASR's packs in the folder TINYASR_PACKS with the
// library in TRANSCRIBE_LIB: every pack there loads and hears the languages
// Packs says, a damaged one says so, and TRANSCRIBE_WAV is heard as
// TRANSCRIBE_WANT.
func TestTiny(t *testing.T) {
	dir, packs := os.Getenv("TRANSCRIBE_LIB"), os.Getenv("TINYASR_PACKS")
	if dir == "" || packs == "" {
		t.Skip("TRANSCRIBE_LIB and TINYASR_PACKS are not set")
	}
	m, err := Open(dir, packs, "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	silence := make([]float32, SampleRate)
	for _, l := range tinyInfo(packs).Languages {
		if r, err := m.Transcribe(context.Background(), silence, &Language{Code: l}); err != nil || r.Text != "" {
			t.Errorf("%s: %q, %v", l, r.Text, err)
		}
	}
	if r, err := m.Transcribe(context.Background(), silence, &Language{}); err != nil || r.Text != "" {
		t.Errorf("silence: %q, %v", r.Text, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Transcribe(ctx, silence, &Language{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}

	damaged := t.TempDir()
	for _, name := range []string{TinyVAD, TinyLID} {
		b, err := os.ReadFile(filepath.Join(packs, name))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(damaged, name), b, 0o644)
	}
	bad, err := Open(dir, damaged, "")
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	vad, _ := os.ReadFile(filepath.Join(packs, TinyVAD))
	for name, b := range map[string][]byte{"zh.tzf.gz": vad, "ja.tzf.gz": []byte("x"), "ko.tzf.gz": nil} {
		os.WriteFile(filepath.Join(damaged, name), b, 0o644)
		l, _, _ := strings.Cut(name, ".")
		if _, err := bad.Transcribe(context.Background(), silence, &Language{Code: l}); !errors.Is(err, ErrModel) {
			t.Errorf("%s: %v", name, err)
		}
	}

	wav := os.Getenv("TRANSCRIBE_WAV")
	if wav == "" {
		return
	}
	r, err := m.Transcribe(context.Background(), readWAV(t, wav), &Language{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%q", r.Text)
	for _, w := range r.Words {
		t.Logf("%v-%v %q", w.Start, w.End, w.Text)
	}
	if want := os.Getenv("TRANSCRIBE_WANT"); !strings.Contains(strings.ToLower(r.Text), strings.ToLower(want)) {
		t.Errorf("the text has no %q", want)
	}
}

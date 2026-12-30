package transcript

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"tapescript/internal/engine"
)

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func TestCues(t *testing.T) {
	w := func(a, b int, s string) engine.Word { return engine.Word{Start: ms(a), End: ms(b), Text: s} }
	got := cues([]engine.Word{
		w(360, 680, "Alright,"), w(680, 1570, "so"), w(2380, 3080, "now"), w(3240, 3760, "packed"),
		w(3810, 3970, "is"), w(3970, 4430, "seven."), w(5320, 5620, "Can"), w(5640, 5840, "you?"),
		w(9000, 9300, "我们"), w(9300, 9600, "用"), w(9600, 9900, "equation"), w(9900, 10200, "来做。"),
	}, false)
	want := []Cue{
		{ms(360), ms(4430), "Alright, so now packed is seven."},
		{ms(5320), ms(5840), "Can you?"},
		{ms(9000), ms(10200), "我们用equation来做。"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cue %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestCuesBreakLongRuns(t *testing.T) {
	var words []engine.Word
	for i := range 60 {
		words = append(words, engine.Word{Start: ms(i * 300), End: ms(i*300 + 250), Text: "word"})
	}
	for _, c := range cues(words, false) {
		if width(c.Text) > maxWidth || c.End-c.Start > maxSpan {
			t.Errorf("cue too long: %+v", c)
		}
	}
	short := cues(words, true)
	for _, c := range short {
		if width(c.Text) > shortWidth || c.End-c.Start > shortSpan {
			t.Errorf("short cue too long: %+v", c)
		}
	}
	if len(short) <= len(cues(words, false)) {
		t.Errorf("%d short cues", len(short))
	}
}

// A sentence too long for one subtitle is broken at a comma, not where
// the first subtitle is full.
func TestCuesBreakAtClauses(t *testing.T) {
	for text, want := range map[string][]string{
		"And so, my fellow Americans, ask not what your country can do for you, ask what you can do for your country.": {
			"And so, my fellow Americans, ask not what your country can do for you,", "ask what you can do for your country."},
		"第一个版本特别简陋，只能打开一种文件，还经常打不开，但是有人写信来说，这个东西帮了他很大的忙，谢谢大家。": {
			"第一个版本特别简陋，只能打开一种文件，还经常打不开，", "但是有人写信来说，这个东西帮了他很大的忙，谢谢大家。"},
	} {
		var words []engine.Word
		for i, u := range units(text) {
			words = append(words, engine.Word{Text: u, Start: ms(i * 200), End: ms(i*200 + 200)})
		}
		var got []string
		for _, c := range cues(words, false) {
			got = append(got, c.Text)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("got %q", got)
		}
	}
}

func TestShorten(t *testing.T) {
	cs := []Cue{{0, ms(6000), "And so, my fellow Americans, ask not what your country can do for you,"}, {ms(6000), ms(7000), "right?"}}
	got := Shorten(cs)
	var all string
	for _, c := range got {
		if width(c.Text) > shortWidth || c.End-c.Start > shortSpan {
			t.Errorf("too long: %+v", c)
		}
		all = Join(all, c.Text)
	}
	if all != cs[0].Text+" "+cs[1].Text || got[len(got)-1].End != ms(7000) {
		t.Errorf("got %+v", got)
	}
}

// A sentence from a model without word times is split to fit.
func TestCuesSplitLongSentences(t *testing.T) {
	en := strings.TrimSpace(strings.Repeat("so the derivative of x squared is two x, ", 4)) + " and that is it."
	zh := strings.Repeat("我们先看这个函数的导数，", 6) + "然后再算“面积”。"
	words := []engine.Word{{Start: 0, End: ms(14000), Text: en}, {Start: ms(14000), End: ms(30000), Text: zh}}
	for _, short := range []bool{false, true} {
		w, span := maxWidth, maxSpan
		if short {
			w, span = shortWidth, shortSpan
		}
		var all string
		for _, c := range cues(words, short) {
			if width(c.Text) > w || c.End-c.Start > span {
				t.Errorf("short %v: cue too long: %+v", short, c)
			}
			all += c.Text
		}
		if strip := func(s string) string { return strings.ReplaceAll(s, " ", "") }; strip(all) != strip(en+zh) {
			t.Errorf("short %v: text %q", short, all)
		}
	}
}

func TestUnits(t *testing.T) {
	got := units("我们用 equation 来做，“好的”。Then (x+1), done.")
	want := []string{"我", "们", "用", "equation", "来", "做，", "“好", "的”。", "Then", "(x+1),", "done."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
}

// Korean is as wide as Chinese, and has spaces.
func TestKoreanSpaces(t *testing.T) {
	text := "교전이 발발한 직후 영국은 독일에 대한 해상 봉쇄를 시작한다."
	var words []engine.Word
	for i, w := range strings.Fields(text) {
		words = append(words, engine.Word{Start: ms(i * 300), End: ms(i*300 + 200), Text: w})
	}
	if cs := cues(words, false); len(cs) != 1 || cs[0].Text != text {
		t.Errorf("words: %q", cs)
	}
	// A sentence with no times, too long for one subtitle.
	long := strings.Repeat(text+" ", 3)
	var got []string
	for _, c := range cues([]engine.Word{{End: 20 * time.Second, Text: long}}, false) {
		got = append(got, c.Text)
	}
	if len(got) < 3 || strings.Join(got, " ") != strings.TrimSpace(long) {
		t.Errorf("a sentence: %q", got)
	}
}

// The marks of every script end a subtitle.
func TestCuesEndAtSentences(t *testing.T) {
	for _, end := range []string{".", "。", "।", "۔", "؟", "።", "။", "։"} {
		var words []engine.Word
		for i := range 12 {
			w := engine.Word{Start: ms(i * 400), End: ms(i*400 + 300), Text: "abcdefg"}
			if i%4 == 3 {
				w.Text += end
			}
			words = append(words, w)
		}
		if cs := cues(words, false); len(cs) != 3 {
			t.Errorf("%s: %q", end, cs)
		}
		if s := sentences("ab ab" + end + " ab" + end); len(s) != 2 {
			t.Errorf("%s: sentences %q", end, s)
		}
	}
}

func TestSentences(t *testing.T) {
	got := sentences("Is it 3.5? Yes. 好的。那就这样")
	want := []string{"Is it 3.5?", "Yes.", "好的。", "那就这样"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
}

func TestSRT(t *testing.T) {
	got := srt([]Cue{{ms(1500), 3*time.Hour + ms(61001), "Hi."}})
	if want := "1\n00:00:01,500 --> 03:01:01,001\nHi.\n\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestVTT(t *testing.T) {
	got := vtt([]Cue{{ms(1500), 3*time.Hour + ms(61001), "Hi."}})
	if want := "WEBVTT\n\n00:00:01.500 --> 03:01:01.001\nHi.\n\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestCutFindsThePause(t *testing.T) {
	x := speech(samples(maxChunk) + rate)
	pause := samples(17 * time.Second)
	clear(x[pause : pause+rate/2])
	if c := cut(x); c < pause || c > pause+rate/2 {
		t.Errorf("cut at %v, not in the pause at 17s", at(int64(c)))
	}
}

// speech is a loud tone with no pause.
func speech(n int) []float32 {
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(0.3 * math.Sin(2*math.Pi*220*float64(i)/rate))
	}
	return x
}

type fake struct {
	calls  int
	cancel func()
	// languages are those it was given, one for each recording.
	languages map[*engine.Language]bool
}

func (f *fake) Transcribe(ctx context.Context, x []float32, l *engine.Language) (engine.Result, error) {
	f.calls++
	if f.languages == nil {
		f.languages = map[*engine.Language]bool{}
	}
	f.languages[l] = true
	if f.cancel != nil {
		f.cancel()
		return engine.Result{}, ctx.Err()
	}
	return engine.Result{Text: "One. Two."}, nil
}

func wav(t *testing.T, d time.Duration) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lesson.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := audio.NewSound(48000, 1, speechAt(48000, d)).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
	return path
}

func speechAt(r int, d time.Duration) []float32 {
	x := make([]float32, int(d*time.Duration(r)/time.Second))
	for i := range x {
		x[i] = float32(0.3 * math.Sin(2*math.Pi*220*float64(i)/float64(r)))
	}
	return x
}

func TestFile(t *testing.T) {
	path := wav(t, 70*time.Second)
	f := &fake{}
	var last float64
	var heard []int
	o := Options{Heard: func(cs []Cue) { heard = append(heard, len(cs)) }, Text: strings.ToUpper}
	cs, err := File(context.Background(), f, path, o, func(p float64) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if len(f.languages) != 1 {
		t.Errorf("%d languages for one recording", len(f.languages))
	}
	if f.calls != 3 || last != 1 || len(heard) != 3 || heard[0] >= heard[2] {
		t.Errorf("%d chunks, progress %v, heard %v", f.calls, last, heard)
	}
	if all := txt(cs); strings.Count(all, "ONE.") != 3 || strings.Count(all, "TWO.") != 3 {
		t.Errorf("heard %q", all)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("left %d files", len(entries))
	}
}

var saved = []Cue{{0, ms(2000), "One."}, {ms(2000), ms(4000), "Two."}}

func TestSaveBesideDiscardsReplaced(t *testing.T) {
	dir := t.TempDir()
	path, txt := filepath.Join(dir, "lesson.srt"), filepath.Join(dir, "lesson.txt")
	os.WriteFile(path, []byte("own"), 0o644)
	os.WriteFile(txt, []byte("old"), 0o644)
	trash := filepath.Join(t.TempDir(), "trashed.txt")
	var discarded []string
	names, err := SaveBeside(path, strings.TrimSuffix(path, filepath.Ext(path)), saved, []Format{SRT, TXT}, func(p string) {
		discarded = append(discarded, p)
		if err := os.Rename(p, trash); err != nil {
			t.Error(err)
		}
	})
	if err != nil || len(names) != 1 || names[0] != txt {
		t.Fatalf("wrote %v: %v", names, err)
	}
	if len(discarded) != 1 || discarded[0] != txt {
		t.Errorf("discarded %v", discarded)
	}
	if b, _ := os.ReadFile(trash); string(b) != "old" {
		t.Errorf("trash has %q", b)
	}
	if b, _ := os.ReadFile(txt); string(b) != "One.\nTwo.\n" {
		t.Errorf("txt: %q", b)
	}
	if b, _ := os.ReadFile(path); string(b) != "own" {
		t.Errorf("the file itself changed: %q", b)
	}

	// A file the trash does not take is replaced all the same.
	if _, err := SaveBeside(path, strings.TrimSuffix(path, filepath.Ext(path)), saved, []Format{TXT}, func(string) {}); err != nil {
		t.Fatal(err)
	}
}

// A file that cannot be written leaves nothing behind, and says so.
func TestSaveWholeOrNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.vtt")
	if err := Save(path, "a", saved, VTT); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !strings.HasPrefix(string(b), "WEBVTT") {
		t.Errorf("vtt %q", b)
	}
	// A folder in the way cannot be replaced.
	os.MkdirAll(filepath.Join(dir, "b.txt", "x"), 0o755)
	if err := Save(filepath.Join(dir, "b.txt"), "b", saved, TXT); !errors.Is(err, ErrWrite) {
		t.Errorf("err %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("left %v", entries)
	}
}

func TestFileStopped(t *testing.T) {
	path := wav(t, 40*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	_, err := File(ctx, &fake{cancel: cancel}, path, Options{}, func(float64) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestFileUnsupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.mkv")
	os.WriteFile(path, []byte("\x1a\x45\xdf\xa3 not audio"), 0o644)
	_, err := File(context.Background(), &fake{}, path, Options{}, func(float64) {})
	if !Unsupported(err) {
		t.Errorf("err %v", err)
	}
}

// TestLesson transcribes LESSON_FILE with the model LESSON_MODEL, writing
// beside a copy in LESSON_OUT.
func TestLesson(t *testing.T) {
	src, model, out := os.Getenv("LESSON_FILE"), os.Getenv("LESSON_MODEL"), os.Getenv("LESSON_OUT")
	if src == "" || model == "" || out == "" {
		t.Skip("LESSON_FILE, LESSON_MODEL and LESSON_OUT are not set")
	}
	m, err := engine.Open(os.Getenv("TRANSCRIBE_LIB"), model, "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(out, filepath.Base(src))
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	next := 0.0
	cs, err := File(context.Background(), m, path, Options{Language: os.Getenv("LESSON_LANGUAGE")}, func(p float64) {
		if p >= next {
			t.Logf("%3.0f%% at %v", p*100, time.Since(start).Round(time.Second))
			next = p + 0.1
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveBeside(path, strings.TrimSuffix(path, filepath.Ext(path)), cs, Formats, nil); err != nil {
		t.Fatal(err)
	}
	t.Logf("done in %v on %s", time.Since(start).Round(time.Second), m.Backend())
}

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
}

func (f *fake) Transcribe(ctx context.Context, x []float32, _ string) (engine.Result, error) {
	f.calls++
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
	if err := File(context.Background(), f, path, Options{Formats: []Format{SRT, TXT}}, func(p float64) { last = p }); err != nil {
		t.Fatal(err)
	}
	if f.calls != 3 || last != 1 {
		t.Errorf("%d chunks, progress %v", f.calls, last)
	}
	b, err := os.ReadFile(strings.TrimSuffix(path, ".wav") + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "One.") != 3 || strings.Count(string(b), "Two.") != 3 {
		t.Errorf("txt: %q", b)
	}
	if _, err := os.Stat(strings.TrimSuffix(path, ".wav") + ".srt"); err != nil {
		t.Error(err)
	}
}

func TestFileDiscardsReplaced(t *testing.T) {
	path := wav(t, 20*time.Second)
	txt := strings.TrimSuffix(path, ".wav") + ".txt"
	os.WriteFile(txt, []byte("old"), 0o644)
	trash := filepath.Join(t.TempDir(), "trashed.txt")
	var discarded []string
	o := Options{Formats: []Format{SRT, TXT}, Discard: func(p string) {
		discarded = append(discarded, p)
		if err := os.Rename(p, trash); err != nil {
			t.Error(err)
		}
	}}
	if err := File(context.Background(), &fake{}, path, o, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if len(discarded) != 1 || discarded[0] != txt {
		t.Errorf("discarded %v", discarded)
	}
	if b, _ := os.ReadFile(trash); string(b) != "old" {
		t.Errorf("trash has %q", b)
	}
	if b, _ := os.ReadFile(txt); !strings.Contains(string(b), "One.") {
		t.Errorf("txt: %q", b)
	}

	// A file the trash does not take is replaced all the same.
	o.Discard = func(string) {}
	if err := File(context.Background(), &fake{}, path, o, func(float64) {}); err != nil {
		t.Fatal(err)
	}
}

func TestFileStoppedLeavesNothing(t *testing.T) {
	path := wav(t, 40*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	err := File(ctx, &fake{cancel: cancel}, path, Options{Formats: []Format{SRT, TXT}}, func(float64) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("left %d files", len(entries))
	}
}

func TestFileUnsupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.mkv")
	os.WriteFile(path, []byte("\x1a\x45\xdf\xa3 not audio"), 0o644)
	err := File(context.Background(), &fake{}, path, Options{Formats: []Format{SRT}}, func(float64) {})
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
	err = File(context.Background(), m, path, Options{Language: os.Getenv("LESSON_LANGUAGE"), Formats: Formats}, func(p float64) {
		if p >= next {
			t.Logf("%3.0f%% at %v", p*100, time.Since(start).Round(time.Second))
			next = p + 0.1
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("done in %v on %s", time.Since(start).Round(time.Second), m.Backend())
}

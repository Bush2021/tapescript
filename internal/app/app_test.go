package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

// newTester shows the app over the models in TAPESCRIPT_MODELS, with
// transcribe.cpp from TRANSCRIBE_LIB.
func newTester(t *testing.T, change ...func(*Host)) (*App, *ui.Tester) {
	models, lib := os.Getenv("TAPESCRIPT_MODELS"), os.Getenv("TRANSCRIBE_LIB")
	if models == "" || lib == "" {
		t.Skip("TAPESCRIPT_MODELS and TRANSCRIBE_LIB are not set")
	}
	var a *App
	var post func(func())
	h := Host{
		Post:        func(fn func()) { post(fn) },
		SetTheme:    func(string) {},
		SetLanguage: func(string) {},
	}
	for _, c := range change {
		c(&h)
	}
	a = New(h, Options{Runtime: lib, Models: models, Settings: returning(t)})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 680)
	t.Cleanup(func() {
		a.Close()
		tt.Close()
	})
	return a, tt
}

// settle runs frames until every job has ended, or fails after limit.
func settle(t *testing.T, a *App, tt *ui.Tester, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		tt.Frame()
		if !ui.Untrack(a.busy) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("still busy after %v: %q", limit, tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDropTranscribes(t *testing.T) {
	a, tt := newTester(t)
	wav := os.Getenv("TAPESCRIPT_WAV")
	if wav == "" {
		t.Skip("TAPESCRIPT_WAV is not set")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "lessons")
	os.Mkdir(sub, 0o755)
	copyFile(t, wav, filepath.Join(sub, "a.wav"))
	os.WriteFile(filepath.Join(sub, "notes.docx"), []byte("x"), 0o644)
	bad := filepath.Join(dir, "b.mkv")
	os.WriteFile(bad, []byte("\x1a\x45\xdf\xa3 not sound"), 0o644)
	tt.Frame()
	if !tt.DropFiles(ui.Point{X: 600, Y: 500}, sub, bad) {
		t.Fatal("the page took no files")
	}
	settle(t, a, tt, 2*time.Minute)
	jobs := a.jobs.Peek()
	if len(jobs) != 2 {
		t.Fatalf("%d jobs, want a.wav and b.mkv: %q", len(jobs), tt.Texts())
	}
	if got := jobs[0].status.Peek(); got != done {
		t.Errorf("a.wav: status %d, error %q", got, jobs[0].err.Peek())
	}
	if got := jobs[1].status.Peek(); got != failed {
		t.Errorf("b.mkv: status %d", got)
	}
	for _, out := range []string{"a.srt", "a.txt"} {
		if b, err := os.ReadFile(filepath.Join(sub, out)); err != nil || len(b) == 0 {
			t.Errorf("%s: %v, %d bytes", out, err, len(b))
		}
	}
	if !tt.HasText(errorText(errUnsupportedForTest)) {
		t.Errorf("no failure shown: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %v", e)
	}
}

func TestCancelLeavesNothing(t *testing.T) {
	a, tt := newTester(t)
	long := os.Getenv("TAPESCRIPT_LONG")
	if long == "" {
		t.Skip("TAPESCRIPT_LONG is not set")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "long.wav")
	copyFile(t, long, path)
	tt.Frame()
	a.add([]string{path})
	deadline := time.Now().Add(time.Minute)
	for ui.Untrack(func() float64 { return a.jobs.Get()[0].progress.Get() }) == 0 {
		tt.Frame()
		if time.Now().After(deadline) {
			t.Fatal("no progress")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tt.Click(locales.ActionCancel()); err != nil {
		t.Fatal(err)
	}
	settle(t, a, tt, time.Minute)
	if got := a.jobs.Peek()[0].status.Peek(); got != canceled {
		t.Errorf("status %d", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left %d files", len(entries))
	}
}

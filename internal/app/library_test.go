package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

var lesson = []transcript.Cue{
	{Start: 0, End: 2 * time.Second, Text: "Welcome back."},
	{Start: 2 * time.Second, End: 5 * time.Second, Text: "Today we look at tides."},
	{Start: 6 * time.Second, End: 9 * time.Second, Text: "The moon pulls the sea."},
}

// libraryTester shows an app whose library is in the folder it returns,
// with a model that cannot load.
func libraryTester(t *testing.T, change ...func(*Host)) (*App, *ui.Tester, string) {
	t.Helper()
	library := t.TempDir()
	a, tt := libraryTesterIn(t, library, change...)
	return a, tt, library
}

func libraryTesterIn(t *testing.T, library string, change ...func(*Host)) (*App, *ui.Tester) {
	t.Helper()
	var post func(func())
	h := Host{
		Post:     func(fn func()) { post(fn) },
		SetTheme: func(string) {},
		Record:   fakeMic(tone(time.Minute, 48000), 48000, nil),
		Focused:  func() bool { return true },
	}
	for _, c := range change {
		c(&h)
	}
	a := New(h, Options{Models: modelsWithOne(t), Settings: returning(t), Library: library, Recordings: t.TempDir()})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 680)
	t.Cleanup(func() {
		a.Close()
		tt.Close()
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
	})
	tt.Frame()
	return a, tt
}

// keepLesson puts a transcript of source in the library.
func keepLesson(t *testing.T, a *App, source string) *document {
	t.Helper()
	now := time.Now()
	d := newDocument(a.newID(now), source, now)
	d.lines.Set(slices.Clone(lesson))
	d.length.Set(9 * time.Second)
	d.whole = true
	if err := a.keep(d); err != nil {
		t.Fatal(err)
	}
	a.docs.Set(append([]*document{d}, a.docs.Peek()...))
	return d
}

// A transcript is there again at the next start, with its corrections.
func TestLibraryKeptAcrossRuns(t *testing.T) {
	a, _, library := libraryTester(t)
	d := keepLesson(t, a, filepath.Join(t.TempDir(), "lesson.mp4"))
	if err := a.edit(d, 1, "  Today we look at the tides. "); err != nil {
		t.Fatal(err)
	}
	b, tt := libraryTesterIn(t, library)
	b.Resume()
	waitFor(t, tt, 5*time.Second, "library", func() bool { return len(b.docs.Peek()) == 1 })
	got := b.docs.Peek()[0]
	want := slices.Clone(lesson)
	want[1].Text = "Today we look at the tides."
	if got.title() != "lesson.mp4" || !got.edited || !got.kept || got.length.Peek() != 9*time.Second || !slices.Equal(got.lines.Peek(), want) {
		t.Errorf("%q edited %v kept %v %v: %+v", got.title(), got.edited, got.kept, got.length.Peek(), got.lines.Peek())
	}
	if !tt.HasText("lesson.mp4") || !tt.HasText(locales.DayToday()) {
		t.Errorf("%q", tt.Texts())
	}
}

// A file of the library that does not read costs none of the others, and
// stays as it is.
func TestLibraryWithDamagedFile(t *testing.T) {
	a, _, library := libraryTester(t)
	keepLesson(t, a, "lesson.mp4")
	bad := filepath.Join(library, "bad.json")
	os.WriteFile(bad, []byte("{"), 0o644)
	docs, unread := readLibrary(library)
	if len(docs) != 1 || docs[0].title() != "lesson.mp4" || !slices.Equal(unread, []string{"bad"}) {
		t.Errorf("read %v, not %v", docs, unread)
	}
	if b, _ := os.ReadFile(bad); string(b) != "{" {
		t.Errorf("changed to %q", b)
	}
}

// A transcript opens from the list, takes a correction in place, and
// Escape leads back.
func TestDocumentPage(t *testing.T) {
	a, tt, _ := libraryTester(t)
	d := keepLesson(t, a, filepath.Join(t.TempDir(), "lesson.mp4"))
	tt.Frame()
	if err := tt.Click("lesson.mp4"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.opened.Peek() != d || !tt.HasText("The moon pulls the sea.") || !tt.HasText(locales.PlayMissing(filepath.Dir(d.source))) {
		t.Fatalf("opened %v: %q", a.opened.Peek(), tt.Texts())
	}
	at, ok := tt.Find("Welcome back.")
	if !ok {
		t.Fatal("no first line")
	}
	for n := range 2 {
		tt.ClickCount(ui.Point{X: at.X + 100, Y: at.Y + at.H/2}, n+1)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Welcome, all.")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := d.lines.Peek()[0].Text; got != "Welcome, all." || !d.edited {
		t.Fatalf("line %q, edited %v: %q", got, d.edited, tt.Texts())
	}
	// Escape in the editor leaves the line as it was, and the page open.
	if err := tt.Click(locales.LineEdit()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("Never mind.")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := d.lines.Peek()[0].Text; got != "Welcome, all." || a.opened.Peek() != d {
		t.Fatalf("line %q, opened %v", got, a.opened.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.opened.Peek() != nil || !tt.HasText(locales.StartFiles()) {
		t.Errorf("Escape stays: %q", tt.Texts())
	}
	a.opened.Set(d)
	tt.Frame()
	if err := tt.Click(locales.PageLibrary()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.opened.Peek() != nil {
		t.Error("the sidebar does not lead back to the list")
	}
}

// Transcribing again asks before it replaces corrections.
func TestTranscribeAgainAsks(t *testing.T) {
	a, tt, _ := libraryTester(t)
	source := filepath.Join(t.TempDir(), "talk.srt")
	os.WriteFile(source, []byte("1\n00:00:00,000 --> 00:00:02,000\nOne.\n\n"), 0o644)
	d := keepLesson(t, a, source)
	a.askAgain(d)
	waitFor(t, tt, 5*time.Second, "new lines", func() bool { return len(d.lines.Peek()) == 1 && d.job.Peek() == nil })
	if err := a.edit(d, 0, "Two."); err != nil {
		t.Fatal(err)
	}
	a.askAgain(d)
	tt.Frame()
	if d.job.Peek() != nil || !tt.HasText(locales.DocumentAgainTitle("talk.srt")) {
		t.Fatalf("did not ask: %q", tt.Texts())
	}
	if err := tt.Click(locales.DictateTranscribeAgain()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 5*time.Second, "new lines", func() bool { return d.lines.Peek()[0].Text == "One." })
	if d.edited {
		t.Error("still marked as edited")
	}
}

func TestExport(t *testing.T) {
	to := filepath.Join(t.TempDir(), "out.srt")
	var offered string
	a, tt, _ := libraryTester(t, func(h *Host) {
		h.SaveFile = func(_, name, _ string, _ []string) string { offered = name; return to }
		h.ShowItem = func(string) {}
	})
	d := keepLesson(t, a, filepath.Join(t.TempDir(), "lesson.mp4"))
	a.opened.Set(d)
	tt.Frame()
	if err := tt.Click(locales.DocumentExport()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.FormatSRT()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 5*time.Second, "toast", func() bool { return tt.HasText(locales.ExportDone("out.srt")) })
	if b, _ := os.ReadFile(to); !strings.Contains(string(b), "Today we look at tides.") {
		t.Errorf("wrote %q", b)
	}
	if want := filepath.Join(filepath.Dir(d.source), "lesson.srt"); offered != want {
		t.Errorf("offered %q, want %q", offered, want)
	}
}

// Deleting asks first; it takes the transcript and a recording made here,
// and leaves the user's own file.
func TestDeleteDocument(t *testing.T) {
	a, tt, library := libraryTester(t)
	source := filepath.Join(t.TempDir(), "lesson.wav")
	os.WriteFile(source, []byte("sound"), 0o644)
	d := keepLesson(t, a, source)
	tt.Frame()
	if err := tt.Click(locales.DictateMore()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.ActionDelete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.docs.Peek()) != 1 || !tt.HasText(locales.DocumentDeleteTitle("lesson.wav")) || !tt.HasText(locales.DocumentDeleteMessage()) {
		t.Fatalf("did not ask: %q", tt.Texts())
	}
	if err := tt.Click(locales.ActionDelete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := os.Stat(source); err != nil || len(a.docs.Peek()) != 0 {
		t.Fatalf("source %v, documents %v", err, a.docs.Peek())
	}
	d = keepLesson(t, a, "")
	os.WriteFile(a.sound(d), wavHeader(0), 0o644)
	a.deleteDocument(d)
	if left, _ := os.ReadDir(library); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

// What was recorded into the library becomes a document, and stays when
// its transcription fails.
func TestRecordIntoLibrary(t *testing.T) {
	a, tt, library := libraryTester(t)
	if err := tt.Click(locales.StartRecording()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 10*time.Second, "recording", func() bool { return a.dict.heard.Peek() >= 2*time.Second })
	if !tt.HasText(locales.RecordingNow(minutes(a.dict.heard.Peek()))) {
		t.Errorf("%q", tt.Texts())
	}
	if err := tt.Click(locales.DictateStop()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 10*time.Second, "failure", func() bool {
		ds := a.docs.Peek()
		return len(ds) == 1 && ds[0].job.Peek() != nil && ds[0].job.Peek().status.Peek() == failed
	})
	d := a.docs.Peek()[0]
	if n, _, err := mendTake(a.sound(d)); err != nil || n < 2*time.Second {
		t.Fatalf("recording %v: %v", n, err)
	}
	if len(a.dict.results.Peek()) != 0 {
		t.Error("a dictation too")
	}

	// The next run finds it, without a transcript yet.
	b, tt2 := libraryTesterIn(t, library)
	b.Resume()
	waitFor(t, tt2, 5*time.Second, "recording", func() bool { return len(b.docs.Peek()) == 1 })
	if got := b.docs.Peek()[0]; got.id != d.id || got.source != "" {
		t.Errorf("found %q %q", got.id, got.source)
	}
	// Taking it out asks, as the recording goes too.
	waitFor(t, tt2, 10*time.Second, "failure", func() bool { j := b.docs.Peek()[0].job.Peek(); return j != nil && j.status.Peek() == failed })
	b.askDismiss(b.docs.Peek()[0].job.Peek())
	tt2.Frame()
	if !tt2.HasText(locales.DocumentDeleteRecording()) || len(wavs(library)) != 1 {
		t.Errorf("did not ask: %q", tt2.Texts())
	}
}

func TestCancelRecordingLeavesNothing(t *testing.T) {
	a, tt, library := libraryTester(t)
	a.startRecording()
	waitFor(t, tt, 10*time.Second, "recording", func() bool { return a.dict.heard.Peek() >= time.Second })
	a.cancelDictation()
	waitFor(t, tt, 5*time.Second, "file removed", func() bool { return len(wavs(library)) == 0 })
	if a.dict.phase.Peek() != dictIdle || len(a.docs.Peek()) != 0 {
		t.Errorf("phase %v, documents %v", a.dict.phase.Peek(), a.docs.Peek())
	}
}

// The search looks through the lines of transcripts and dictations alike,
// and the row shows where it found the words.
func TestLibrarySearch(t *testing.T) {
	a, tt, _ := libraryTester(t)
	d := keepLesson(t, a, "lesson.mp4")
	a.remember(spoken{Text: "buy milk", At: time.Now()})
	tt.Frame()
	a.query.Set(" MOON ")
	tt.Frame()
	if tt.HasText("buy milk") || !tt.HasText("lesson.mp4") || a.documentNote(d) != "The moon pulls the sea." {
		t.Errorf("%q: %q", a.documentNote(d), tt.Texts())
	}
	a.query.Set("milk")
	tt.Frame()
	if !tt.HasText("buy milk") || tt.HasText("lesson.mp4") {
		t.Errorf("%q", tt.Texts())
	}
}

// A dictation with sound but no words stays, to try again; a silent one
// goes.
func TestDictationWithoutWords(t *testing.T) {
	a, tt, _ := libraryTester(t)
	dir := a.o.Recordings
	for _, silent := range []bool{true, false} {
		tk, err := newTake(dir, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		x := make([]float32, 30*engine.SampleRate)
		if !silent {
			copy(x[10*engine.SampleRate:], tone(time.Second, engine.SampleRate))
		}
		tk.write(x)
		tk.close()
		a.heardNothing(recording{pcm: x, heard: heardFor(x), path: tk.path, at: time.Now()})
		tt.Frame()
		if kept := len(wavs(dir)) == 1; kept == silent || kept != (len(a.dict.results.Peek()) == 1) {
			t.Errorf("silent %v: files %v, history %+v", silent, wavs(dir), a.dict.results.Peek())
		}
		if !tt.HasText(locales.DictateHeardNothing()) {
			t.Errorf("silent %v: nothing said: %q", silent, tt.Texts())
		}
	}
	if h := a.dict.results.Peek(); !h[0].Failed {
		t.Errorf("no retry: %+v", h)
	}
}

// A recording whose transcript does not read is not transcribed again over
// it, and the list says that something is missing.
func TestUnreadTranscriptKeptFromItsRecording(t *testing.T) {
	library := filepath.Join(t.TempDir(), "with [brackets]")
	os.MkdirAll(library, 0o755)
	os.WriteFile(filepath.Join(library, "take.json"), []byte("{"), 0o644)
	x := tone(2*time.Second, engine.SampleRate)
	for range 2 {
		tk, err := newTake(library, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		tk.write(x)
		tk.close()
		if len(wavs(library)) == 1 {
			os.Rename(tk.path, filepath.Join(library, "take.wav"))
		}
		time.Sleep(2 * time.Millisecond)
	}
	a, tt := libraryTesterIn(t, library)
	a.Resume()
	waitFor(t, tt, 5*time.Second, "library", func() bool { return a.unread.Peek() == 1 && len(a.docs.Peek()) > 0 })
	if len(a.docs.Peek()) != 1 || a.docs.Peek()[0].id == "take" || !tt.HasText(locales.LibraryUnread(1)) {
		t.Errorf("documents %v: %q", a.docs.Peek()[0].id, tt.Texts())
	}
}

// A recording started while the library loads is not taken for one that a
// run left.
func TestRecordingWhileLibraryLoads(t *testing.T) {
	a, tt, library := libraryTester(t)
	before := filesIn(library, ".wav")
	a.startRecording()
	waitFor(t, tt, 10*time.Second, "recording", func() bool { return a.dict.heard.Peek() >= 100*time.Millisecond })
	a.loadLibrary(nil, nil, before)
	if len(a.docs.Peek()) != 0 || len(wavs(library)) != 1 {
		t.Errorf("documents %v, files %v", a.docs.Peek(), wavs(library))
	}
	a.cancelDictation()
}

// Transcribing again keeps the text there is when nothing is heard, and
// the page stays usable after a failure.
func TestTranscribeAgainHearsNothing(t *testing.T) {
	a, tt, _ := libraryTester(t, func(h *Host) {
		h.SaveFile = func(string, string, string, []string) string { return "" }
	})
	source := filepath.Join(t.TempDir(), "talk.srt")
	os.WriteFile(source, nil, 0o644)
	d := keepLesson(t, a, source)
	a.opened.Set(d)
	a.transcribeAgain(d)
	waitFor(t, tt, 5*time.Second, "end", func() bool { return !ui.Untrack(d.active) })
	if !slices.Equal(d.lines.Peek(), lesson) || d.job.Peek() == nil || d.job.Peek().status.Peek() != failed {
		t.Fatalf("lines %v, job %+v", d.lines.Peek(), d.job.Peek())
	}
	if !tt.HasText(locales.ActionRetry()) || !tt.HasText(locales.LineEdit()) {
		t.Errorf("%q", tt.Texts())
	}
	if err := a.edit(d, 0, "Welcome,\r\n\r\nall."); err != nil {
		t.Fatal(err)
	}
	if got := d.lines.Peek()[0].Text; got != "Welcome, all." || d.job.Peek() != nil {
		t.Errorf("line %q, job %v", got, d.job.Peek())
	}
}

// The dictation shortcut leaves a recording for the library alone, and so
// do the mute setting and Escape.
func TestShortcutLeavesRecording(t *testing.T) {
	muted := make(chan bool, 1)
	keys := map[string]func(){}
	a, tt, _ := libraryTester(t, func(h *Host) {
		h.Mute = func() (func(), error) { muted <- true; return func() {}, nil }
		h.Shortcut = func(acc string, fn func()) (func(), error) {
			keys[acc] = fn
			return func() { delete(keys, acc) }, nil
		}
	})
	a.setSettings(func(set *Settings) { set.Mute = true })
	a.startRecording()
	tt.Frame()
	keys[defaultShortcut()]()
	tt.Frame()
	if a.dict.phase.Peek() != dictRecording || !tt.HasText(locales.DictateWhileRecording()) || keys["Escape"] != nil {
		t.Errorf("phase %v, keys %d: %q", a.dict.phase.Peek(), len(keys), tt.Texts())
	}
	time.Sleep(50 * time.Millisecond)
	if len(muted) != 0 {
		t.Error("muted")
	}
	a.StopOrDictate()
	if a.dict.phase.Peek() != dictIdle {
		t.Error("the tray does not stop it")
	}
}

// Playing goes on from where it was paused, and starts over once it ended.
func TestPlayerGoesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	tk := &take{path: path}
	tk.f, _ = os.Create(path)
	tk.f.Write(wavHeader(0))
	tk.write(tone(3*time.Second, engine.SampleRate))
	tk.close()
	var pl *player
	tt := ui.NewTester(func() {
		pl = newPlayer(path, ui.NewSignal(time.Second))
		pl.bar()
	}, 600, 100)
	defer tt.Close()
	pl.playFrom(2 * time.Second)
	if got := pl.length.Peek(); got < 3*time.Second {
		t.Errorf("length %v", got)
	}
	pl.pause()
	pl.toggle()
	if at := pl.p.Position(); at < 2*time.Second {
		t.Errorf("went on at %v", at)
	}
	pl.pause()
	pl.ended = true
	pl.toggle()
	if at := pl.p.Position(); at > time.Second {
		t.Errorf("started over at %v", at)
	}
}

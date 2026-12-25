package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/paste"
	"tapescript/locales"
)

func tone(d time.Duration, rate int) []float32 {
	x := make([]float32, int(d*time.Duration(rate)/time.Second))
	for i := range x {
		x[i] = float32(0.3 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
	}
	return x
}

// A recording whose run ended without closing it reads back whole.
func TestTakeLeftOpenReads(t *testing.T) {
	dir := t.TempDir()
	tk, err := newTake(dir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	x := tone(3*time.Second, engine.SampleRate)
	tk.write(x[:1000])
	tk.write(x[1000:])
	// As a crash leaves it: the header still says no samples.
	tk.f.Close()
	paths, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	if len(paths) != 1 {
		t.Fatalf("left %v", paths)
	}
	y, _, err := readTake(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(y) != len(x) {
		t.Fatalf("read %d samples of %d", len(y), len(x))
	}
	if got, want := level(y), level(x); math.Abs(got-want) > 0.01 {
		t.Fatalf("level %v, want %v", got, want)
	}
}

// recordingTester shows an app whose model cannot load, with a
// microphone that hears silence, and returns the recordings folder.
func recordingTester(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	models, recordings := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(models, "broken-Q8_0.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var post func(func())
	h := Host{
		Post:     func(fn func()) { post(fn) },
		SetTheme: func(string) {},
		// A tone: silence is not transcribed.
		Record:  fakeMic(tone(time.Minute, 48000), 48000, nil),
		Focused: func() bool { return true },
		Paste:   func(string, paste.Options) error { t.Error("pasted"); return nil },
	}
	a := New(h, Options{Models: models, Settings: returning(t), Recordings: recordings})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 680)
	t.Cleanup(func() {
		a.Close()
		tt.Close()
	})
	tt.Frame()
	return a, tt, recordings
}

func record(t *testing.T, a *App, tt *ui.Tester, heard time.Duration) {
	t.Helper()
	a.startDictation()
	waitFor(t, tt, 5*time.Minute, "recording", func() bool { return a.dict.heard.Peek() >= heard })
}

func TestShortRecordingCancelsAtOnce(t *testing.T) {
	a, tt, dir := recordingTester(t)
	record(t, a, tt, time.Second)
	a.cancelDictation()
	waitFor(t, tt, 5*time.Second, "file removed", func() bool { return len(wavs(dir)) == 0 })
	if a.dict.phase.Peek() != dictIdle {
		t.Fatal("still recording")
	}
}

func wavs(dir string) []string {
	return filesIn(dir, ".wav")
}

func TestLongRecordingCancelsOnSecondPress(t *testing.T) {
	a, tt, dir := recordingTester(t)
	record(t, a, tt, discardAsk)
	a.cancelDictation()
	tt.Frame()
	if a.dict.phase.Peek() != dictRecording || !tt.HasText(locales.DictateDiscardAgain()) {
		t.Fatalf("first press: phase %v, %q", a.dict.phase.Peek(), tt.Texts())
	}
	// Unanswered, the question goes and the recording goes on.
	waitFor(t, tt, discardWait+2*time.Second, "question gone", func() bool { return !a.dict.discard.Peek() })
	a.cancelDictation()
	a.cancelDictation()
	waitFor(t, tt, 5*time.Second, "file removed", func() bool { return len(wavs(dir)) == 0 })
	if a.dict.phase.Peek() != dictIdle {
		t.Fatal("still recording")
	}
}

// A recording that fails to transcribe stays in the history, whole, to
// retry.
func TestFailedRecordingIsKept(t *testing.T) {
	a, tt, dir := recordingTester(t)
	record(t, a, tt, 2*time.Second)
	if err := tt.Click(locales.DictateStop()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 30*time.Second, "error", func() bool { return a.dict.err.Peek() != "" })
	h := a.dict.results.Peek()
	if len(h) != 1 || !h[0].Failed || len(wavs(dir)) != 1 || len(a.leftTakes()) != 0 || !tt.HasText(locales.DictateFailedEntry()) {
		t.Fatalf("history %+v, files %v: %q", h, wavs(dir), tt.Texts())
	}
	x, _, err := readTake(a.audioPath(h[0]))
	if err != nil || heardFor(x) < 2*time.Second {
		t.Fatalf("read %v: %v", heardFor(x), err)
	}
	// The model still cannot load: the retry fails, and the recording
	// stays.
	a.dict.err.Set("")
	if err := tt.Click(locales.DictateRetry()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 30*time.Second, "retry", func() bool { return a.dict.err.Peek() != "" && a.dict.retrying.Peek().IsZero() })
	if h := a.dict.results.Peek(); len(h) != 1 || !h[0].Failed || len(wavs(dir)) != 1 {
		t.Fatalf("after retry: history %+v, files %v", h, wavs(dir))
	}
	a.forget(a.dict.results.Peek()[0])
	if len(wavs(dir)) != 0 {
		t.Errorf("removed dictation left %v", wavs(dir))
	}
}

// A recording removed while a player holds it open is not recovered,
// and goes once the player lets it go.
func TestRemovedRecordingStaysRemoved(t *testing.T) {
	a, _, dir := recordingTester(t)
	s := spoken{Text: "played", At: time.Now(), Audio: "held.wav"}
	path := filepath.Join(dir, s.Audio)
	if err := os.WriteFile(path, wavHeader(0), 0o644); err != nil {
		t.Fatal(err)
	}
	a.remember(s)
	// Go opens files without FILE_SHARE_DELETE, as players do: on
	// Windows the removal fails while it is open.
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a.forget(s)
	if len(a.dict.results.Peek()) != 0 || len(a.leftTakes()) != 0 {
		t.Fatalf("history %+v, left %v", a.dict.results.Peek(), a.leftTakes())
	}
	f.Close()
	a.sweepTakes()
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// A failed dictation whose recording could not be saved does not offer
// a retry.
func TestFailedDictationWithoutRecording(t *testing.T) {
	a, tt, dir := recordingTester(t)
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.o.Recordings = blocked
	var notified []string
	a.h.Notify = func(id, title, body string) { notified = append(notified, body) }
	a.front = false
	record(t, a, tt, 2*time.Second)
	if err := tt.Click(locales.DictateStop()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 30*time.Second, "error", func() bool { return a.dict.err.Peek() != "" })
	if len(a.dict.results.Peek()) != 0 || len(notified) != 1 || notified[0] == locales.DictateFailedBody() {
		t.Fatalf("history %+v, notified %q", a.dict.results.Peek(), notified)
	}
}

// A dictation heard again keeps no recording the user deleted meanwhile.
func TestRetranscribedAfterForget(t *testing.T) {
	a, _, dir := recordingTester(t)
	s := spoken{At: time.Now(), Audio: "take.wav", Failed: true}
	if err := os.WriteFile(filepath.Join(dir, s.Audio), wavHeader(0), 0o644); err != nil {
		t.Fatal(err)
	}
	a.remember(s)
	a.forgetAudio(s)
	a.retranscribed(s.At, "buy milk")
	if h := a.dict.results.Peek(); len(h) != 1 || h[0].Text != "buy milk" || h[0].Audio != "" || h[0].Failed {
		t.Errorf("history %+v", h)
	}
}

// The history finds dictations by their words, deletes a recording
// apart from its text, and says when a recording is about to go.
func TestHistorySearchAndRecordings(t *testing.T) {
	a, tt, dir := recordingTester(t)
	now := time.Now()
	old := spoken{Text: "buy milk", At: now.Add(-keepAudio + 2*24*time.Hour), Audio: "old.wav"}
	if err := os.WriteFile(filepath.Join(dir, old.Audio), wavHeader(0), 0o644); err != nil {
		t.Fatal(err)
	}
	a.remember(old)
	a.remember(spoken{Text: "call Ann", At: now.Add(-time.Hour)})
	tt.Frame()
	until := locales.DictateAudioUntil(when(old.At.Add(keepAudio), now))
	if !tt.HasText("buy milk") || !tt.HasText(until) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Focus(locales.HistorySearch()); err != nil {
		t.Fatal(err)
	}
	tt.Type("ANN")
	tt.Frame()
	if tt.HasText("buy milk") || !tt.HasText("call Ann") {
		t.Fatalf("search: %q", tt.Texts())
	}
	tt.Type("x")
	tt.Frame()
	if !tt.HasText(locales.HistoryNoMatch("ANNx")) {
		t.Fatalf("no match: %q", tt.Texts())
	}
	for range 4 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("milk")
	tt.Frame()
	// Its menu offers to transcribe again, with the model dictation uses,
	// and to delete the recording only.
	if err := tt.Click(locales.DictateMore()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{locales.DictateTranscribeAgain(), locales.DictateForgetAudio(), "-", locales.ActionDelete()}) {
		t.Fatalf("menu %q", got)
	}
	if err := tt.ChooseMenuItem(locales.DictateForgetAudio()); err != nil {
		t.Fatal(err)
	}
	h := a.dict.results.Peek()
	if len(h) != 2 || h[1].Text != "buy milk" || h[1].Audio != "" {
		t.Fatalf("history %+v", h)
	}
	if left := wavs(dir); len(left) != 0 {
		t.Fatalf("files %v", left)
	}
	if got := a.audioLeft(h[1], now); got != "" {
		t.Errorf("left %q without a recording", got)
	}
	if got := a.audioLeft(spoken{At: now, Audio: "x.wav"}, now); got != "" {
		t.Errorf("left %q for a new recording", got)
	}
	if bad := tt.Untracked(); len(bad) > 0 {
		t.Errorf("untracked %v", bad)
	}
}

// A dictation's time shows in the zone of now, whatever zone it was
// kept in.
func TestWhenInLocalTime(t *testing.T) {
	zone := time.FixedZone("EST", -5*3600)
	now := time.Date(2026, 12, 11, 23, 0, 0, 0, zone)
	if got := when(now.Add(-time.Hour).UTC(), now); got != "22:00" {
		t.Errorf("when = %q", got)
	}
}

// Recordings go after keepAudio; failed dictations go with them.
func TestRecordingsExpire(t *testing.T) {
	a, _, dir := recordingTester(t)
	now := time.Now()
	for i, s := range []spoken{
		{Text: "old", At: now.Add(-keepAudio - time.Hour)},
		{At: now.Add(-keepAudio - 2*time.Hour), Failed: true},
		{Text: "new", At: now.Add(-time.Hour)},
	} {
		s.Audio = fmt.Sprintf("%d.wav", i)
		if err := os.WriteFile(filepath.Join(dir, s.Audio), wavHeader(0), 0o644); err != nil {
			t.Fatal(err)
		}
		a.remember(s)
	}
	h := a.dict.results.Peek()
	if len(h) != 2 || h[0].Text != "new" || h[0].Audio == "" || h[1].Text != "old" || h[1].Audio != "" {
		t.Fatalf("history %+v", h)
	}
	if left := wavs(dir); len(left) != 1 || filepath.Base(left[0]) != h[0].Audio {
		t.Fatalf("files %v", left)
	}
}

// Quitting while recording leaves the recording for the next start.
func TestQuitKeepsRecording(t *testing.T) {
	a, tt, dir := recordingTester(t)
	record(t, a, tt, 2*time.Second)
	done := a.dict.done
	a.Close()
	r := <-done
	done <- r
	x, _, err := readTake(r.path)
	if err != nil || heardFor(x) < 2*time.Second || len(a.leftTakes()) != 1 || len(wavs(dir)) != 1 {
		t.Fatalf("read %v: %v", heardFor(x), err)
	}
}

// A recording left by a run is transcribed into the history at the next
// start, which keeps it.
func TestRecoverTakes(t *testing.T) {
	wav, models, lib := os.Getenv("TRANSCRIBE_WAV"), os.Getenv("TAPESCRIPT_MODELS"), os.Getenv("TRANSCRIBE_LIB")
	if wav == "" || models == "" || lib == "" {
		t.Skip("TRANSCRIBE_WAV, TAPESCRIPT_MODELS and TRANSCRIBE_LIB are not set")
	}
	dir := t.TempDir()
	tk, err := newTake(dir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tk.write(readSound(t, wav, engine.SampleRate))
	tk.f.Close()
	var post func(func())
	var notified []string
	a := New(Host{
		Post:     func(fn func()) { post(fn) },
		SetTheme: func(string) {},
		Notify:   func(id, title, body string) { notified = append(notified, id, title, body) },
	}, Options{Runtime: lib, Models: models, Settings: returning(t), Recordings: dir})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 680)
	t.Cleanup(func() {
		a.Close()
		tt.Close()
	})
	a.Resume()
	waitFor(t, tt, 120*time.Second, "history", func() bool { return len(a.dict.results.Peek()) == 1 })
	text := a.dict.results.Peek()[0].Text
	if strings.TrimSpace(text) == "" || len(a.leftTakes()) != 0 || len(wavs(dir)) != 1 || len(notified) != 3 || notified[0] != NoticeDictation {
		t.Fatalf("text %q, files %v, notified %q", text, wavs(dir), notified)
	}
	t.Logf("recovered %q", text)
}

// A long dictation shows how far its transcription is, and its
// recording stays with its text in the history.
func TestLongDictationShowsProgress(t *testing.T) {
	long := os.Getenv("TAPESCRIPT_LONG")
	if long == "" {
		t.Skip("TAPESCRIPT_LONG is not set")
	}
	x := readSound(t, long, 48000)
	dir := t.TempDir()
	a, tt := newTester(t, func(h *Host) {
		h.Record = fakeMic(x, 48000, nil)
		h.Focused = func() bool { return true }
		h.Paste = func(string, paste.Options) error { t.Error("pasted"); return nil }
	})
	a.o.Recordings = dir
	tt.Frame()
	a.startDictation()
	// Nothing was transcribed meanwhile, as on a computer too slow for it.
	a.dict.live.Stop()
	waitFor(t, tt, 60*time.Second, "recording", func() bool { return a.dict.heard.Peek() >= time.Duration(len(x))*time.Second/48000 })
	if err := tt.Click(locales.DictateStop()); err != nil {
		t.Fatal(err)
	}
	var shown bool
	waitFor(t, tt, 5*time.Minute, "result", func() bool {
		if p := a.dict.progress.Peek(); p > 0 && p < 1 && tt.HasText(locales.StatusRunning(p)) {
			shown = true
		}
		return a.dict.phase.Peek() == dictIdle
	})
	if !shown || len(a.dict.results.Peek()) != 1 || len(a.leftTakes()) != 0 || len(wavs(dir)) != 1 {
		t.Fatalf("progress shown %v, results %d, files %v", shown, len(a.dict.results.Peek()), wavs(dir))
	}
}

// Saving a recording copies it where the user chose.
func TestSaveRecording(t *testing.T) {
	a, tt, dir := recordingTester(t)
	to := filepath.Join(t.TempDir(), "saved.wav")
	var offered string
	a.h.SaveFile = func(_, name, _ string, _ []string) string { offered = name; return to }
	want := append(wavHeader(4), 1, 2, 3, 4)
	if err := os.WriteFile(filepath.Join(dir, "a.wav"), want, 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	a.remember(spoken{Text: "hi", At: at, Audio: "a.wav"})
	tt.Frame()
	if err := tt.Click(locales.DictateMore()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.DictateSave()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 5*time.Second, "saved", func() bool {
		got, _ := os.ReadFile(to)
		return string(got) == string(want)
	})
	if offered != "Tapescript "+at.Format("2006-01-02 15-04")+".wav" {
		t.Errorf("offered %q", offered)
	}
}

// Saving over the recording itself keeps it.
func TestSaveRecordingOverItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, []byte("sound"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyRecording(path, path); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "sound" {
		t.Fatalf("left %q", got)
	}
}

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/media"
	"tapescript/internal/mic"
	"tapescript/internal/paste"
	"tapescript/locales"
)

// fakeMic hears samples at rate, then silence, until it is stopped; or
// fails at once with err.
func fakeMic(samples []float32, rate int, err error) func(context.Context, string) iter.Seq2[mic.Chunk, error] {
	return func(ctx context.Context, _ string) iter.Seq2[mic.Chunk, error] {
		return func(yield func(mic.Chunk, error) bool) {
			if err != nil {
				yield(mic.Chunk{}, err)
				return
			}
			x := samples
			for ctx.Err() == nil {
				n := min(len(x), rate/100)
				c := mic.Chunk{Rate: rate, Samples: x[:n]}
				if n == 0 {
					c.Samples = make([]float32, rate/100)
				}
				x = x[n:]
				if !yield(c, nil) {
					return
				}
				time.Sleep(time.Millisecond)
			}
			// As the native stream does once Go cancels it.
			yield(mic.Chunk{}, ctx.Err())
		}
	}
}

// readSound reads a sound file at its own rate, as a microphone hears.
func readSound(t *testing.T, path string, rate int) []float32 {
	t.Helper()
	r, err := media.Open(path, rate)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var x []float32
	for {
		x, err = r.Read(x)
		if err == io.EOF {
			return x
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// waitFor runs frames until ok, or fails after limit.
func waitFor(t *testing.T, tt *ui.Tester, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		tt.Frame()
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s after %v: %q", what, limit, tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// dictate records what the fake microphone hears, then stops.
func dictate(t *testing.T, a *App, tt *ui.Tester, heard time.Duration) {
	t.Helper()
	a.startDictation()
	tt.Frame()
	waitFor(t, tt, 30*time.Second, "recording", func() bool { return a.dict.heard.Peek() >= heard })
	if err := tt.Click(locales.DictateStop()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, 60*time.Second, "result", func() bool { return a.dict.phase.Peek() == dictIdle })
}

// TestDictateRealMicrophone records two seconds from the default
// microphone and transcribes them onto the page, when MIC_TEST is set.
func TestDictateRealMicrophone(t *testing.T) {
	if os.Getenv("MIC_TEST") == "" {
		t.Skip("MIC_TEST is not set")
	}
	a, tt := newTester(t, func(h *Host) {
		h.Record = mic.Record
		h.Focused = func() bool { return true }
		h.Paste = func(string, paste.Options) error { t.Error("pasted"); return nil }
	})
	dictate(t, a, tt, 2*time.Second)
	if e := a.dict.err.Peek(); e != "" {
		t.Fatal(e)
	}
	t.Logf("levels %v, results %+v", a.dict.levels.Peek(), a.dict.results.Peek())
}

func TestDictateShowsOnPage(t *testing.T) {
	wav := os.Getenv("TRANSCRIBE_WAV")
	if wav == "" {
		t.Skip("TRANSCRIBE_WAV is not set")
	}
	x := readSound(t, wav, 48000)
	var pasted []string
	a, tt := newTester(t, func(h *Host) {
		h.Record = fakeMic(x, 48000, nil)
		h.Focused = func() bool { return true }
		h.Paste = func(s string, _ paste.Options) error { pasted = append(pasted, s); return nil }
	})
	dictate(t, a, tt, time.Duration(len(x))*time.Second/48000)
	res := a.dict.results.Peek()
	if len(res) != 1 || len(pasted) != 0 {
		t.Fatalf("results %+v, pasted %+v, %+v", res, pasted, a.dict.err.Peek())
	}
	t.Logf("heard %q", res[0].Text)
	if !tt.HasText(res[0].Text) {
		t.Errorf("the page does not show %q: %q", res[0].Text, tt.Texts())
	}
}

func TestDictateTypesIntoTheProgramInFront(t *testing.T) {
	wav := os.Getenv("TRANSCRIBE_WAV")
	if wav == "" {
		t.Skip("TRANSCRIBE_WAV is not set")
	}
	x := readSound(t, wav, 44100)
	pasted := make(chan string, 1)
	var kept bool
	a, tt := newTester(t, func(h *Host) {
		h.Record = fakeMic(x, 44100, nil)
		h.Focused = func() bool { return false }
		h.Paste = func(s string, o paste.Options) error { kept = o.Keep; pasted <- s; return nil }
	})
	a.page.Set(pageSettings)
	tt.Frame()
	if err := tt.Click(locales.KeepTextLabel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.Peek().KeepText {
		t.Fatal("the switch did not keep the text")
	}
	a.showLibrary()
	dictate(t, a, tt, time.Duration(len(x))*time.Second/44100)
	select {
	case s := <-pasted:
		if s != a.dict.results.Peek()[0].Text || strings.TrimSpace(s) == "" || !kept {
			t.Errorf("pasted %+v (keep %v), results %+v", s, kept, a.dict.results.Peek())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing pasted")
	}
}

func TestDictationModelOfItsOwn(t *testing.T) {
	wav := os.Getenv("TRANSCRIBE_WAV")
	if wav == "" {
		t.Skip("TRANSCRIBE_WAV is not set")
	}
	x := readSound(t, wav, 48000)
	a, tt := newTester(t, func(h *Host) {
		h.Record = fakeMic(x, 48000, nil)
		h.Focused = func() bool { return true }
	})
	const qwen = "Qwen3-ASR-0.6B-Q8_0.gguf"
	if _, err := os.Stat(filepath.Join(a.modelsDir(), qwen)); err != nil {
		t.Skip(err)
	}
	a.setSettings(func(set *Settings) { set.DictateModel = qwen })
	dictate(t, a, tt, time.Duration(len(x))*time.Second/48000)
	res := a.dict.results.Peek()
	if len(res) != 1 {
		t.Fatalf("results %v, %q", res, a.dict.err.Peek())
	}
	t.Logf("heard %q", res[0].Text)
	a.mu.Lock()
	_, ok := a.loaded[filepath.Join(a.modelsDir(), qwen)]
	a.mu.Unlock()
	if !ok {
		t.Errorf("Qwen not loaded: %v", a.loaded)
	}
}

// modelsWithOne is a models folder with a file named as a model, which
// the tests that transcribe nothing need to start dictating.
func modelsWithOne(t *testing.T) string {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "cohere-transcribe-2.0-nano-Q8_0.gguf"), []byte("x"), 0o644)
	return dir
}

func TestDictateCancelKeepsNothing(t *testing.T) {
	var pasted []string
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record:  fakeMic(nil, 16000, nil),
		Focused: func() bool { return false },
		Paste:   func(s string, _ paste.Options) error { pasted = append(pasted, s); return nil },
	})
	a.startDictation()
	tt.Frame()
	waitFor(t, tt, 5*time.Second, "recording", func() bool { return a.dict.heard.Peek() > 0 })
	if err := tt.Click(locales.ActionCancel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	time.Sleep(50 * time.Millisecond)
	tt.Frame()
	if a.dict.phase.Peek() != dictIdle || len(a.dict.results.Peek()) != 0 || len(pasted) != 0 {
		t.Errorf("phase %v, results %+v, pasted %+v", a.dict.phase.Peek(), a.dict.results.Peek(), pasted)
	}
	if !tt.HasText(locales.StartRecording()) {
		t.Errorf("the recorder stays: %q", tt.Texts())
	}
}

func TestDictateMicFailure(t *testing.T) {
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record:   fakeMic(nil, 16000, errors.New("device unplugged")),
		AllowMic: func(func()) {},
	})
	a.startDictation()
	tt.Frame()
	want := locales.DictateMicFailed()
	// What was heard before the failure is transcribed first.
	waitFor(t, tt, 5*time.Second, "error", func() bool { return tt.HasText(want) && a.dict.phase.Peek() == dictIdle })
	if !tt.HasText(locales.DictateMicSettings()) || a.dict.phase.Peek() != dictIdle {
		t.Errorf("phase %v: %q", a.dict.phase.Peek(), tt.Texts())
	}
}

func TestDictateWithoutModel(t *testing.T) {
	var calls []string
	var press func()
	a, tt := plainTester(t, Host{
		Shortcut: func(acc string, fn func()) (func(), error) {
			calls = append(calls, acc)
			press = fn
			return func() { calls = append(calls, "off "+acc) }, nil
		},
	})
	if len(calls) != 1 || calls[0] != defaultShortcut() {
		t.Fatalf("shortcuts %q", calls)
	}
	press()
	tt.Frame()
	if a.dict.phase.Peek() != dictIdle || a.dict.notice.Peek() != locales.DictateNoModel() {
		t.Errorf("phase %v, notice %q", a.dict.phase.Peek(), a.dict.notice.Peek())
	}
	a.front = false
	if !a.pill() {
		t.Error("no pill outside the window")
	}
	a.front = true
	if a.pill() {
		t.Error("a pill over the window")
	}
}

func TestShortcutChanges(t *testing.T) {
	var calls []string
	k, _ := ui.ParseKeyShortcut("Ctrl+Shift+D")
	a, tt := plainTester(t, Host{
		Shortcut: func(acc string, fn func()) (func(), error) {
			if acc == k.Accelerator() {
				return nil, errors.New("taken")
			}
			calls = append(calls, acc)
			return func() { calls = append(calls, "off "+acc) }, nil
		},
	})
	a.page.Set(pageSettings)
	tt.Frame()
	a.saveShortcut(k)
	tt.Frame()
	if !tt.HasText(locales.ShortcutTaken()) {
		t.Errorf("no error: %q", tt.Texts())
	}
	a.saveShortcut(ui.KeyShortcut{})
	tt.Frame()
	if tt.HasText(locales.ShortcutTaken()) || !a.settings.Peek().NoShortcut {
		t.Errorf("settings %+v: %q", a.settings.Peek(), tt.Texts())
	}
	want := []string{defaultShortcut(), "off " + defaultShortcut()}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Errorf("shortcuts %q, want %q", calls, want)
	}
}

func TestShortcutRetry(t *testing.T) {
	held := true
	var on []string
	a, tt := plainTester(t, Host{
		Shortcut: func(acc string, fn func()) (func(), error) {
			if held {
				return nil, errors.New("taken")
			}
			on = append(on, acc)
			return func() {}, nil
		},
	})
	a.page.Set(pageSettings)
	tt.Frame()
	if !tt.HasText(locales.ShortcutTaken()) || !tt.HasText(locales.ActionRetry()) {
		t.Fatalf("no taken shortcut to retry: %q", tt.Texts())
	}
	held = false
	tt.Click(locales.ActionRetry())
	tt.Frame()
	if tt.HasText(locales.ShortcutTaken()) || len(on) != 1 || on[0] != defaultShortcut() {
		t.Errorf("registered %q: %q", on, tt.Texts())
	}
}

func TestShortcutNeedsModifier(t *testing.T) {
	k, _ := ui.ParseKeyShortcut("F8")
	if checkShortcut(k) == nil {
		t.Error("F8 alone allowed")
	}
	k, _ = ui.ParseKeyShortcut("Ctrl+F8")
	if err := checkShortcut(k); err != nil {
		t.Error(err)
	}
}

func TestEscapeCancelsWithSounds(t *testing.T) {
	var cues []bool
	keys := map[string]func(){}
	var tray []bool
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record: fakeMic(nil, 16000, nil),
		Shortcut: func(acc string, fn func()) (func(), error) {
			keys[acc] = fn
			return func() { delete(keys, acc) }, nil
		},
		Cue:       func(start bool) { cues = append(cues, start) },
		Dictating: func(on bool) { tray = append(tray, on) },
	})
	keys[defaultShortcut()]()
	tt.Frame()
	esc := keys["Escape"]
	if a.dict.phase.Peek() != dictRecording || esc == nil {
		t.Fatalf("phase %v, keys %v", a.dict.phase.Peek(), keys)
	}
	esc()
	tt.Frame()
	if a.dict.phase.Peek() != dictIdle || keys["Escape"] != nil {
		t.Fatalf("phase %v, keys %v", a.dict.phase.Peek(), keys)
	}
	if fmt.Sprint(cues) != "[true false]" || fmt.Sprint(tray) != "[true false]" {
		t.Errorf("cues %v, tray %v", cues, tray)
	}
	a.setSettings(func(set *Settings) { set.NoSounds = true })
	keys[defaultShortcut()]()
	esc = keys["Escape"]
	esc()
	if len(cues) != 2 {
		t.Errorf("sounds off, cues %v", cues)
	}
}

// Escape cancels a short recording only: after discardAsk other apps
// get it back.
func TestEscapeLetGoOfLongRecording(t *testing.T) {
	keys := map[string]func(){}
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record: fakeMic(tone(discardAsk+2*time.Second, 16000), 16000, nil),
		Shortcut: func(acc string, fn func()) (func(), error) {
			keys[acc] = fn
			return func() { delete(keys, acc) }, nil
		},
	})
	keys[defaultShortcut()]()
	tt.Frame()
	if keys["Escape"] == nil {
		t.Fatal("Escape not taken")
	}
	waitFor(t, tt, 30*time.Second, "long recording", func() bool { return a.dict.heard.Peek() >= discardAsk })
	tt.Frame()
	if keys["Escape"] != nil || a.dict.phase.Peek() != dictRecording {
		t.Fatalf("phase %v, keys %v", a.dict.phase.Peek(), keys)
	}
}

// The text of a dictation goes to the window it was started in only;
// another in front gets a notification instead.
func TestDictationPastesWhereItStarted(t *testing.T) {
	for _, moved := range []bool{false, true} {
		var pasted, notified []string
		front := uint64(1)
		a, tt := plainTesterIn(t, modelsWithOne(t), Host{
			Record:  fakeMic(nil, 16000, nil),
			Focused: func() bool { return false },
			Front:   func() uint64 { return front },
			Paste:   func(s string, _ paste.Options) error { pasted = append(pasted, s); return nil },
			Notify:  func(id, title, body string) { notified = append(notified, id, title, body) },
		})
		a.startDictation()
		if moved {
			front = 2
		}
		a.dict.phase.Set(dictTranscribing)
		a.dict.done = nil
		// What stopDictation does once the text is back, with the window
		// behind.
		a.front = false
		a.deliver(spoken{Text: "hello", At: time.Now()}, time.Second, 1, true, paste.Options{})
		time.Sleep(50 * time.Millisecond)
		tt.Frame()
		if moved != (len(pasted) == 0) || moved != (len(notified) == 3) || len(a.dict.results.Peek()) != 1 {
			t.Errorf("moved %v: pasted %q, notified %q", moved, pasted, notified)
		}
		if moved && notified[2] != locales.DictateNotPasted() {
			t.Errorf("notified %q", notified)
		}
	}
}

// A window that comes in front as the keys go gets nothing either.
func TestDictationNotPastedWhenMovedWhilePasting(t *testing.T) {
	var target uint64
	var notified []string
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{
		Record:  fakeMic(nil, 16000, nil),
		Focused: func() bool { return false },
		Front:   func() uint64 { return 1 },
		Paste:   func(_ string, o paste.Options) error { target = o.Target; return paste.ErrMoved },
		Notify:  func(id, title, body string) { notified = append(notified, body) },
	})
	a.front = false
	a.deliver(spoken{Text: "hello", At: time.Now()}, time.Second, 1, true, paste.Options{})
	waitFor(t, tt, 5*time.Second, "notification", func() bool { return len(notified) > 0 })
	if target != 1 || notified[0] != locales.DictateNotPasted() || a.dict.err.Peek() != "" {
		t.Fatalf("target %d, notified %q, error %q", target, notified, a.dict.err.Peek())
	}
}

// Quitting while dictating asks first.
func TestQuitAsksWhileDictating(t *testing.T) {
	quit := 0
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{Record: fakeMic(nil, 16000, nil), Quit: func() { quit++ }})
	a.startDictation()
	a.RequestQuit()
	tt.Frame()
	if quit != 0 || !tt.HasText(locales.QuitDictationTitle()) {
		t.Fatalf("quit %d: %q", quit, tt.Texts())
	}
	if err := tt.Click(locales.QuitDictationKeep()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if quit != 0 || a.dict.phase.Peek() != dictRecording {
		t.Fatalf("kept: quit %d, phase %v", quit, a.dict.phase.Peek())
	}
}

// The shortcut pressed while the last recording transcribes says so.
func TestShortcutWhileTranscribing(t *testing.T) {
	a, tt := plainTesterIn(t, modelsWithOne(t), Host{})
	a.dict.phase.Set(dictTranscribing)
	a.toggleDictation()
	tt.Frame()
	if !tt.HasText(locales.DictateStillTranscribing()) {
		t.Fatalf("%q", tt.Texts())
	}
}

// What is said shows before the recording ends, and what a pass settled is
// in the text once.
func TestDictateShowsWhatIsSaid(t *testing.T) {
	wav := os.Getenv("TRANSCRIBE_WAV")
	if wav == "" {
		t.Skip("TRANSCRIBE_WAV is not set")
	}
	x := readSound(t, wav, 16000)
	a, tt := newTester(t, func(h *Host) {
		h.Record = fakeMic(slices.Concat(x, x, x), 16000, nil)
		h.Focused = func() bool { return true }
	})
	a.startDictation()
	waitFor(t, tt, 60*time.Second, "settled text", func() bool { _, n, _ := a.dict.live.Settled(); return n > 0 })
	waitFor(t, tt, 60*time.Second, "text on the page", func() bool {
		said := a.dict.said.Peek()
		return a.dict.heard.Peek() >= 3*heardFor(x) && said != "" && tt.HasText(said)
	})
	a.stopDictation()
	waitFor(t, tt, 60*time.Second, "result", func() bool { return a.dict.phase.Peek() == dictIdle })
	got := a.dict.results.Peek()[0].Text
	whole, _, err := a.speaker(a.dictationModel()).transcribe(slices.Concat(x, x, x), engine.Language{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, want := len(got), len(whole); n < want*9/10 || n > want*11/10 {
		t.Errorf("%q instead of %q", got, whole)
	}
}

func TestTyping(t *testing.T) {
	typed := make(chan string, 1)
	var method paste.Method
	a, _ := plainTester(t, Host{Paste: func(s string, o paste.Options) error { method = o.Method; typed <- s; return nil }})
	want := paste.Type
	if runtime.GOOS == "darwin" {
		want = paste.CtrlV
	}
	for typing, want := range map[string]paste.Method{"": want, "keys": paste.Type, "paste": paste.CtrlV, "shift-insert": paste.ShiftInsert} {
		a.setSettings(func(set *Settings) { set.Typing = typing })
		a.deliver(spoken{Text: "one\ntwo", At: time.Now()}, time.Second, 0, true, a.pasteOptions())
		// A line break would send a message in the middle.
		if s := <-typed; s != "one two" || method != want {
			t.Errorf("%q typed %q with %v", typing, s, method)
		}
	}
}

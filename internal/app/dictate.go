package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/mic"
	"tapescript/internal/paste"
	"tapescript/internal/pcm"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

// ErrMicDenied is what Host.Record yields when the system keeps the
// microphone from the app.
var ErrMicDenied = errors.New("no access to the microphone")

type dictPhase int

const (
	dictIdle dictPhase = iota
	dictRecording
	dictTranscribing
)

const (
	// Recordings shorter than this are taken as a slip.
	minSpeech = 300 * time.Millisecond
	// The level and the time heard change at most this often.
	levelEvery = 33 * time.Millisecond
	// How long a notice stays on the pill.
	noticeTime = 4 * time.Second
	// How many results the history keeps.
	keptResults = 50
)

// defaultShortcut starts and stops dictation unless the user chose
// another. Ctrl+Option+Space switches input sources on a Mac.
func defaultShortcut() string {
	if runtime.GOOS == "darwin" {
		return "Alt+Space"
	}
	return "Ctrl+Alt+Space"
}

// dictation is speech typed into the program in front, or shown on the
// Dictate page. Its signals change on the main thread.
type dictation struct {
	phase *ui.Signal[dictPhase]
	// levels are how loud the microphone heard lately, the newest last.
	levels *ui.Signal[[bars]float64]
	heard  *ui.Signal[time.Duration]
	// results are what was said, newest first.
	results *ui.Signal[[]spoken]
	// err is a problem shown on the page; notice one shown on the pill.
	err      *ui.Signal[string]
	notice   *ui.Signal[string]
	noticeN  int
	allowMic *ui.Signal[bool]
	allowKey *ui.Signal[bool]

	shortcut    *ui.Signal[ui.KeyShortcut]
	shortcutErr *ui.Signal[string]
	unregister  func()
	// escOff stops Escape from canceling, which it does while recording.
	escOff func()
	// unmute brings the sound back, while dictation keeps it muted.
	unmute func()
	muting int

	stop context.CancelFunc
	done chan recording
}

type recording struct {
	pcm []float32
	err error
}

// spoken is a dictation's text, and when it was said.
type spoken struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

func newDictation() *dictation {
	return &dictation{
		phase:       ui.NewSignal(dictIdle),
		levels:      ui.NewSignal([bars]float64{}),
		heard:       ui.NewSignal(time.Duration(0)),
		results:     ui.NewSignalFunc([]spoken(nil), slices.Equal),
		err:         ui.NewSignal(""),
		notice:      ui.NewSignal(""),
		allowMic:    ui.NewSignal(false),
		allowKey:    ui.NewSignal(false),
		shortcut:    ui.NewSignal(ui.KeyShortcut{}),
		shortcutErr: ui.NewSignal(""),
	}
}

// listen registers the shortcut the settings name.
func (a *App) listen() {
	set := a.settings.Peek()
	acc := set.Shortcut
	if acc == "" && !set.NoShortcut {
		acc = defaultShortcut()
	}
	k, err := ui.ParseKeyShortcut(acc)
	if err != nil {
		log.Printf("shortcut %q: %v", acc, err)
	}
	a.setShortcut(k)
}

// setShortcut makes k the shortcut, the zero value for none.
func (a *App) setShortcut(k ui.KeyShortcut) {
	d := a.dict
	if d.unregister != nil {
		d.unregister()
		d.unregister = nil
	}
	d.shortcut.Set(k)
	d.shortcutErr.Set("")
	if k.IsZero() || a.h.Shortcut == nil {
		return
	}
	off, err := a.h.Shortcut(k.Accelerator(), a.shortcutPressed)
	if err != nil {
		log.Printf("shortcut %s: %v", k.Accelerator(), err)
		d.shortcutErr.Set(locales.ShortcutTaken())
		return
	}
	d.unregister = off
}

func (a *App) saveShortcut(k ui.KeyShortcut) {
	a.setShortcut(k)
	a.setSettings(func(set *Settings) {
		set.Shortcut = k.Accelerator()
		set.NoShortcut = k.IsZero()
		if set.Shortcut == defaultShortcut() {
			set.Shortcut = ""
		}
	})
}

// holdPoll is how often a held shortcut is checked for its release.
const holdPoll = 20 * time.Millisecond

// shortcutPressed starts or stops dictating; with Hold, it records until
// the shortcut's key is let go.
func (a *App) shortcutPressed() {
	d := a.dict
	var held func() bool
	if a.settings.Peek().Hold && a.h.Held != nil && d.phase.Peek() == dictIdle {
		held = a.h.Held(d.shortcut.Peek().Accelerator())
	}
	a.toggleDictation()
	if held == nil || d.phase.Peek() != dictRecording {
		return
	}
	done := d.done
	go func() {
		for held() {
			time.Sleep(holdPoll)
		}
		a.h.Post(func() {
			if d.done == done && d.phase.Peek() == dictRecording {
				a.stopDictation()
			}
		})
	}()
}

// ToggleDictation starts dictating, or stops and types what was said.
func (a *App) ToggleDictation() { a.toggleDictation() }

func (a *App) toggleDictation() {
	switch a.dict.phase.Peek() {
	case dictIdle:
		a.startDictation()
	case dictRecording:
		a.stopDictation()
	}
}

// startDictation records until stopDictation or cancelDictation.
func (a *App) startDictation() {
	d := a.dict
	d.err.Set("")
	d.allowMic.Set(false)
	d.allowKey.Set(false)
	model := a.dictationModel()
	if model == "" {
		a.problem(locales.DictateNoModel())
		return
	}
	// Loading takes seconds, which the user spends speaking.
	go a.share(filepath.Join(a.modelsDir(), model)).warm()
	name := a.settings.Peek().Microphone
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan recording, 1)
	d.stop, d.done = cancel, done
	d.levels.Set([bars]float64{})
	d.heard.Set(0)
	d.notice.Set("")
	a.cue(true)
	a.setPhase(dictRecording)
	go func() {
		var (
			r    recording
			rs   *pcm.Resampler
			last time.Time
		)
		for c, err := range a.h.Record(ctx, name) {
			if err != nil {
				// Stopping ends the stream with the context's error.
				if ctx.Err() == nil {
					r.err = err
				}
				break
			}
			if rs == nil {
				rs = pcm.NewResampler(c.Rate, engine.SampleRate)
			}
			r.pcm = rs.Write(r.pcm, c.Samples)
			if now := time.Now(); now.Sub(last) >= levelEvery {
				last = now
				l, heard := level(c.Samples), time.Duration(len(r.pcm))*time.Second/engine.SampleRate
				a.h.Post(func() {
					if d.done == done {
						r := d.levels.Peek()
						copy(r[:], r[1:])
						r[bars-1] = l
						d.levels.Set(r)
						d.heard.Set(heard)
					}
				})
			}
			if ctx.Err() != nil {
				break
			}
		}
		if rs != nil {
			r.pcm = rs.Flush(r.pcm)
		}
		if r.err != nil {
			a.h.Post(func() {
				if d.done == done && d.phase.Peek() == dictRecording {
					d.stop()
					a.setPhase(dictIdle)
					a.micFailed(r.err)
				}
			})
		}
		done <- r
	}()
}

// stopDictation ends the recording and types what was said: into the
// program in front, or onto the page while the window is in front.
func (a *App) stopDictation() {
	d := a.dict
	a.soundBack()
	d.stop()
	a.cue(false)
	a.setPhase(dictTranscribing)
	done := d.done
	file := a.dictationModel()
	model := a.share(filepath.Join(a.modelsDir(), file))
	language := a.language()
	// Another model than the files' may not hear the language chosen.
	other := file != a.chosenModel()
	chosen := a.settings.Peek().Language
	typeOut := a.h.Focused == nil || !a.h.Focused()
	o := a.pasteOptions()
	go func() {
		r := <-done
		if r.err != nil {
			return // micFailed told the user
		}
		if other {
			info, err := engine.ReadInfo(a.o.Runtime, model.path)
			if err != nil {
				log.Print(err)
			}
			language = chooseLanguage(info, chosen)
		}
		var text string
		var err error
		if time.Duration(len(r.pcm))*time.Second/engine.SampleRate >= minSpeech {
			start := time.Now()
			text, err = transcript.Speech(context.Background(), model, r.pcm, language)
			log.Printf("dictated %v in %v", time.Duration(len(r.pcm))*time.Second/engine.SampleRate, time.Since(start).Round(time.Millisecond))
		}
		a.h.Post(func() {
			if d.done != done {
				return
			}
			a.setPhase(dictIdle)
			if err != nil {
				log.Printf("dictation: %v", err)
				a.problem(locales.DictateFailed(errorText(err)))
				return
			}
			text = a.polish(text, language)
			if text == "" {
				return
			}
			a.remember(text)
			if typeOut {
				if a.settings.Peek().After == "space" {
					text += " "
				}
				go a.typeOut(text, o)
			}
		})
	}()
}

func (a *App) cancelDictation() {
	d := a.dict
	if d.phase.Peek() != dictRecording {
		return
	}
	a.soundBack()
	d.stop()
	d.done = nil
	a.cue(false)
	a.setPhase(dictIdle)
}

// setPhase moves dictation on, and tells the pill and the tray.
func (a *App) setPhase(p dictPhase) {
	d := a.dict
	was := d.phase.Peek()
	d.phase.Set(p)
	if (was == dictRecording) != (p == dictRecording) {
		if p == dictRecording {
			a.listenEscape()
			a.muteSound()
		} else {
			if d.escOff != nil {
				d.escOff()
				d.escOff = nil
			}
			a.soundBack()
		}
		if a.h.Dictating != nil {
			a.h.Dictating(p == dictRecording)
		}
	}
	a.syncPill()
}

// listenEscape makes Escape cancel the recording, in any app.
func (a *App) listenEscape() {
	if a.h.Shortcut == nil {
		return
	}
	off, err := a.h.Shortcut("Escape", a.cancelDictation)
	if err != nil {
		log.Printf("escape: %v", err)
		return
	}
	a.dict.escOff = off
}

// muteAfter leaves the start sound time to play before the sound goes.
const muteAfter = 250 * time.Millisecond

// muteSound silences the computer while dictation records, if the user
// asked.
func (a *App) muteSound() {
	d := a.dict
	if !a.settings.Peek().Mute || a.h.Mute == nil {
		return
	}
	d.muting++
	n := d.muting
	time.AfterFunc(muteAfter, func() {
		a.h.Post(func() {
			if d.muting != n || d.phase.Peek() != dictRecording {
				return
			}
			restore, err := a.h.Mute()
			if err != nil {
				log.Printf("mute: %v", err)
				return
			}
			d.unmute = restore
		})
	})
}

// soundBack brings back the sound that muteSound silenced.
func (a *App) soundBack() {
	d := a.dict
	d.muting++
	if d.unmute != nil {
		d.unmute()
		d.unmute = nil
	}
}

func (a *App) cue(start bool) {
	if a.h.Cue != nil && !a.settings.Peek().NoSounds {
		a.h.Cue(start)
	}
}

// pasteOptions are how the settings say to type.
func (a *App) pasteOptions() paste.Options {
	set := a.settings.Peek()
	o := paste.Options{Keep: set.KeepText, Enter: set.After == "enter"}
	switch set.Typing {
	case "shift-insert":
		o.Method = paste.ShiftInsert
	case "keys":
		o.Method = paste.Type
	}
	return o
}

// remember puts text first in the history.
func (a *App) remember(text string) {
	d := a.dict
	old := d.results.Peek()
	d.results.Set(append([]spoken{{Text: text, At: time.Now()}}, old[:min(len(old), keptResults-1)]...))
	a.saveHistory()
}

func (a *App) forget(s spoken) {
	a.dict.results.Set(slices.DeleteFunc(slices.Clone(a.dict.results.Peek()), func(x spoken) bool { return x == s }))
	a.saveHistory()
}

func (a *App) clearHistory() {
	a.dict.results.Set(nil)
	a.saveHistory()
}

func (a *App) loadHistory() {
	if a.o.History == "" {
		return
	}
	b, err := os.ReadFile(a.o.History)
	if err != nil {
		return
	}
	var h []spoken
	if err := json.Unmarshal(b, &h); err != nil {
		log.Printf("history: %v", err)
		return
	}
	a.dict.results.Set(h)
}

func (a *App) saveHistory() {
	if a.o.History == "" {
		return
	}
	h := a.dict.results.Peek()
	if len(h) == 0 {
		if err := os.Remove(a.o.History); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("history: %v", err)
		}
		return
	}
	b, _ := json.MarshalIndent(h, "", "  ")
	if err := writeFile(a.o.History, b); err != nil {
		log.Printf("history: %v", err)
	}
}

func (a *App) typeOut(text string, o paste.Options) {
	err := a.h.Paste(text, o)
	if err == nil {
		return
	}
	log.Printf("paste: %v", err)
	a.h.Post(func() {
		switch {
		case errors.Is(err, paste.ErrElevated):
			a.problem(locales.PasteElevated())
		case errors.Is(err, paste.ErrNoAccess):
			a.problem(locales.PasteNoAccess())
			a.dict.allowKey.Set(true)
		default:
			a.problem(locales.PasteFailed())
		}
	})
}

func (a *App) micFailed(err error) {
	log.Printf("microphone: %v", err)
	switch {
	case errors.Is(err, mic.ErrNoDevice):
		a.problem(locales.DictateNoMic())
		return
	case errors.Is(err, ErrMicDenied):
		a.problem(locales.DictateMicDenied())
		a.dict.allowMic.Set(true)
		return
	}
	a.problem(locales.DictateMicFailed())
	a.dict.allowMic.Set(true)
}

// problem tells the user what went wrong, on the page and on the pill.
func (a *App) problem(message string) {
	d := a.dict
	d.err.Set(message)
	d.notice.Set(message)
	d.noticeN++
	n := d.noticeN
	a.syncPill()
	time.AfterFunc(noticeTime, func() {
		a.h.Post(func() {
			if d.noticeN == n {
				d.notice.Set("")
				a.syncPill()
			}
		})
	})
}

// pill says whether the pill shows: while dictation works or has
// something to say, and the window is not in front, where the page says
// it.
func (a *App) pill() bool {
	d := a.dict
	return !a.front && (d.phase.Peek() != dictIdle || d.notice.Peek() != "")
}

func (a *App) syncPill() {
	if a.h.ShowPill != nil {
		a.h.ShowPill(a.pill())
	}
}

// level is how loud samples are, from 0 for silence to 1.
func level(x []float32) float64 {
	if len(x) == 0 {
		return 0
	}
	var sum float64
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	db := 10 * math.Log10(sum/float64(len(x))+1e-12)
	return min(max((db+60)/50, 0), 1)
}

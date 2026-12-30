package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"github.com/Bush2021/mygo-kit/desk"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
	// How long a dictation's recording is kept after it.
	keepAudio = 14 * 24 * time.Hour
	// Canceling a recording longer than this takes a second press within
	// discardWait, and Escape no longer cancels it: other apps need it.
	discardAsk  = 10 * time.Second
	discardWait = 3 * time.Second
	// Transcribing more sound than this shows how far it is.
	showProgress = 30 * time.Second
	// A shortcut held at least this long stops the recording as it is let
	// go. One let go sooner leaves that to the next press.
	holdTime = 500 * time.Millisecond
	// What is said shows at least liveEvery after it last did, and, on a
	// slow computer, twice as long as that took, at most liveMost.
	liveEvery = time.Second
	liveMost  = 4 * time.Second
)

// defaultShortcut starts and stops dictation unless the user chose
// another. Ctrl+Option+Space switches input sources on a Mac.
func defaultShortcut() string {
	if runtime.GOOS == "darwin" {
		return "Alt+Space"
	}
	return "Ctrl+Alt+Space"
}

// dictation is speech typed into the program in front, or kept in the
// library. Its signals change on the main thread.
type dictation struct {
	phase *ui.Signal[dictPhase]
	// keeping is true while what is recorded is to become a document of
	// the library.
	keeping *ui.Signal[bool]
	// levels are how loud the microphone heard lately, the newest last.
	levels *ui.Signal[[bars]float64]
	heard  *ui.Signal[time.Duration]
	// said is what was said so far, which the final text can differ from.
	said *ui.Signal[string]
	// following is true while what is said is to show.
	following *ui.Signal[bool]
	// results are what was said, newest first.
	results *ui.Signal[[]spoken]
	// err is a problem shown on the page; notice one shown on the pill.
	err     *ui.Signal[string]
	notice  *ui.Signal[string]
	noticeN int
	// discard is true while a second cancel discards the recording.
	discard  *ui.Signal[bool]
	discardN int
	// progress is how much of the recording is transcribed, -1 when it
	// does not show.
	progress *ui.Signal[float64]
	// waiting is true a while after the shortcut was pressed while the
	// last recording is still transcribed.
	waiting  *ui.Signal[bool]
	waitingN int
	// retrying is when the dictation being transcribed again was said.
	retrying *ui.Signal[time.Time]
	// target is the window in front as the recording started, which
	// alone gets its text.
	target   uint64
	allowMic *ui.Signal[bool]
	allowKey *ui.Signal[bool]

	shortcut    *ui.Signal[ui.KeyShortcut]
	shortcutErr *ui.Signal[string]
	// shortcutFailed: the shortcut chosen doesn't work, as another
	// program held it at start, and Retry may make it.
	shortcutFailed *ui.Signal[bool]
	hotkey         *desk.Hotkey
	// escOff stops Escape from canceling, which it does while recording.
	escOff func()
	// unmute brings the sound back, while dictation keeps it muted.
	unmute func()
	muting int

	stop context.CancelFunc
	done chan recording
	// live transcribes the recording while it goes on.
	live *transcript.Live
}

type recording struct {
	// pcm is what was heard, unless the recording is for the library,
	// which reads its file; heard is how long it is.
	pcm   []float32
	heard time.Duration
	err   error
	// path is the recording's file, "" if it could not be written.
	path string
	at   time.Time
}

// spoken is a dictation's text, and when it was said.
type spoken struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// Audio is the recording's file in the recordings folder, until
	// keepAudio has passed.
	Audio string `json:"audio,omitempty"`
	// Failed is set while the recording has no text, for a retry.
	Failed bool `json:"failed,omitempty"`
	// Unsent is set when the text did not go into another program, as it
	// was meant to.
	Unsent bool `json:"unsent,omitempty"`
}

func newDictation() *dictation {
	return &dictation{
		phase:       ui.NewSignal(dictIdle),
		keeping:     ui.NewSignal(false),
		levels:      ui.NewSignal([bars]float64{}),
		heard:       ui.NewSignal(time.Duration(0)),
		said:        ui.NewSignal(""),
		following:   ui.NewSignal(false),
		results:     ui.NewSignalFunc([]spoken(nil), slices.Equal),
		err:         ui.NewSignal(""),
		notice:      ui.NewSignal(""),
		discard:     ui.NewSignal(false),
		progress:    ui.NewSignal(-1.0),
		waiting:     ui.NewSignal(false),
		retrying:    ui.NewSignal(time.Time{}),
		allowMic:    ui.NewSignal(false),
		allowKey:    ui.NewSignal(false),
		shortcut:    ui.NewSignal(ui.KeyShortcut{}),
		shortcutErr: ui.NewSignal(""),

		shortcutFailed: ui.NewSignal(false),
	}
}

// listen registers the shortcut the settings name.
func (a *App) listen() {
	register := a.h.Shortcut
	if register == nil {
		register = func(string, func()) (func(), error) { return func() {}, nil }
	}
	a.dict.hotkey = desk.NewHotkey(register, a.shortcutPressed, a.shortcutChanged)
	set := a.settings.Peek()
	acc := set.Shortcut
	if acc == "" && !set.NoShortcut {
		acc = defaultShortcut()
	}
	k, err := ui.ParseKeyShortcut(acc)
	if err != nil {
		log.Printf("shortcut %q: %v", acc, err)
	}
	if err := a.dict.hotkey.Set(k.Accelerator()); err != nil {
		log.Printf("shortcut %s: %v", k.Accelerator(), err)
	}
}

// shortcutChanged shows the shortcut the hotkey has, and why it fails.
func (a *App) shortcutChanged() {
	d := a.dict
	k, _ := ui.ParseKeyShortcut(d.hotkey.Keys())
	d.shortcut.Set(k)
	d.shortcutFailed.Set(d.hotkey.Err() != nil)
	if d.hotkey.Err() != nil {
		d.shortcutErr.Set(locales.ShortcutTaken())
	} else {
		d.shortcutErr.Set("")
	}
}

// RetryShortcut registers the shortcut again if another program held it:
// it may have quit since.
func (a *App) RetryShortcut() { a.dict.hotkey.Retry() }

// saveShortcut makes k the shortcut. When another program holds k, the
// shortcut before it stays, and the settings with it.
func (a *App) saveShortcut(k ui.KeyShortcut) {
	if err := a.dict.hotkey.Set(k.Accelerator()); err != nil {
		log.Printf("shortcut %s: %v", k.Accelerator(), err)
		a.dict.shortcutErr.Set(locales.ShortcutTaken())
		if a.dict.hotkey.Keys() != k.Accelerator() {
			return
		}
	}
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

// shortcutPressed starts or stops dictating. A shortcut that stays down
// records until its key is let go.
func (a *App) shortcutPressed() {
	d := a.dict
	// down hears how long the key was down, from now on: starting to
	// record can take longer than a short press.
	var down chan time.Duration
	if a.h.Held != nil && d.phase.Peek() == dictIdle {
		if held := a.h.Held(d.shortcut.Peek().Accelerator()); held != nil {
			down = make(chan time.Duration, 1)
			pressed := time.Now()
			go func() {
				for held() {
					time.Sleep(holdPoll)
				}
				down <- time.Since(pressed)
			}()
		}
	}
	a.ToggleDictation()
	if down == nil || d.phase.Peek() != dictRecording {
		return
	}
	done := d.done
	go func() {
		if <-down < holdTime {
			return
		}
		a.h.Post(func() {
			if d.done == done && d.phase.Peek() == dictRecording {
				a.stopDictation()
			}
		})
	}()
}

// ToggleDictation starts dictating, or stops and types what was said. A
// recording for the library goes on: only its own button ends it.
func (a *App) ToggleDictation() {
	if d := a.dict; d.phase.Peek() == dictRecording && d.keeping.Peek() {
		a.sayWait()
		return
	}
	a.toggleDictation()
}

// StopOrDictate ends what records, a recording for the library too, or
// starts dictating.
func (a *App) StopOrDictate() { a.toggleDictation() }

func (a *App) toggleDictation() {
	switch a.dict.phase.Peek() {
	case dictIdle:
		a.startDictation()
	case dictRecording:
		a.stopDictation()
	case dictTranscribing:
		a.sayWait()
	}
}

// sayWait says for noticeTime why dictation does not start now.
func (a *App) sayWait() {
	d := a.dict
	d.waiting.Set(true)
	d.waitingN++
	n := d.waitingN
	time.AfterFunc(noticeTime, func() {
		a.h.Post(func() {
			if d.waitingN == n {
				d.waiting.Set(false)
			}
		})
	})
}

// startDictation records what to type until stopDictation or
// cancelDictation.
func (a *App) startDictation() {
	if a.dictationModel() == "" {
		a.problem(locales.DictateNoModel())
		return
	}
	a.record(false)
}

// startRecording records a document of the library until stopDictation or
// cancelDictation.
func (a *App) startRecording() {
	if a.dict.phase.Peek() == dictIdle {
		a.record(true)
	}
}

// record records a document of the library if keep, else a dictation.
func (a *App) record(keep bool) {
	d := a.dict
	d.err.Set("")
	d.allowMic.Set(false)
	d.allowKey.Set(false)
	name := a.settings.Peek().Microphone
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan recording, 1)
	d.stop, d.done = cancel, done
	d.levels.Set([bars]float64{})
	d.heard.Set(0)
	d.notice.Set("")
	d.discard.Set(false)
	d.progress.Set(-1)
	d.target = 0
	if a.h.Front != nil {
		d.target = a.h.Front()
	}
	start := time.Now()
	dir := a.o.Recordings
	if keep {
		dir = a.o.Library
	}
	var tk *take
	if dir != "" {
		var err error
		if tk, err = newTake(dir, start); err != nil {
			log.Printf("recording: %v", err)
		}
	}
	if keep && tk == nil {
		cancel()
		a.problem(locales.RecordingFailed())
		return
	}
	d.keeping.Set(keep)
	d.said.Set("")
	live := &transcript.Live{}
	d.live = live
	d.following.Set(true)
	go a.follow(ctx, live, keep, done)
	log.Print("dictation started")
	a.cue(true)
	a.setPhase(dictRecording)
	go func() {
		var (
			r    = recording{at: start}
			rs   *pcm.Resampler
			last time.Time
			n    int
		)
		// hear takes what was heard with more at its end.
		hear := func(x []float32) {
			more := x[len(r.pcm):]
			tk.write(more)
			live.Hear(more)
			n += len(more)
			r.pcm, r.heard = x, time.Duration(n)*time.Second/engine.SampleRate
			if keep {
				r.pcm = x[:0]
			}
		}
		defer func() {
			if tk != nil {
				tk.close()
				r.path = tk.path
			}
			done <- r
		}()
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
			hear(rs.Write(r.pcm, c.Samples))
			if keep && tk.err != nil {
				r.err = tk.err
				break
			}
			if now := time.Now(); now.Sub(last) >= levelEvery {
				last = now
				l, heard := level(c.Samples), r.heard
				a.h.Post(func() {
					if d.done == done {
						r := d.levels.Peek()
						copy(r[:], r[1:])
						r[bars-1] = l
						d.levels.Set(r)
						d.heard.Set(heard)
						if heard >= discardAsk {
							a.escapeOff()
						}
					}
				})
			}
		}
		if rs != nil {
			hear(rs.Flush(r.pcm))
		}
		if r.err != nil {
			a.h.Post(func() {
				if d.done == done && d.phase.Peek() == dictRecording {
					if keep && tk.err != nil {
						a.problem(locales.RecordingStopped(explain(r.err)))
					} else {
						a.micFailed(r.err)
					}
					// What was heard before the microphone failed is
					// transcribed all the same.
					a.stopDictation()
				}
			})
		}
	}()
}

// follow shows what live hears as it is said, until ctx ends with the
// recording done. Each pass takes the model and device that the settings
// name by then.
func (a *App) follow(ctx context.Context, live *transcript.Live, keep bool, done chan recording) {
	d := a.dict
	defer func() {
		live.Stop()
		a.h.Post(func() {
			if d.done == done {
				d.following.Set(false)
			}
		})
	}()
	var (
		sp    speaker
		known = make(chan bool, 1)
		wait  time.Duration
	)
	for first := true; ; first = false {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		a.h.Post(func() {
			file := a.dictationModel()
			if keep {
				file = a.chosenModel()
			}
			sp = a.speaker(file)
			known <- file != ""
		})
		select {
		case <-ctx.Done():
			return
		case ok := <-known:
			if !ok {
				return
			}
		}
		if first {
			// Loading takes seconds, which the user spends speaking.
			sp.model.warm()
			wait = liveEvery
			continue
		}
		start := time.Now()
		language := sp.tell()
		text, err := live.Pass(ctx, sp.model, language)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("live text: %v", err)
			}
			return
		}
		wait = min(max(liveEvery, 2*time.Since(start)), liveMost)
		a.h.Post(func() {
			if d.done == done && d.phase.Peek() == dictRecording {
				d.said.Set(a.polish(text, language))
			}
		})
	}
}

// heardFor is how long x sounds.
func heardFor(x []float32) time.Duration {
	return time.Duration(len(x)) * time.Second / engine.SampleRate
}

// stopRecording ends a recording for the library, and queues it.
func (a *App) stopRecording() {
	d := a.dict
	done := d.done
	a.setPhase(dictIdle)
	go func() {
		r := <-done
		log.Printf("recording stopped after %v", r.heard.Round(time.Second))
		a.h.Post(func() {
			if r.heard < minSpeech {
				dropTake(r.path)
				return
			}
			a.queue(newDocument(strings.TrimSuffix(filepath.Base(r.path), ".wav"), "", r.at))
			a.pump()
		})
	}()
}

// stopDictation ends the recording and types what was said into the
// program in front, unless the window is, or puts it in the library.
func (a *App) stopDictation() {
	d := a.dict
	a.soundBack()
	d.stop()
	a.cue(false)
	d.discard.Set(false)
	if d.keeping.Peek() {
		a.stopRecording()
		return
	}
	a.setPhase(dictTranscribing)
	done := d.done
	sp, live := a.speaker(a.dictationModel()), d.live
	typeOut := a.h.Focused == nil || !a.h.Focused()
	target := d.target
	o := a.pasteOptions()
	go func() {
		r := <-done
		heard := r.heard
		log.Printf("dictation stopped after %v", heard.Round(time.Second))
		var text, language string
		var err error
		// What is left to transcribe is the end of the recording.
		said, n, heardIn := live.Settled()
		rest := r.pcm[n:]
		if heard >= minSpeech {
			var progress func(float64)
			if heardFor(rest) >= showProgress {
				progress = func(p float64) {
					a.h.Post(func() {
						if d.done == done {
							d.progress.Set(p)
						}
					})
				}
				progress(0)
			}
			text, language, err = sp.transcribe(rest, heardIn, progress)
			text = transcript.Join(said, text)
		}
		a.h.Post(func() {
			if d.done != done {
				return
			}
			d.progress.Set(-1)
			a.setPhase(dictIdle)
			if err != nil {
				log.Printf("dictation: %v; the recording stays in %s", err, r.path)
				a.problem(locales.DictateFailed(errorText(err)))
				if r.path == "" {
					// The recording could not be saved: there is nothing to retry.
					a.notifyDictation(locales.DictateFailedTitle(), locales.DictateFailed(errorText(err)))
					return
				}
				a.remember(spoken{At: r.at, Audio: filepath.Base(r.path), Failed: true})
				a.notifyDictation(locales.DictateFailedTitle(), locales.DictateFailedBody())
				return
			}
			text = a.polish(text, language)
			if text == "" {
				a.heardNothing(r)
				return
			}
			s := spoken{Text: text, At: r.at}
			if r.path != "" {
				s.Audio = filepath.Base(r.path)
			}
			a.deliver(s, heardFor(rest), target, typeOut, o)
		})
	}()
}

// heardNothing ends a dictation with no text. A recording with sound in it
// stays, for the user to try again with another model or language.
func (a *App) heardNothing(r recording) {
	if r.heard < minSpeech {
		dropTake(r.path)
		return
	}
	a.problem(locales.DictateHeardNothing())
	if r.path == "" || quiet(r.pcm) {
		dropTake(r.path)
		return
	}
	a.remember(spoken{At: r.at, Audio: filepath.Base(r.path), Failed: true})
}

// quiet says no second of x has sound in it.
func quiet(x []float32) bool {
	for second := range slices.Chunk(x, engine.SampleRate) {
		if !transcript.Silent(second) {
			return false
		}
	}
	return true
}

// deliver keeps a dictation in the history, waited being the sound that was
// left to transcribe after the user stopped, and types its text into the window target, which was in front as it started,
// unless typeOut is false: the page shows it.
func (a *App) deliver(s spoken, waited time.Duration, target uint64, typeOut bool, o paste.Options) {
	a.remember(s)
	if !typeOut {
		return
	}
	// Text that took long may find another window in front, where it
	// would not belong.
	if target != 0 && a.h.Front != nil && a.h.Front() != target {
		a.unsent(s)
		return
	}
	if waited >= showProgress {
		a.notifyDictation(locales.DictateDone(), excerpt(s.Text, 120))
	}
	// A line break typed is Enter, which sends a message in many programs.
	text := strings.ReplaceAll(s.Text, "\n", " ")
	if a.settings.Peek().After == "space" {
		text += " "
	}
	o.Target = target
	go a.typeOut(s, text, o)
}

// unsent marks a dictation whose text found another window in front.
func (a *App) unsent(s spoken) {
	s.Unsent = true
	a.replace(s)
	a.notifyDictation(locales.DictateDone(), locales.DictateNotPasted())
}

// speaker transcribes speech with a model and the language the settings
// named when it was made.
type speaker struct {
	a                *App
	model            shared
	language, chosen string
	// other is set when the model is not the one for files, and may not
	// hear the language chosen for them.
	other bool
}

func (a *App) speaker(file string) speaker {
	return speaker{
		a:        a,
		model:    a.share(filepath.Join(a.modelsDir(), file)),
		language: a.language(),
		chosen:   a.settings.Peek().Language,
		other:    file != a.chosenModel(),
	}
}

// tell returns the language to tell the model, from any goroutine.
func (s speaker) tell() string {
	if !s.other {
		return s.language
	}
	info, err := engine.ReadInfo(s.a.o.Runtime, s.model.path)
	if err != nil {
		log.Print(err)
	}
	return chooseLanguage(info, s.chosen)
}

// transcribe returns what x says and the language it was told, from any
// goroutine. l is the language of what was said before x. progress, if not
// nil, hears how much is done.
func (s speaker) transcribe(x []float32, l engine.Language, progress func(float64)) (string, string, error) {
	language := s.tell()
	l.Tell(language)
	start := time.Now()
	text, err := transcript.Speech(context.Background(), s.model, x, &l, progress)
	log.Printf("dictated %v in %v", heardFor(x), time.Since(start).Round(time.Millisecond))
	return text, language, err
}

// cancelDictation discards the recording; one longer than discardAsk
// only on a second cancel.
func (a *App) cancelDictation() {
	d := a.dict
	if d.phase.Peek() != dictRecording {
		return
	}
	done := d.done
	if d.heard.Peek() >= discardAsk && !d.discard.Peek() {
		d.discard.Set(true)
		d.discardN++
		n := d.discardN
		time.AfterFunc(discardWait, func() {
			a.h.Post(func() {
				if d.discardN == n && d.done == done {
					d.discard.Set(false)
				}
			})
		})
		return
	}
	log.Printf("dictation discarded after %v", d.heard.Peek().Round(time.Second))
	a.soundBack()
	d.stop()
	go func() { dropTake((<-done).path) }()
	d.done = nil
	d.discard.Set(false)
	a.cue(false)
	a.setPhase(dictIdle)
}

// setPhase moves dictation on, and tells the pill and the tray.
func (a *App) setPhase(p dictPhase) {
	d := a.dict
	was := d.phase.Peek()
	d.phase.Set(p)
	a.recordingNow.Store(p == dictRecording)
	if (was == dictRecording) != (p == dictRecording) {
		if p == dictRecording {
			// A recording for the library can be of what the computer
			// plays, and is long: Escape stays the other apps'.
			if !d.keeping.Peek() {
				a.listenEscape()
				a.muteSound()
			}
		} else {
			a.escapeOff()
			a.soundBack()
		}
		if a.h.Dictating != nil {
			a.h.Dictating(p == dictRecording)
		}
	}
	a.syncPill()
}

// escapeOff gives Escape back to the other apps.
func (a *App) escapeOff() {
	if d := a.dict; d.escOff != nil {
		d.escOff()
		d.escOff = nil
	}
}

// listenEscape makes Escape cancel the recording, in any app, until it
// is longer than discardAsk.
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
	switch cmp.Or(set.Typing, defaultTyping()) {
	case "shift-insert":
		o.Method = paste.ShiftInsert
	case "keys":
		o.Method = paste.Type
	}
	return o
}

// defaultTyping is how text is typed unless the user chose: key by key,
// which leaves the clipboard alone. On macOS a program may read the key of
// such an event instead of its text, so the text is pasted there:
// https://developer.apple.com/forums/thread/706245
func defaultTyping() string {
	if runtime.GOOS == "darwin" {
		return "paste"
	}
	return "keys"
}

// remember puts a dictation into the history, which is newest first.
func (a *App) remember(s spoken) {
	h := slices.Clone(a.dict.results.Peek())
	i := slices.IndexFunc(h, func(x spoken) bool { return x.At.Before(s.At) })
	if i < 0 {
		i = len(h)
	}
	a.dict.results.Set(slices.Insert(h, i, s))
	a.expire(time.Now())
	a.saveHistory()
}

// replace puts s where the dictation said at the same time is.
func (a *App) replace(s spoken) {
	h := slices.Clone(a.dict.results.Peek())
	i := slices.IndexFunc(h, func(x spoken) bool { return x.At.Equal(s.At) })
	if i < 0 {
		return
	}
	h[i] = s
	a.dict.results.Set(h)
	a.saveHistory()
}

// retranscribed puts the text heard again in the dictation of at, which
// keeps its recording only if the user did not delete it meanwhile.
func (a *App) retranscribed(at time.Time, text string) {
	h := slices.Clone(a.dict.results.Peek())
	i := slices.IndexFunc(h, func(x spoken) bool { return x.At.Equal(at) })
	if i < 0 {
		return
	}
	h[i].Text, h[i].Failed = text, false
	a.dict.results.Set(h)
	a.saveHistory()
}

// expire removes the recordings older than keepAudio, and the failed
// dictations that had only them.
func (a *App) expire(now time.Time) {
	h := slices.Clone(a.dict.results.Peek())
	changed := false
	for i, s := range h {
		if s.Audio != "" && now.Sub(s.At) > keepAudio {
			dropTake(a.audioPath(s))
			h[i].Audio = ""
			changed = true
		}
	}
	if !changed {
		return
	}
	a.dict.results.Set(slices.DeleteFunc(h, func(s spoken) bool { return s.Failed && s.Audio == "" }))
	a.saveHistory()
}

// audioPath is where the recording of s is, "" if it has none.
func (a *App) audioPath(s spoken) string {
	if s.Audio == "" || a.o.Recordings == "" {
		return ""
	}
	return filepath.Join(a.o.Recordings, s.Audio)
}

// saveRecording copies the recording at path, made at, where the user
// chooses.
func (a *App) saveRecording(path string, at time.Time) {
	to := a.h.SaveFile(locales.DictateSave(), "Tapescript "+at.Format("2006-01-02 15-04")+".wav", locales.AudioWav(), []string{"wav"})
	if to == "" {
		return
	}
	c := ui.Current()
	go func() {
		if err := copyRecording(path, to); err != nil {
			log.Printf("save recording: %v", err)
			c.Post(func() { c.Toast(locales.DictateSaveFailed(explain(err))) })
		}
	}()
}

func copyRecording(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	// Saving over the recording itself would empty it before reading.
	if a, err := src.Stat(); err == nil {
		if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
			return nil
		}
	}
	dst, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}

func (a *App) forget(s spoken) {
	dropTake(a.audioPath(s))
	a.dict.results.Set(slices.DeleteFunc(slices.Clone(a.dict.results.Peek()), func(x spoken) bool { return x == s }))
	a.saveHistory()
}

// forgetAudio deletes the recording of s and keeps its text.
func (a *App) forgetAudio(s spoken) {
	dropTake(a.audioPath(s))
	s2 := s
	s2.Audio = ""
	a.replace(s2)
}

func (a *App) clearHistory() {
	for _, s := range a.dict.results.Peek() {
		dropTake(a.audioPath(s))
	}
	a.dict.results.Set(nil)
	a.saveHistory()
}

// retryDictation transcribes again the recording of a dictation that
// failed.
func (a *App) retryDictation(s spoken) {
	d := a.dict
	path := a.audioPath(s)
	if path == "" || !d.retrying.Peek().IsZero() {
		return
	}
	if a.dictationModel() == "" {
		a.problem(locales.DictateNoModel())
		return
	}
	d.err.Set("")
	d.retrying.Set(s.At)
	sp := a.speaker(a.dictationModel())
	go func() {
		x, _, err := readTake(path)
		var text, language string
		if err == nil {
			text, language, err = sp.transcribe(x, engine.Language{}, nil)
		}
		a.h.Post(func() {
			d.retrying.Set(time.Time{})
			if err != nil {
				log.Printf("recording %s: %v", path, err)
				a.problem(locales.DictateFailed(errorText(err)))
				return
			}
			if text = a.polish(text, language); text == "" {
				a.problem(locales.DictateHeardNothing())
				return
			}
			a.retranscribed(s.At, text)
		})
	}()
}

// notifyDictation tells about a dictation with a notification, unless
// the window shows it.
func (a *App) notifyDictation(title, body string) {
	if !a.front && a.h.Notify != nil {
		a.h.Notify(NoticeDictation, title, body)
	}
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

// typeOut types text, the dictation s as it is typed.
func (a *App) typeOut(s spoken, text string, o paste.Options) {
	err := a.h.Paste(text, o)
	if err == nil {
		return
	}
	log.Printf("paste: %v", err)
	a.h.Post(func() {
		switch {
		case errors.Is(err, paste.ErrMoved):
			a.unsent(s)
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

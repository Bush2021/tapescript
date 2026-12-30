// Package app is the window that holds the user's transcripts.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	kitset "github.com/Bush2021/mygo-kit/settings"
	"io"
	"io/fs"
	"iter"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/download"
	"tapescript/internal/engine"
	"tapescript/internal/hanzi"
	"tapescript/internal/media"
	"tapescript/internal/mic"
	"tapescript/internal/paste"
	"tapescript/internal/textfix"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

// Host is what the app asks of the system.
type Host struct {
	// Post runs fn on the main thread, from any goroutine.
	Post func(fn func())
	// SetLanguage shows the app in the language of a tag, "" for the
	// system's.
	SetLanguage func(tag string)
	Language    string
	// SetTheme shows a theme: "", "light" or "dark".
	SetTheme func(name string)
	// PickFiles asks for files to add, PickFolder for a folder; both
	// return nothing when the user cancels.
	PickFiles  func(title, filter string, extensions []string) []string
	PickFolder func(title, start string) string
	// SaveFile asks where to save a file, offering name; it returns ""
	// when the user cancels.
	SaveFile func(title, name, filter string, extensions []string) string
	OpenPath func(path string)
	ShowItem func(path string)
	// Trash moves a file to the trash.
	Trash func(path string) error
	// KeepAwake keeps the computer from sleeping until release.
	KeepAwake func() (release func())
	// Quit quits the app.
	Quit func()
	// Show brings the window forward, opening it if it is closed.
	Show func()
	// OpenAtLogin says whether the app starts at login, and
	// SetOpenAtLogin changes it.
	OpenAtLogin    func() bool
	SetOpenAtLogin func(on bool) error
	// SendTo says whether Explorer's Send to menu has the app, and
	// SetSendTo adds or removes it: both nil where there is no such menu.
	SendTo    func() bool
	SetSendTo func(on bool) error

	// Record yields what the microphone of the name hears, the default
	// one's for "", until ctx ends.
	Record func(ctx context.Context, name string) iter.Seq2[mic.Chunk, error]
	// Microphones names the microphones there are.
	Microphones func() []string
	// Paste types text into the program in front.
	Paste func(text string, o paste.Options) error
	// Shortcut calls fn on the main thread whenever accelerator is
	// pressed, in any program, until off is called.
	Shortcut func(accelerator string, fn func()) (off func(), err error)
	// Languages are those of the user's system, the one they prefer first,
	// as "zh-Hans-CN".
	Languages []string
	// Held returns what reports whether the key of an accelerator is
	// held down, or nil where it cannot tell.
	Held func(accelerator string) func() bool
	// Focused reports whether the window has the keyboard.
	Focused func() bool
	// ShowPill shows or hides the pill that shows dictation outside the
	// window.
	ShowPill func(show bool)
	// MicAllowed and KeysAllowed say whether the system lets the app use
	// the microphone, and press keys for the user. KeysAllowed is nil
	// where the system lets every app press keys.
	MicAllowed, KeysAllowed func() bool
	// AllowMic and AllowKeys ask the system for them, with its prompt or
	// in its settings, and run done on the main thread once the user has
	// answered or left.
	AllowMic, AllowKeys func(done func())
	// Mute silences the computer's sound, and returns what brings it
	// back.
	Mute func() (restore func(), err error)
	// Updates shows, beside the version, the check for a newer one and
	// the restart into it.
	Updates func()
	// Cue plays the sound of dictation starting, or of it ending.
	Cue func(start bool)
	// Dictating tells the tray whether dictation is recording.
	Dictating func(on bool)
	// Notify shows a system notification of an ID, NoticeFiles or
	// NoticeDictation, which brings the window forward when clicked:
	// then NoticeClicked hears the ID.
	Notify func(id, title, body string)
	// Front tells the window in front, which has the keyboard.
	Front func() uint64
	// Traditional says the user reads Chinese in Traditional characters,
	// as their languages tell.
	Traditional bool
}

// Settings are the user's choices, kept in a file between runs.
type Settings struct {
	Theme    string `json:"theme,omitempty"`
	Model    string `json:"model,omitempty"`
	Language string `json:"language,omitempty"`
	// AutoSave writes the files of Formats, none for SRT and TXT, beside
	// each file once it is transcribed.
	AutoSave bool                `json:"autoSave,omitempty"`
	Formats  []transcript.Format `json:"formats,omitempty"`
	// ShortCues makes the subtitles of AutoSave of one short line.
	ShortCues bool `json:"shortCues,omitempty"`
	// Models is the models folder the user chose, "" for the app's.
	Models string `json:"models,omitempty"`
	// Shortcut starts and stops dictation, "" for the default one unless
	// NoShortcut.
	Shortcut   string `json:"shortcut,omitempty"`
	NoShortcut bool   `json:"noShortcut,omitempty"`
	// KeepText leaves dictated text on the clipboard.
	KeepText bool `json:"keepText,omitempty"`
	NoSounds bool `json:"noSounds,omitempty"`
	// Mute silences the computer's sound while dictation records.
	Mute bool `json:"mute,omitempty"`
	// RemoveFillers takes "um" and "嗯" out of dictated text.
	RemoveFillers bool `json:"removeFillers,omitempty"`
	// Replacements change what dictation types.
	Replacements []textfix.Replacement `json:"replacements,omitempty"`
	// After is what dictation presses after the text: "", "space" or
	// "enter".
	After string `json:"after,omitempty"`
	// Typing is how dictation types: "keys" types each character,
	// "paste" pastes, "shift-insert" pastes with Shift+Insert, and "" is
	// defaultTyping.
	Typing string `json:"typing,omitempty"`
	// Chinese is how Chinese is written: "simplified", "traditional", or
	// "" for the way the user's languages write it.
	Chinese string `json:"chinese,omitempty"`
	// Microphone is the name of the microphone dictation hears, "" for
	// the system's default.
	Microphone string `json:"microphone,omitempty"`
	// DictateModel is the model file dictation uses, "" for Model.
	DictateModel string `json:"dictateModel,omitempty"`
	// Device is the key of the device models run on, "" for the best.
	Device string `json:"device,omitempty"`
	// Guided is set once the user has been through the guide of the first
	// run, and Speaks holds the languages chosen there. Its key is that of
	// the note which the first run showed before the guide.
	Guided bool     `json:"trayTold,omitempty"`
	Speaks []string `json:"speaks,omitempty"`
	// Pill is where the user moved the pill, nil for the bottom of the
	// screen.
	Pill *Point `json:"pill,omitempty"`
}

// Point is a place on the screen.
type Point struct{ X, Y int }

// PillPosition is where the user last moved the pill, if they did.
func (a *App) PillPosition() (Point, bool) {
	p := a.settings.Peek().Pill
	if p == nil {
		return Point{}, false
	}
	return *p, true
}

// PillMoved keeps where the user moved the pill.
func (a *App) PillMoved(p Point) {
	a.setSettings(func(set *Settings) { set.Pill = &p })
}

func (s Settings) formats() []transcript.Format {
	if len(s.Formats) == 0 {
		return []transcript.Format{transcript.SRT, transcript.TXT}
	}
	return s.Formats
}

// Options says where the app's files are.
type Options struct {
	Runtime  string // transcribe.cpp's library
	Models   string // the models folder, unless the settings name one
	Settings string // the settings file
	// Queue is the file that keeps the files waiting across runs, and
	// History the one that keeps what was dictated.
	Queue   string
	History string
	// Library is the folder of the transcripts, and of the sound of those
	// recorded here.
	Library string
	// Recordings is the folder that keeps dictation's sound until its
	// text is in the history.
	Recordings string
	Licenses   string // the licenses of what the app is built with
	Version    string
	Client     *http.Client
	// AtLogin says the app was started at login, when the settings file
	// is waited for longer.
	AtLogin bool
	// Portable says the app keeps its files beside itself; Logs is the
	// folder of its log.
	Portable bool
	Logs     string
}

type status int

const (
	queued status = iota
	running
	failed
	canceled
)

// job is a document in the queue. Its signals change on the main thread.
type job struct {
	id       int
	doc      *document
	status   *ui.Signal[status]
	progress *ui.Signal[float64]
	err      *ui.Signal[string]
	cancel   context.CancelFunc
	started  time.Time
}

func newJob(id int, d *document) *job {
	return &job{
		id:       id,
		doc:      d,
		status:   ui.NewSignal(queued),
		progress: ui.NewSignal(0.0),
		err:      ui.NewSignal(""),
	}
}

// fetch is the download of an offer.
type fetch struct {
	active   *ui.Signal[bool]
	progress *ui.Signal[float64]
	err      *ui.Signal[string]
	cancel   context.CancelFunc
	// again is what is wanted next, asked for before the download ended:
	// the same after canceling it, or TinyASR with other packs.
	again *offer
}

// App is the state of the window.
type App struct {
	h Host
	o Options

	settings *ui.Signal[Settings]
	store    *kitset.Store[Settings]
	models   *ui.Signal[[]Model]
	info     *ui.Signal[engine.Info]
	jobs     *ui.Signal[[]*job]
	// docs are the library's, newest first, those in the queue among
	// them; opened is the one whose page shows.
	docs   *ui.Signal[[]*document]
	opened *ui.Signal[*document]
	// query is what the library is searched for.
	query *ui.Signal[string]
	// unread counts the documents that could not be read.
	unread *ui.Signal[int]
	// asked is the document that askingDelete or askingAgain is about:
	// whether to delete it, and whether to transcribe it again.
	asked                     *ui.Signal[*document]
	askingDelete, askingAgain *ui.Signal[bool]
	// naming is the document the window asks a name for, nil for none.
	naming *ui.Signal[*document]
	// askedSaid is the dictation that askingForget is about.
	askedSaid    *ui.Signal[spoken]
	askingForget *ui.Signal[bool]
	// askingClear is true while the window asks whether to delete every
	// dictation.
	askingClear *ui.Signal[bool]
	page        *ui.Signal[string]
	// guide is the step shown of the first run.
	guide   *ui.Signal[guideStep]
	fetches map[string]*fetch
	// fetching holds a value while files of TinyASR download, some of
	// which its offers share.
	fetching chan struct{}
	// packing is true while the window shows TinyASR's language packs.
	packing *ui.Signal[bool]
	sendTo  *ui.Signal[bool]
	login   *ui.Signal[bool]
	access  *ui.Signal[access]
	// asking is true while the window asks whether to quit mid-job,
	// askingDictation mid-dictation.
	asking, askingDictation *ui.Signal[bool]
	// front is true while the window is in front.
	front   bool
	nextID  int
	release func()
	leaving bool
	// closed is set once the app is closing, and its jobs end only
	// because of it.
	closed bool
	// finished and failures count the files of the run of the queue,
	// for the notification at its end.
	finished, failures int

	dict *dictation

	// written is the source of the files AutoSave wrote in this run, by
	// their path without extension; saving waits for those being written.
	written map[string]string
	saving  sync.WaitGroup

	// mics are the microphones there are, as last listed.
	mics *ui.Signal[[]string]
	// devices are what models can run on, once listed.
	devices *ui.Signal[[]engine.Device]
	listing bool

	// The models loaded, which file jobs and dictation share, by path,
	// and the timer that frees them when idle.
	mu     sync.Mutex
	loaded map[string]*loadedModel
	idle   *time.Timer
	// recordingNow keeps the models loaded while dictation records, for
	// the transcription that follows.
	recordingNow atomic.Bool
}

// access is what the system lets the app do.
type access struct{ mic, keys bool }

const (
	pageLibrary  = "library"
	pageSettings = "settings"
)

// New returns the app, with the settings read from o.Settings.
func New(h Host, o Options) *App {
	store, set, err := kitset.Open(o.Settings, Settings{}, kitset.Wait(o.AtLogin))
	if err != nil {
		log.Print(err)
	}
	a := &App{
		h:        h,
		o:        o,
		store:    store,
		settings: ui.NewSignalFunc(set, func(x, y Settings) bool { return reflect.DeepEqual(x, y) }),
		models:   ui.NewSignalFunc[[]Model](nil, slices.Equal),
		info:     ui.NewSignalFunc(engine.Info{}, func(x, y engine.Info) bool { return x.Detects == y.Detects && slices.Equal(x.Languages, y.Languages) }),
		jobs:     ui.NewSignalFunc[[]*job](nil, slices.Equal),
		docs:     ui.NewSignalFunc[[]*document](nil, slices.Equal),
		opened:   ui.NewSignal[*document](nil),
		query:    ui.NewSignal(""),
		unread:   ui.NewSignal(0),
		asked:    ui.NewSignal[*document](nil),
		naming:   ui.NewSignal[*document](nil),

		askingDelete: ui.NewSignal(false),
		askingAgain:  ui.NewSignal(false),
		askingClear:  ui.NewSignal(false),
		askedSaid:    ui.NewSignal(spoken{}),
		askingForget: ui.NewSignal(false),
		page:         ui.NewSignal(pageLibrary),
		guide:        ui.NewSignal(guideDone),
		fetches:      map[string]*fetch{},
		fetching:     make(chan struct{}, 1),
		packing:      ui.NewSignal(false),
		sendTo:       ui.NewSignal(h.SendTo != nil && h.SendTo()),
		login:        ui.NewSignal(false),
		access:       ui.NewSignal(access{}),
		asking:       ui.NewSignal(false),

		askingDictation: ui.NewSignal(false),
		dict:            newDictation(),
		devices:         ui.NewSignalFunc[[]engine.Device](nil, slices.Equal),
		mics:            ui.NewSignalFunc[[]string](nil, slices.Equal),
	}
	// Settings that can't be read are not those of a first run.
	if err == nil && !set.Guided {
		a.guide.Set(guideLanguages)
	}
	a.loadHistory()
	a.checkAccess()
	for _, o := range append(append([]offer{{Name: tinyDir}}, offers...), packOffers...) {
		a.fetches[o.Name] = &fetch{active: ui.NewSignal(false), progress: ui.NewSignal(0.0), err: ui.NewSignal("")}
	}
	if a.sendTo.Peek() {
		// Point the shortcut at this executable, wherever it is now.
		if err := h.SetSendTo(true); err != nil {
			log.Printf("send to: %v", err)
		}
	}
	if h.OpenAtLogin != nil {
		a.login.Set(h.OpenAtLogin())
	}
	a.listen()
	return a
}

func (a *App) setSendTo(on bool) {
	if err := a.h.SetSendTo(on); err != nil {
		log.Printf("send to: %v", err)
	}
	a.sendTo.Set(a.h.SendTo())
}

// Open queues the files and folders a command line names, as the Send to
// menu passes them; relative paths are from dir.
func (a *App) Open(args []string, dir string) {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("models", "", "")
	fs.String("runtime", "", "")
	toggle := fs.Bool("toggle", false, "")
	if fs.Parse(args) != nil {
		return
	}
	if *toggle {
		a.ToggleDictation()
		return
	}
	var paths []string
	for _, p := range fs.Args() {
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		paths = append(paths, p)
	}
	if len(paths) > 0 {
		a.endGuide()
		a.showLibrary()
		a.add(paths)
	}
}

// showLibrary shows the list of the library.
func (a *App) showLibrary() {
	a.opened.Set(nil)
	a.page.Set(pageLibrary)
}

// Resume lists the library, queues again the files that were waiting when
// the app last quit, and transcribes the recordings it left.
func (a *App) Resume() {
	a.expire(time.Now())
	a.recoverTakes()
	if a.o.Library != "" {
		// Listed now, before a new recording is there too.
		recordings := filesIn(a.o.Library, ".wav")
		go func() {
			found, unread := readLibrary(a.o.Library)
			a.h.Post(func() { a.loadLibrary(found, unread, recordings) })
		}()
	}
	if a.o.Queue == "" {
		return
	}
	b, err := os.ReadFile(a.o.Queue)
	if err != nil {
		return
	}
	var paths []string
	if err := json.Unmarshal(b, &paths); err != nil {
		log.Printf("queue: %v", err)
		return
	}
	a.add(paths)
}

// saveQueue keeps the files waiting or being transcribed, for Resume.
func (a *App) saveQueue() {
	if a.o.Queue == "" || a.closed {
		return
	}
	paths := []string{}
	for _, j := range a.jobs.Peek() {
		// A recording is found again in the library folder, and a
		// document transcribed again has its lines.
		if s := j.status.Peek(); (s == queued || s == running) && j.doc.source != "" && !j.doc.kept {
			paths = append(paths, j.doc.source)
		}
	}
	if len(paths) == 0 {
		if err := os.Remove(a.o.Queue); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("queue: %v", err)
		}
		return
	}
	b, _ := json.Marshal(paths)
	if err := writeFile(a.o.Queue, b); err != nil {
		log.Printf("queue: %v", err)
	}
}

// writeFile replaces the file at path with b whole, or leaves it as it
// was.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RequestQuit quits, unless dictation or a job runs or waits: then the
// window asks first.
func (a *App) RequestQuit() {
	ask := a.asking
	switch {
	case a.leaving:
		a.quit()
		return
	case a.dict.phase.Peek() != dictIdle:
		ask = a.askingDictation
	case ui.Untrack(a.busy):
	default:
		a.quit()
		return
	}
	if a.h.Show != nil {
		a.h.Show()
	}
	ask.Set(true)
}

// The notifications Host.Notify shows.
const (
	NoticeFiles     = "finished"
	NoticeDictation = "dictation"
)

// NoticeClicked shows what the notification of the ID told about.
func (a *App) NoticeClicked(id string) {
	if id == NoticeDictation {
		a.showLibrary()
	}
}

// WindowClosed is told that the window has closed; the app runs on.
func (a *App) WindowClosed() {
	a.front = false
	a.syncPill()
}

// checkAccess reads again what the system lets the app do.
func (a *App) checkAccess() {
	a.access.Set(access{
		mic:  a.h.MicAllowed == nil || a.h.MicAllowed(),
		keys: a.h.KeysAllowed == nil || a.h.KeysAllowed(),
	})
}

func (a *App) setLogin(on bool) {
	if a.h.SetOpenAtLogin == nil {
		return
	}
	if err := a.h.SetOpenAtLogin(on); err != nil {
		log.Printf("open at login: %v", err)
	}
	a.login.Set(a.h.OpenAtLogin())
}

func (a *App) quit() {
	a.leaving = true
	a.h.Quit()
}

// download fetches an offer into the models folder.
func (a *App) download(o offer) {
	f := a.fetches[o.Name]
	if f.active.Peek() {
		f.again = &o
		return
	}
	f.again = nil
	if strings.HasPrefix(o.Name, tinyDir+"/") {
		// What failed before is being put right.
		a.fetches[tinyDir].err.Set("")
	}
	dir := a.modelsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.err.Set(explain(err))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.active.Set(true)
	f.progress.Set(0)
	f.err.Set("")
	go func() {
		last := 0.0
		err := a.fetchFiles(ctx, o, dir, func(p float64) {
			// Post at most every 0.1%: a megabyte read is a progress.
			if p-last >= 0.001 || p == 1 {
				last = p
				a.h.Post(func() { f.progress.Set(p) })
			}
		})
		a.h.Post(func() {
			f.active.Set(false)
			f.cancel = nil
			switch {
			case ctx.Err() == nil && errors.Is(err, download.ErrCorrupt):
				f.err.Set(locales.ModelCorrupt())
			case ctx.Err() == nil && err != nil:
				log.Printf("download %s: %v", o.Name, err)
				f.err.Set(explain(err))
			case f.again != nil && len(f.again.missing(dir)) > 0:
				a.download(*f.again)
			}
			a.refreshModels()
		})
	}()
}

// missing returns the files of the offer, and those it shares, that the
// models folder dir lacks.
func (o offer) missing(dir string) []part {
	var out []part
	for _, f := range slices.Concat(o.Shared, o.Files) {
		if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Name))); err != nil || st.Size() != f.Size {
			out = append(out, f)
		}
	}
	return out
}

// fetchFiles downloads the files of an offer that dir lacks, calling
// progress with the share done of them all.
func (a *App) fetchFiles(ctx context.Context, o offer, dir string, progress func(float64)) error {
	if strings.HasPrefix(o.Files[0].Name, tinyDir+"/") {
		if err := os.MkdirAll(filepath.Join(dir, tinyDir), 0o755); err != nil {
			return err
		}
		select {
		case a.fetching <- struct{}{}:
			defer func() { <-a.fetching }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	files := o.missing(dir)
	var total, done int64
	for _, f := range files {
		total += f.Size
	}
	for _, f := range files {
		err := download.Fetch(ctx, a.o.Client, f.File, filepath.Join(dir, filepath.FromSlash(f.Name)), func(p float64) {
			progress((float64(done) + p*float64(f.Size)) / float64(total))
		})
		if err != nil {
			return err
		}
		done += f.Size
	}
	return nil
}

func (a *App) cancelDownload(o offer) {
	if f := a.fetches[o.Name]; f.cancel != nil {
		f.again = nil
		f.cancel()
	}
}

// deleteModel removes a model file, freeing it first if it is loaded.
func (a *App) deleteModel(file string) {
	path := filepath.Join(a.modelsDir(), file)
	a.unload(path)
	a.removeFile(path)
	a.refreshModels()
}

// removeFile removes a downloaded file, and what an unfinished download of
// it left.
func (a *App) removeFile(path string) {
	if err := os.Remove(path); err != nil {
		log.Print(err)
	}
	os.Remove(path + ".part")
}

// Theme is the theme the user chose.
func (a *App) Theme() string { return a.settings.Peek().Theme }

func (a *App) modelsDir() string {
	if d := a.settings.Peek().Models; d != "" {
		return d
	}
	return a.o.Models
}

// setSettings changes the settings and saves them.
func (a *App) setSettings(change func(*Settings)) {
	set := a.settings.Peek()
	change(&set)
	a.settings.Set(set)
	if err := a.store.Save(set); err != nil {
		log.Printf("settings: %v", err)
	}
}

// chosenModel is the file of the model the next job uses, "" for none.
func (a *App) chosenModel() string {
	return pickModel(a.models.Get(), a.settings.Get().Model)
}

// refreshModels lists the models folder again, and reads what the
// chosen model hears.
func (a *App) refreshModels() {
	a.models.Set(listModels(a.modelsDir()))
	a.readInfo()
	if len(a.models.Peek()) > 0 && a.dict.err.Peek() == locales.DictateNoModel() {
		a.dict.err.Set("")
	}
	// Files added before there was a model start once there is one.
	a.pump()
}

func (a *App) readInfo() {
	file := pickModel(a.models.Peek(), a.settings.Peek().Model)
	if file == "" {
		a.info.Set(engine.Info{})
		return
	}
	path := filepath.Join(a.modelsDir(), file)
	go func() {
		info, err := engine.ReadInfo(a.o.Runtime, path)
		if err != nil {
			log.Print(err)
		}
		a.h.Post(func() {
			if pickModel(a.models.Peek(), a.settings.Peek().Model) == file {
				a.info.Set(info)
			}
		})
	}()
}

// language is the language the next job is told, "" for the model to
// tell: the one chosen, if the model hears it.
func (a *App) language() string {
	return chooseLanguage(a.info.Get(), a.settings.Get().Language)
}

// chooseLanguage is the language to tell a model of info when the user
// chose lang.
func chooseLanguage(info engine.Info, lang string) string {
	if slices.Contains(info.Languages, lang) {
		return lang
	}
	if info.Detects || len(info.Languages) == 0 {
		return ""
	}
	return info.Languages[0]
}

// traditional says Chinese is written in Traditional characters.
func (a *App) traditional() bool {
	switch a.settings.Peek().Chinese {
	case "traditional":
		return true
	case "simplified":
		return false
	}
	return a.h.Traditional
}

// script returns what writes the Chinese of a transcript in language
// ("" when the model tells) in the characters the user reads, and
// leaves other languages as they are.
func (a *App) script(language string) func(string) string {
	if language != "" && language != "zh" && language != "yue" {
		return nil
	}
	convert := hanzi.Simplified
	if a.traditional() {
		convert = hanzi.Traditional
	}
	return func(s string) string {
		// Japanese has kanji too, which are not to change.
		if language == "" && strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) {
			return s
		}
		return convert(s)
	}
}

// polish makes dictated text what the user asked for.
func (a *App) polish(text, language string) string {
	set := a.settings.Peek()
	if f := a.script(language); f != nil {
		text = f(text)
	}
	if set.RemoveFillers {
		text = textfix.RemoveFillers(text)
	}
	return textfix.Replace(text, set.Replacements)
}

// dictationModel is the file of the model dictation uses, "" for none.
func (a *App) dictationModel() string {
	models, set := listModels(a.modelsDir()), a.settings.Peek()
	if slices.ContainsFunc(models, func(m Model) bool { return m.File == set.DictateModel }) {
		return set.DictateModel
	}
	return pickModel(models, set.Model)
}

// dictationModelLabel is what the app calls the model dictation uses,
// "" for none.
func (a *App) dictationModelLabel() string { return a.labelOf(a.dictationModel()) }

// modelLabel is what the app calls the model files use, "" for none.
func (a *App) modelLabel() string { return a.labelOf(ui.Untrack(a.chosenModel)) }

func (a *App) labelOf(file string) string {
	for _, m := range listModels(a.modelsDir()) {
		if m.File == file {
			return m.Label
		}
	}
	return ""
}

// listDevices lists what models can run on, once.
func (a *App) listDevices() {
	if a.listing {
		return
	}
	a.listing = true
	go func() {
		ds, err := engine.Devices(a.o.Runtime)
		if err != nil {
			log.Print(err)
		}
		a.h.Post(func() { a.devices.Set(ds) })
	}()
}

// listMics lists the microphones again.
func (a *App) listMics() {
	if a.h.Microphones == nil {
		return
	}
	go func() {
		names := a.h.Microphones()
		a.h.Post(func() { a.mics.Set(names) })
	}()
}

// setDevice makes models run on the device of key, "" for the best.
func (a *App) setDevice(key string) {
	a.setSettings(func(set *Settings) { set.Device = key })
	a.unload("")
}

// add queues the files at paths, and the audio and video in the folders
// among them. A file already waiting or being transcribed is not added
// again.
func (a *App) add(paths []string) {
	var files []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && media.Supported(path) {
				files = append(files, path)
			}
			return nil
		})
	}
	now := time.Now()
	for _, f := range files {
		if slices.ContainsFunc(a.jobs.Peek(), func(j *job) bool {
			s := j.status.Peek()
			return strings.EqualFold(j.doc.source, f) && (s == queued || s == running)
		}) {
			continue
		}
		a.queue(newDocument(a.newID(now), f, now))
	}
	a.pump()
	a.saveQueue()
}

// pump starts the first job waiting when none is running and there is a
// model to run it.
func (a *App) pump() {
	jobs := a.jobs.Peek()
	if slices.ContainsFunc(jobs, func(j *job) bool { return j.status.Peek() == running }) {
		return
	}
	i := slices.IndexFunc(jobs, func(j *job) bool { return j.status.Peek() == queued })
	if i < 0 {
		if a.release != nil {
			a.release()
			a.release = nil
		}
		a.notifyFinished()
		return
	}
	if pickModel(listModels(a.modelsDir()), a.settings.Peek().Model) == "" {
		// Subtitles to convert need no model.
		i = slices.IndexFunc(jobs, func(j *job) bool { return j.status.Peek() == queued && transcript.IsSubtitles(j.doc.source) })
		if i < 0 {
			return
		}
	}
	a.start(jobs[i])
}

// notifyFinished tells the user the files are transcribed, unless the
// window is in front to show it.
func (a *App) notifyFinished() {
	n, failures := a.finished, a.failures
	a.finished, a.failures = 0, 0
	if n == 0 || a.front || a.h.Notify == nil {
		return
	}
	body := locales.NotifyDone(n)
	if failures > 0 {
		body = locales.NotifyFailed(n-failures, failures)
	}
	a.h.Notify(NoticeFiles, locales.NotifyTitle(), body)
}

func (a *App) start(j *job) {
	file := pickModel(listModels(a.modelsDir()), a.settings.Peek().Model)
	d := j.doc
	opts := transcript.Options{Language: a.language()}
	opts.Text = a.script(opts.Language)
	if !d.kept {
		opts.Heard = func(cs []transcript.Cue) {
			a.h.Post(func() {
				if d.job.Peek() == j {
					d.hear(cs)
				}
			})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	j.started = time.Now()
	j.status.Set(running)
	j.progress.Set(0)
	j.err.Set("")
	if a.release == nil && a.h.KeepAwake != nil {
		a.release = a.h.KeepAwake()
	}
	path := ""
	if file != "" {
		path = filepath.Join(a.modelsDir(), file)
	}
	source := d.source
	if source == "" {
		source = a.sound(d)
	}
	go func() {
		cs, err := a.run(ctx, source, path, opts, func(p float64) {
			a.h.Post(func() { j.progress.Set(p) })
		})
		a.h.Post(func() { a.finish(j, ctx, cs, err) })
	}()
}

// discard moves a file an output replaces to the trash. Where there is
// none, as on a network drive, the output replaces it as before.
func (a *App) discard(path string) {
	if a.h.Trash == nil {
		return
	}
	if err := a.h.Trash(path); err != nil {
		log.Printf("replacing %s: %v", filepath.Base(path), err)
	}
}

var (
	errNoModel = errors.New("no model")
	errKeep    = errors.New("saving into the library")
	errNothing = errors.New("no speech")
)

func (a *App) run(ctx context.Context, file, model string, opts transcript.Options, progress func(float64)) ([]transcript.Cue, error) {
	if transcript.IsSubtitles(file) {
		return transcript.ReadSubtitles(file)
	}
	if model == "" {
		return nil, errNoModel
	}
	start := time.Now()
	cs, err := transcript.File(ctx, a.share(model), file, opts, progress)
	if err == nil {
		log.Printf("transcribed %s in %v", filepath.Base(file), time.Since(start).Round(time.Second))
	}
	return cs, err
}

// shared is a model file as a loaded model, which file jobs and dictation
// take in turns, a chunk at a time, so that dictating does not wait for
// a long file. device is the key of the device to load it on.
type shared struct {
	a      *App
	path   string
	device string
}

// share returns the model file as the loaded model, on the device the
// settings name.
func (a *App) share(path string) shared {
	return shared{a, path, a.settings.Peek().Device}
}

// loadedModel is a model in memory, and when it last ran.
type loadedModel struct {
	m    engine.Model
	used time.Time
}

const (
	// keptModels is how many models stay loaded: one for files and one
	// for dictation.
	keptModels = 2
	// idleUnload frees a model this long after it last ran.
	idleUnload = 10 * time.Minute
)

func (s shared) Transcribe(ctx context.Context, pcm []float32, l *engine.Language) (engine.Result, error) {
	s.a.mu.Lock()
	defer s.a.mu.Unlock()
	// Another run may have held the model past the time this one is for.
	if err := ctx.Err(); err != nil {
		return engine.Result{}, err
	}
	lm, err := s.load()
	if err != nil {
		return engine.Result{}, err
	}
	defer s.a.used(lm)
	return lm.m.Transcribe(ctx, pcm, l)
}

// warm loads the model ahead of the first chunk.
func (s shared) warm() {
	s.a.mu.Lock()
	defer s.a.mu.Unlock()
	lm, err := s.load()
	if err != nil {
		log.Print(err)
		return
	}
	s.a.used(lm)
}

// load returns the model loaded, loading it if it is not, in place of
// the one that ran longest ago when as many as keptModels are; the
// caller holds a.mu.
func (s shared) load() (*loadedModel, error) {
	a := s.a
	if lm := a.loaded[s.path]; lm != nil {
		return lm, nil
	}
	if len(a.loaded) >= keptModels {
		var oldest string
		for p, lm := range a.loaded {
			if oldest == "" || lm.used.Before(a.loaded[oldest].used) {
				oldest = p
			}
		}
		a.loaded[oldest].m.Close()
		delete(a.loaded, oldest)
	}
	m, err := engine.Open(a.o.Runtime, s.path, s.device)
	if err != nil {
		return nil, err
	}
	log.Printf("model %s on %s", filepath.Base(s.path), m.Backend())
	lm := &loadedModel{m: m, used: time.Now()}
	if a.loaded == nil {
		a.loaded = map[string]*loadedModel{}
	}
	a.loaded[s.path] = lm
	return lm, nil
}

// used marks lm as having run now, and frees it idleUnload later unless
// it runs again; the caller holds a.mu.
func (a *App) used(lm *loadedModel) {
	lm.used = time.Now()
	if a.idle == nil {
		a.idle = time.AfterFunc(idleUnload, a.unloadIdle)
	} else {
		a.idle.Reset(idleUnload)
	}
}

// unloadIdle frees the models that have not run for idleUnload.
func (a *App) unloadIdle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.recordingNow.Load() {
		a.idle.Reset(idleUnload)
		return
	}
	for p, lm := range a.loaded {
		if time.Since(lm.used) >= idleUnload {
			log.Printf("model %s freed after %v idle", filepath.Base(p), idleUnload)
			lm.m.Close()
			delete(a.loaded, p)
		}
	}
	for _, lm := range a.loaded {
		a.idle.Reset(max(time.Second, idleUnload-time.Since(lm.used)))
		break
	}
}

// unload frees the models loaded, or the one at path if path is not "".
func (a *App) unload(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for p, lm := range a.loaded {
		if path == "" || p == path {
			lm.m.Close()
			delete(a.loaded, p)
		}
	}
}

// finish ends a job that heard cs, or failed.
func (a *App) finish(j *job, ctx context.Context, cs []transcript.Cue, err error) {
	j.cancel = nil
	d := j.doc
	if err == nil && d.whole && len(cs) == 0 && len(d.lines.Peek()) > 0 {
		// The text there is stays.
		err = errNothing
	}
	if ctx.Err() == nil && err == nil {
		d.whole = true
		was, edited := d.lines.Peek(), d.edited
		d.hear(cs)
		d.edited = false
		if n := len(cs); d.length.Peek() == 0 && n > 0 {
			d.length.Set(cs[n-1].End)
		}
		if err = a.keep(d); err != nil {
			// The lines stay on the page, and the job in the queue to try
			// again.
			err = fmt.Errorf("%w: %w", errKeep, err)
			if edited {
				d.lines.Set(was)
				d.edited = true
			}
		}
	}
	switch {
	case ctx.Err() != nil:
		j.status.Set(canceled)
	case err != nil:
		log.Printf("%s: %v", filepath.Base(d.source), err)
		j.err.Set(errorText(err))
		j.status.Set(failed)
		a.finished++
		a.failures++
	default:
		a.unqueue(j)
		a.autoSave(d)
		a.finished++
	}
	a.pump()
	a.saveQueue()
}

// autoSave writes the files the settings ask for beside the file d was
// made from.
func (a *App) autoSave(d *document) {
	set := a.settings.Peek()
	d.problem.Set("")
	if !set.AutoSave || d.source == "" {
		return
	}
	var subs, rest []transcript.Format
	for _, f := range set.formats() {
		if set.ShortCues && (f == transcript.SRT || f == transcript.VTT) {
			subs = append(subs, f)
		} else {
			rest = append(rest, f)
		}
	}
	cs, source := d.lines.Peek(), d.source
	base := strings.TrimSuffix(source, filepath.Ext(source))
	// Of lesson.mp4 and lesson.wav the second writes lesson.wav.srt.
	key := strings.ToLower(base)
	if first, ok := a.written[key]; ok && !strings.EqualFold(first, source) {
		base = source
	} else {
		if a.written == nil {
			a.written = map[string]string{}
		}
		a.written[key] = source
	}
	a.saving.Go(func() {
		_, err := transcript.SaveBeside(source, base, cs, rest, a.discard)
		if err == nil && len(subs) > 0 {
			_, err = transcript.SaveBeside(source, base, transcript.Shorten(cs), subs, a.discard)
		}
		if err != nil {
			log.Printf("%s: %v", filepath.Base(source), err)
			a.h.Post(func() { d.problem.Set(errorText(err)) })
		}
	})
}

// unqueue takes a job out of the queue. Its document goes too, unless the
// library has it.
func (a *App) unqueue(j *job) {
	a.jobs.Set(slices.DeleteFunc(slices.Clone(a.jobs.Peek()), func(x *job) bool { return x == j }))
	if j.doc.job.Peek() == j {
		j.doc.job.Set(nil)
	}
}

// errorText says what went wrong with a file or a dictation.
func errorText(err error) string {
	switch {
	case transcript.Unsupported(err):
		return locales.ErrorUnsupported()
	case errors.Is(err, errNoModel):
		return locales.NoModelsTitle()
	case errors.Is(err, engine.ErrModel):
		return locales.ErrorModel()
	case errors.Is(err, engine.ErrRuntime):
		return locales.ErrorRuntime()
	case errors.Is(err, transcript.ErrWrite):
		return locales.ErrorSave(explain(err))
	case errors.Is(err, errNothing):
		return locales.DictateHeardNothing()
	case errors.Is(err, errKeep):
		return locales.ErrorKeep(explain(err))
	}
	return explain(err)
}

func (a *App) cancel(j *job) {
	switch j.status.Peek() {
	case queued:
		j.status.Set(canceled)
		a.saveQueue()
	case running:
		if j.cancel != nil {
			j.cancel()
		}
	}
}

func (a *App) cancelAll() {
	for _, j := range a.jobs.Peek() {
		a.cancel(j)
	}
}

func (a *App) retry(j *job) {
	j.status.Set(queued)
	j.err.Set("")
	j.progress.Set(0)
	a.pump()
	a.saveQueue()
}

// dismiss takes a job that failed or was canceled out of the queue: its
// document goes, unless the library has it from before.
func (a *App) dismiss(j *job) {
	if j.doc.kept {
		a.unqueue(j)
		return
	}
	a.deleteDocument(j.doc)
}

// active says j is running or waiting.
func (j *job) active() bool {
	s := j.status.Get()
	return s == queued || s == running
}

// busy says a job is running or waiting.
func (a *App) busy() bool { return slices.ContainsFunc(a.jobs.Get(), (*job).active) }

// closeWait is how long Close waits for files being written, as to a slow
// network drive.
const closeWait = 10 * time.Second

// Close stops the job running and frees the model. The files waiting
// stay in the queue's file for the next run.
func (a *App) Close() {
	a.closed = true
	if a.dict.stop != nil {
		a.dict.stop()
	}
	if a.dict.escOff != nil {
		a.dict.escOff()
	}
	a.soundBack()
	for _, j := range a.jobs.Peek() {
		if j.cancel != nil {
			j.cancel()
		}
	}
	written := make(chan struct{})
	go func() { a.saving.Wait(); close(written) }()
	select {
	case <-written:
	case <-time.After(closeWait):
		log.Print("closed with files still being written")
	}
	a.unload("")
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.idle != nil {
		a.idle.Stop()
	}
}

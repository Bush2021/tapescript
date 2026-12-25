// Tapescript transcribes audio and video files and recordings into a
// library of transcripts, and types what the user says into any app.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"io"
	"io/fs"
	"iter"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/Bush2021/mygo-kit/desk"
	"github.com/Bush2021/mygo-kit/diag"
	"github.com/Bush2021/mygo-kit/update"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/app"
	"tapescript/internal/keys"
	"tapescript/internal/mic"
	"tapescript/internal/mute"
	"tapescript/internal/paste"
	"tapescript/internal/sendto"
	"tapescript/locales"
)

// trayIcon is a template: black shapes the system tints. TestIcon draws
// it.
//
//go:embed resources/tray.png
var trayIcon []byte

func main() {
	portable := usePortableData()
	models := flag.String("models", "", "the models folder, instead of the app's")
	runtime := flag.String("runtime", "", "the folder of transcribe.cpp's library, instead of the app's")
	toggle := flag.Bool("toggle", false, "start or stop dictating, as the shortcut does")
	flag.Parse()
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	logToFile()
	// Files opened from the file manager or dropped on the Dock icon, the
	// first ones before the app is there to take them.
	var opened []string
	var openFile func(path string)
	mygo.App.OnOpenFile(func(path string) {
		if openFile != nil {
			openFile(path)
			return
		}
		opened = append(opened, path)
	})
	mygo.App.WhenReady(func() {
		data, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			mygo.Dialog.Error(locales.StartFailed(), err.Error())
			mygo.App.Quit()
			return
		}
		if *models == "" {
			*models = filepath.Join(data, "models")
		}
		res, err := mygo.App.Path(mygo.PathResources)
		if err != nil {
			mygo.Dialog.Error(locales.StartFailed(), err.Error())
			mygo.App.Quit()
			return
		}
		if *runtime == "" {
			*runtime = filepath.Join(res, "transcribe")
		}
		var (
			a    *app.App
			win  *desk.Main
			pill *mygo.Window
			tray *mygo.Tray
			// pillAt is where the pill was put or moved last.
			pillAt mygo.Point
		)
		var updates *update.Updater
		updates = update.Start(func(version string) {
			title, body := updates.Message(locales.AppTitle(), version)
			desk.Tell(win.Window(), "update", title, body)
		})
		updateItem := &mygo.MenuItem{Hidden: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			if _, click := updates.TrayItem(locales.AppTitle(), updates.Status()); click != nil {
				click()
			}
		}}
		updates.Watch(func(st update.Status) {
			label, _ := updates.TrayItem(locales.AppTitle(), st)
			updateItem.SetLabel(label)
			updateItem.SetVisible(label != "")
		})
		dictate := &mygo.MenuItem{Label: locales.DictateStart(), Click: func(*mygo.MenuItem, *mygo.Window) {
			post(pill, func() { a.StopOrDictate() })
		}}
		parent := func() *mygo.Window { return win.Window() }
		var sendTo func() bool
		var setSendTo func(on bool) error
		if sendto.Supported {
			sendTo = func() bool { return sendto.Enabled(locales.AppTitle()) }
			setSendTo = func(on bool) error {
				if on {
					return sendto.Enable(locales.AppTitle())
				}
				return sendto.Disable(locales.AppTitle())
			}
		}
		a = app.New(app.Host{
			Post:        func(fn func()) { post(pill, fn) },
			Language:    mygo.App.ChosenLocale(),
			SetLanguage: mygo.App.SetLocale,
			SetTheme:    desk.ShowTheme,
			PickFiles: func(title, filter string, extensions []string) []string {
				files, _ := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent(), Title: title, Multiple: true,
					Filters: []mygo.FileFilter{{Name: filter, Extensions: extensions}}})
				return files
			},
			PickFolder: func(title, start string) string {
				dirs, _ := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent(), Title: title, DefaultPath: start, Directory: true})
				if len(dirs) == 0 {
					return ""
				}
				return dirs[0]
			},
			SaveFile: func(title, name, filter string, extensions []string) string {
				path, _ := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent(), Title: title, DefaultPath: name,
					Filters: []mygo.FileFilter{{Name: filter, Extensions: extensions}}})
				return path
			},
			OpenPath: func(path string) {
				if err := mygo.Shell.OpenPath(path); err != nil {
					log.Print(err)
				}
			},
			ShowItem:       mygo.Shell.ShowItemInFolder,
			Trash:          mygo.Shell.TrashItem,
			KeepAwake:      func() func() { return mygo.Power.KeepAwake(locales.StatusStarting(), false) },
			Quit:           mygo.App.Quit,
			Show:           func() { win.Show() },
			OpenAtLogin:    mygo.App.OpenAtLogin,
			SetOpenAtLogin: mygo.App.SetOpenAtLogin,
			SendTo:         sendTo,
			SetSendTo:      setSendTo,
			Record:         record,
			Microphones: func() []string {
				names, err := mic.Devices()
				if err != nil {
					log.Printf("microphones: %v", err)
				}
				return names
			},
			Paste:    paste.Text,
			Shortcut: desk.Global,
			Held:     keys.Held,
			Updates:  func() { update.Control(updates) },
			Mute:     mute.Mute,
			Focused: func() bool {
				w := win.Window()
				return w != nil && w.IsFocused()
			},
			ShowPill: func(show bool) {
				if !show {
					pill.Hide()
					return
				}
				if !pill.IsVisible() {
					pillAt = pillPlace(a)
					pill.SetPosition(pillAt.X, pillAt.Y)
					pill.ShowInactive()
				}
			},
			MicAllowed:  func() bool { return permissionflow.Allowed(permissionflow.Microphone) },
			KeysAllowed: keysAllowed(),
			AllowMic:    func(done func()) { go allow(permissionflow.Microphone, func() { post(pill, done) }) },
			AllowKeys:   func(done func()) { go allow(permissionflow.Accessibility, func() { post(pill, done) }) },
			Cue: func(start bool) {
				if start {
					startCue.Play()
				} else {
					stopCue.Play()
				}
			},
			Dictating: func(on bool) {
				tip := locales.AppTitle()
				if on {
					dictate.SetLabel(locales.TrayStop())
					tip = locales.TrayDictating()
				} else {
					dictate.SetLabel(locales.DictateStart())
				}
				if tray != nil {
					tray.SetToolTip(tip)
				}
			},
			Traditional: traditional(mygo.App.PreferredLanguages()),
			Languages:   mygo.App.PreferredLanguages(),
			Front:       paste.Front,
			Notify: func(id, title, body string) {
				mygo.RunOnMain(func() { desk.Tell(win.Window(), id, title, body) })
			},
		}, app.Options{
			Runtime:    *runtime,
			Models:     *models,
			Settings:   filepath.Join(data, "settings.json"),
			Queue:      filepath.Join(data, "queue.json"),
			History:    filepath.Join(data, "history.json"),
			Library:    filepath.Join(data, "library"),
			Recordings: filepath.Join(data, "recordings"),
			Licenses:   filepath.Join(res, "licenses.txt"),
			Version:    mygo.App.Version(),
			Client:     &http.Client{Transport: netproxy.Transport()},
			AtLogin:    mygo.App.WasOpenedAtLogin(),
			Portable:   portable,
			Logs:       logsDir(),
		})
		desk.ShowTheme(a.Theme())
		// The pill shows dictation while another program is in front,
		// which keeps the keyboard: the pill never takes it.
		pill = mygo.NewWindow(mygo.WindowOptions{
			Title:         locales.PageDictate(),
			Width:         pillWidth,
			Height:        pillHeight,
			Hidden:        true,
			Frameless:     true,
			Transparent:   true,
			AlwaysOnTop:   true,
			SkipTaskbar:   true,
			DisableFocus:  true,
			DisableResize: true,
			DisableShadow: true,
			Content:       ui.View(a.PillView),
		})
		// Where the user drags the pill is kept, once the drag settles.
		var keepPill *time.Timer
		pill.OnMove(func() {
			x, y := pill.Position()
			if (mygo.Point{X: x, Y: y}) == pillAt {
				return
			}
			pillAt = mygo.Point{X: x, Y: y}
			if keepPill != nil {
				keepPill.Stop()
			}
			keepPill = time.AfterFunc(500*time.Millisecond, func() {
				post(pill, func() { a.PillMoved(app.Point{X: x, Y: y}) })
			})
		})
		win = desk.NewMain(func() *mygo.Window {
			w := mygo.NewWindow(kit.Window(mygo.WindowOptions{
				Title:     locales.AppTitle(),
				Width:     900,
				Height:    680,
				MinWidth:  640,
				MinHeight: 480,
				StateKey:  "main",
				Content:   ui.View(a.View),
			}))
			shown.Store(w)
			w.OnFocus(func() { w.Update(a.RetryShortcut) })
			return w
		}, func() {
			shown.Store(nil)
			a.WindowClosed()
		})
		openItem := &mygo.MenuItem{Label: locales.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { win.Show() }}
		quit := &mygo.MenuItem{Label: locales.QuitButton(), Click: func(*mygo.MenuItem, *mygo.Window) {
			post(pill, a.RequestQuit)
		}}
		tray, err = desk.Tray(mygo.TrayOptions{
			ID:             "tapescript",
			Icon:           trayIcon,
			IconIsTemplate: true,
			ToolTip:        locales.AppTitle(),
			Menu:           mygo.NewMenu([]*mygo.MenuItem{dictate, mygo.Separator(), openItem, updateItem, quit}),
		}, win.Toggle)
		if err != nil {
			log.Printf("tray: %v", err)
		}
		mygo.App.OnLocaleChanged(func(string) {
			dictate.SetLabel(locales.DictateStart())
			openItem.SetLabel(locales.TrayOpen())
			quit.SetLabel(locales.QuitButton())
			if tray != nil {
				tray.SetToolTip(locales.AppTitle())
			}
		})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.Close() })
		mygo.App.OnNotificationClick(func(id string) {
			if id == app.NoticeFiles || id == app.NoticeDictation {
				win.Show()
				post(pill, func() { a.NoticeClicked(id) })
			}
		})
		// At login it starts in the tray, for the dictation shortcut, and
		// a toggle from outside needs no window either.
		if !mygo.App.WasOpenedAtLogin() && !*toggle {
			win.Show()
		}
		wd, _ := os.Getwd()
		args := os.Args[1:]
		post(pill, func() {
			a.Resume()
			a.Open(args, wd)
		})
		// A second instance, a file opened with the app or dropped on the
		// Dock icon shows the window, with what it brings queued.
		show := func(args []string, dir string) {
			if desk.WantsWindow(args) && !slices.Contains(args, "--toggle") && !slices.Contains(args, "-toggle") {
				win.Show()
			}
			post(pill, func() { a.Open(args, dir) })
		}
		openFile = func(path string) { show([]string{path}, wd) }
		for _, p := range opened {
			openFile(p)
		}
		mygo.App.OnSecondInstance(show)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// shown is the main window while it is open, for post, which goroutines
// call.
var shown atomic.Pointer[mygo.Window]

// post runs fn on the main thread as the window that shows it runs its
// handlers: the main window while it is open, else the pill. A window
// closing meanwhile runs fn all the same.
func post(pill *mygo.Window, fn func()) {
	if w := shown.Load(); w != nil {
		w.Update(fn)
	} else {
		pill.Update(fn)
	}
}

// pillPlace is where the pill shows: where the user moved it, while that
// is on a screen, else at the bottom of the display the pointer is on.
func pillPlace(a *app.App) mygo.Point {
	if p, ok := a.PillPosition(); ok {
		wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: p.X, Y: p.Y}).WorkArea
		if p.X >= wa.X && p.Y >= wa.Y && p.X+pillWidth <= wa.X+wa.Width && p.Y+pillHeight <= wa.Y+wa.Height {
			return mygo.Point{X: p.X, Y: p.Y}
		}
	}
	wa := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	return mygo.Point{X: wa.X + (wa.Width-pillWidth)/2, Y: wa.Y + wa.Height - pillHeight - pillLift}
}

const (
	pillWidth  = 440
	pillHeight = 132
	// pillLift is the room between the pill and the bottom of the work
	// area, above the taskbar or the Dock.
	pillLift = 24
)

// The sounds of dictation starting, two notes rising, and ending, falling.
var (
	startCue = chime(659.25, 880)
	stopCue  = chime(880, 659.25)
)

// chime is notes played one after the other, each struck and dying away.
func chime(notes ...float64) *audio.Sound {
	const (
		rate   = 48000
		length = 0.09 // seconds a note lasts
		volume = 0.2
	)
	n := int(length * rate)
	out := make([]float32, 0, n*len(notes))
	for _, f := range notes {
		for i := range n {
			t := float64(i) / rate
			env := math.Min(1, t/0.004) * math.Exp(-t*28)
			out = append(out, float32(volume*env*math.Sin(2*math.Pi*f*t)))
		}
	}
	return audio.NewSound(rate, 1, out)
}

// traditional says whether the first Chinese among the user's languages
// is written in Traditional characters.
func traditional(languages []string) bool {
	for _, l := range languages {
		l = strings.ToLower(l)
		if l == "zh" || strings.HasPrefix(l, "zh-") {
			return strings.Contains(l, "hant") || strings.HasSuffix(l, "-tw") || strings.HasSuffix(l, "-hk") || strings.HasSuffix(l, "-mo")
		}
	}
	return false
}

// keysAllowed says whether the app may press keys for the user, nil
// where every app may: macOS asks for Accessibility.
func keysAllowed() func() bool {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return func() bool { return permissionflow.Allowed(permissionflow.Accessibility) }
}

// allow asks for p with the system's prompt the first time, and in its
// settings after that, then calls done once the user has given it or
// a while has passed.
func allow(p permissionflow.Permission, done func()) {
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if st, _ := permissionflow.Check(p); st == permissionflow.NotDetermined {
		if _, err := permissionflow.Request(ctx, p); err != nil {
			log.Print(err)
		}
		return
	}
	if _, err := permissionflow.Guide(ctx, p, permissionflow.GuideOptions{}); err != nil && ctx.Err() == nil {
		log.Print(err)
	}
}

// record yields what the microphone of the name hears until ctx ends.
func record(ctx context.Context, name string) iter.Seq2[mic.Chunk, error] {
	// macOS hands an app it may not hear silence rather than an error.
	if st, err := permissionflow.Check(permissionflow.Microphone); err == nil && st != permissionflow.Granted {
		if st, _ = permissionflow.Request(ctx, permissionflow.Microphone); st != permissionflow.Granted {
			return func(yield func(mic.Chunk, error) bool) { yield(mic.Chunk{}, app.ErrMicDenied) }
		}
	}
	return mic.Record(ctx, name)
}

// logsDir is the app's log folder, "" when it has none.
func logsDir() string {
	dir, _ := mygo.App.Path(mygo.PathLogs)
	return dir
}

// logToFile writes the log to the app's log folder as well, where it can
// be read once the app has run without a console. Each start begins it
// again.
func logToFile() {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, "tapescript.log")
	// The run before's log tells what happened when the app quit or
	// crashed.
	if err := os.Rename(path, filepath.Join(dir, "tapescript.old.log")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Print(err)
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	// The file first: a program without a console has no stderr, and
	// MultiWriter stops at the first writer that fails.
	log.SetOutput(diag.Scrub(io.MultiWriter(f, os.Stderr)))
}

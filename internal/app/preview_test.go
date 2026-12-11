package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/textfix"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

// TestPreview draws the window's pages, light and dark, into the folder
// TAPESCRIPT_PREVIEW names, with the models in TAPESCRIPT_MODELS.
func TestPreview(t *testing.T) {
	dir := os.Getenv("TAPESCRIPT_PREVIEW")
	if dir == "" {
		t.Skip("TAPESCRIPT_PREVIEW is not set")
	}
	nano := engine.Info{Languages: []string{"en", "fr", "de", "it", "es", "pt", "el", "nl", "pl", "zh", "ja", "ko", "vi", "ar"}, Detects: true}
	scenes := map[string]func(a *App){
		"empty": func(a *App) {},
		"queue": func(a *App) {
			add := func(name string, st status, p float64, d time.Duration, err string) {
				a.nextID++
				j := &job{id: a.nextID, path: filepath.Join(`E:\课程录像`, name), status: ui.NewSignal(st),
					progress: ui.NewSignal(p), duration: ui.NewSignal(d), err: ui.NewSignal(err)}
				a.jobs.Set(append(a.jobs.Peek(), j))
			}
			add("Lecture 11.mp4", done, 1, 58*time.Minute+12*time.Second, "")
			add("Lecture 12.mp4", running, 0.42, 59*time.Minute+1*time.Second, "")
			add("Seminar 7.mp4", queued, 0, 61*time.Minute+40*time.Second, "")
			add("Seminar 8.mkv", failed, 0, 0, "不支持这种格式")
			add("Lecture 13.mp4", canceled, 0, 55*time.Minute+3*time.Second, "")
		},
		"quit": func(a *App) {
			j := newJob(1, `E:\课程录像\Lecture 12.mp4`)
			j.status.Set(running)
			j.progress.Set(0.42)
			a.jobs.Set([]*job{j})
			a.asking.Set(true)
		},
		"quit-dictation": func(a *App) {
			a.page.Set(pageDictate)
			a.dict.phase.Set(dictRecording)
			a.dict.heard.Set(31*time.Minute + 4*time.Second)
			a.askingDictation.Set(true)
		},
		"nomodels": func(a *App) { a.o.Models = t.TempDir() },
		"nomodels-waiting": func(a *App) {
			a.o.Models = t.TempDir()
			a.nextID++
			j := &job{id: a.nextID, path: `E:\课程录像\Lecture 14.mp4`, status: ui.NewSignal(queued),
				progress: ui.NewSignal(0.0), duration: ui.NewSignal(57*time.Minute + 9*time.Second), err: ui.NewSignal("")}
			a.jobs.Set([]*job{j})
		},
		"options-all": func(a *App) {
			a.setSettings(func(set *Settings) { set.Formats = transcript.Formats; set.ShortCues = true })
		},
		"dictate": func(a *App) {
			a.page.Set(pageDictate)
			k, _ := ui.ParseKeyShortcut(defaultShortcut())
			a.dict.shortcut.Set(k)
			now := time.Date(2026, 12, 9, 16, 20, 0, 0, time.Local)
			a.o.Recordings = t.TempDir()
			a.dict.results.Set([]spoken{
				{Text: "下周二之前把第三章的练习做完，周四上课一起对答案。", At: now, Audio: "1.wav"},
				{At: now.Add(-5 * time.Minute), Audio: "2.wav", Failed: true},
				{Text: "Okay, yep, that makes sense. Great.", At: now.Add(-12 * time.Minute), Audio: "3.wav"},
				{Text: "Can you write that as an equation?", At: now.Add(-26 * time.Hour)},
			})
		},
		"dictate-recording": func(a *App) {
			a.page.Set(pageDictate)
			a.dict.phase.Set(dictRecording)
			a.dict.levels.Set(previewLevels)
			a.dict.heard.Set(7 * time.Second)
		},
		"dictate-discard": func(a *App) {
			a.page.Set(pageDictate)
			a.dict.phase.Set(dictRecording)
			a.dict.heard.Set(31*time.Minute + 12*time.Second)
			a.dict.discard.Set(true)
		},
		"start": func(a *App) {
			a.o.Models = t.TempDir()
			a.settings.Set(Settings{})
			a.page.Set(pageStart)
			a.h.MicAllowed = func() bool { return false }
			f := a.fetches[offers[0].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
		},
		"start-mac": func(a *App) {
			a.o.Models = t.TempDir()
			a.settings.Set(Settings{})
			a.page.Set(pageStart)
			a.h.MicAllowed = func() bool { return false }
			a.h.KeysAllowed = func() bool { return false }
		},
		"start-done": func(a *App) {
			a.settings.Set(Settings{})
			a.page.Set(pageStart)
			k, _ := ui.ParseKeyShortcut(defaultShortcut())
			a.dict.shortcut.Set(k)
			a.dict.results.Set([]spoken{{Text: "下周二之前把第三章的练习做完。", At: time.Now()}})
		},
		"settings-shortcut": func(a *App) {
			a.page.Set(pageSettings)
			a.dict.shortcutErr.Set(locales.ShortcutTaken())
			a.dict.shortcutFailed.Set(true)
		},
		"settings-ctrl-space": func(a *App) {
			a.page.Set(pageSettings)
			a.dict.shortcut.Set(ui.KeyShortcut{Mods: ui.Ctrl, Key: ui.KeySpace})
		},
		"settings-unread": func(a *App) { a.page.Set(pageSettings) },
		"settings": func(a *App) {
			a.page.Set(pageSettings)
			a.devices.Set([]engine.Device{{Key: "gpu", Name: "AMD Radeon 780M Graphics"}, {Key: "CPU", Name: "AMD Ryzen 7 7840HS w/ Radeon 780M Graphics", CPU: true}})
			a.mics.Set([]string{"Microphone Array (Senary Audio)", "Headset Microphone (WH-1000XM5)"})
			a.setSettings(func(set *Settings) {
				set.Replacements = []textfix.Replacement{{Heard: "cloud code", Typed: "Claude Code"}, {Heard: "我的邮箱", Typed: "me@example.com"}}
			})
			f := a.fetches[offers[2].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
			a.fetches[offers[3].Name].err.Set("下载的文件已损坏")
		},
	}
	pills := map[string]func(d *dictation){
		"recording": func(d *dictation) {
			d.phase.Set(dictRecording)
			d.levels.Set(previewLevels)
			d.heard.Set(7 * time.Second)
		},
		"transcribing": func(d *dictation) { d.phase.Set(dictTranscribing) },
		"discard": func(d *dictation) {
			d.phase.Set(dictRecording)
			d.heard.Set(31*time.Minute + 12*time.Second)
			d.discard.Set(true)
		},
		"progress": func(d *dictation) {
			d.phase.Set(dictTranscribing)
			d.progress.Set(0.45)
		},
		"waiting": func(d *dictation) {
			d.phase.Set(dictTranscribing)
			d.progress.Set(0.45)
			d.waiting.Set(true)
		},
		"notice": func(d *dictation) { d.notice.Set("以管理员身份运行的程序收不到输入，文字已复制") },
	}
	for name, scene := range pills {
		for _, dark := range []bool{false, true} {
			comp := render.Composition{
				Width: 540, Height: 108, Scale: 1.5, Frames: 1, Dark: dark,
				View: func(render.Frame) {
					a := New(Host{Post: func(func()) {}, SetTheme: func(string) {}}, Options{Settings: filepath.Join(t.TempDir(), "settings.json")})
					scene(a.dict)
					a.PillView()
				},
			}
			save(t, comp, filepath.Join(dir, fmt.Sprintf("pill-%s-%s.png", name, themeName(dark))))
		}
	}
	for name, scene := range scenes {
		for _, dark := range []bool{false, true} {
			height := float32(1020)
			switch {
			case strings.HasPrefix(name, "settings"):
				height = 3600
			case strings.HasPrefix(name, "start"):
				height = 1800
			}
			comp := render.Composition{
				Width: 1350, Height: int(height), Scale: 1.5, Frames: 1, Dark: dark,
				View: func(render.Frame) {
					settings := welcomed(t)
					if name == "settings-unread" {
						defer holdFile(t, settings)()
					}
					a := New(Host{Post: func(func()) {}, SetTheme: func(string) {}, SetLanguage: func(string) {},
						OpenAtLogin: func() bool { return false }, SetOpenAtLogin: func(bool) error { return nil },
						Held: func(string) func() bool { return nil }, Mute: func() (func(), error) { return func() {}, nil },
						OpenPath: func(string) {}, SaveFile: func(string, string, string, []string) string { return "" }}, Options{
						Models:   os.Getenv("TAPESCRIPT_MODELS"),
						Settings: settings,
						Version:  "0.1.0",
						Logs:     t.TempDir(),
					})
					a.info.Set(nano)
					scene(a)
					a.View()
				},
			}
			save(t, comp, filepath.Join(dir, fmt.Sprintf("%s-%s.png", name, themeName(dark))))
		}
	}
}

var previewLevels = [bars]float64{0.35, 0.8, 0.55, 0.95, 0.6}

func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func save(t *testing.T, comp render.Composition, path string) {
	t.Helper()
	img, err := render.Still(comp, 0, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

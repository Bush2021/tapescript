package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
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
		"empty":   func(a *App) {},
		"library": previewLibrary,
		"library-search": func(a *App) {
			previewLibrary(a)
			a.query.Set("tide")
		},
		"library-no-match": func(a *App) {
			previewLibrary(a)
			a.query.Set("volcano")
		},
		"queue": func(a *App) {
			previewDocument(a, "Lecture 11.mp4", time.Hour, 58*time.Minute+12*time.Second, tides)
			previewJob(a, "Lecture 12.mp4", running, 0.42, 59*time.Minute+1*time.Second, "")
			previewJob(a, "Seminar 7.mp4", queued, 0, 61*time.Minute+40*time.Second, "")
			previewJob(a, "Seminar 8.mkv", failed, 0, 0, "不支持此格式")
			previewJob(a, "Lecture 13.mp4", canceled, 0, 55*time.Minute+3*time.Second, "")
		},
		"document": func(a *App) {
			previewLibrary(a)
			a.query.Set("table")
			a.opened.Set(a.docs.Peek()[0])
		},
		"document-running": func(a *App) {
			previewLibrary(a)
			j := previewJob(a, "Lecture 12.mp4", running, 0.42, 59*time.Minute+1*time.Second, "")
			j.doc.lines.Set(tides[:4])
			a.opened.Set(j.doc)
		},
		"document-failed": func(a *App) {
			previewLibrary(a)
			a.unread.Set(1)
			j := previewJob(a, "Lecture 12.mp4", failed, 0.42, 59*time.Minute+1*time.Second, locales.DictateHeardNothing())
			j.doc.lines.Set(tides)
			j.doc.whole = true
			a.opened.Set(j.doc)
		},
		"library-unread": func(a *App) {
			previewLibrary(a)
			a.unread.Set(1)
		},
		"document-no-file": func(a *App) {
			d := previewDocument(a, "Lecture 11.mp4", 0, 58*time.Minute+12*time.Second, tides)
			d.source = filepath.Join("/", "Videos", "Lecture 11.mp4")
			a.opened.Set(d)
		},
		"document-empty": func(a *App) {
			a.opened.Set(previewDocument(a, "Rain.mp3", 0, 3*time.Minute, nil))
		},
		"document-find": func(a *App) {
			previewLibrary(a)
			a.query.Set("tide")
			a.opened.Set(a.docs.Peek()[0])
		},
		"document-rename": func(a *App) {
			previewLibrary(a)
			a.naming.Set(a.docs.Peek()[1])
		},
		"document-delete": func(a *App) {
			previewLibrary(a)
			a.asked.Set(a.docs.Peek()[1])
			a.askingDelete.Set(true)
		},
		"quit": func(a *App) {
			previewJob(a, "Lecture 12.mp4", running, 0.42, 59*time.Minute, "")
			a.asking.Set(true)
		},
		"quit-dictation": func(a *App) {
			a.dict.phase.Set(dictRecording)
			a.dict.heard.Set(31*time.Minute + 4*time.Second)
			a.askingDictation.Set(true)
		},
		"nomodels-waiting": func(a *App) {
			a.o.Models = t.TempDir()
			previewJob(a, "Lecture 14.mp4", queued, 0, 57*time.Minute+9*time.Second, "")
		},
		"recording": func(a *App) {
			previewLibrary(a)
			a.dict.phase.Set(dictRecording)
			a.dict.keeping.Set(true)
			a.dict.said.Set("今天先看上周的反馈，再定下周要做的事。")
			a.dict.levels.Set(previewLevels)
			a.dict.heard.Set(7 * time.Second)
		},
		"dictate-recording": func(a *App) {
			a.dict.phase.Set(dictRecording)
			a.dict.levels.Set(previewLevels)
			a.dict.heard.Set(7 * time.Second)
		},
		"dictate-discard": func(a *App) {
			a.dict.phase.Set(dictRecording)
			a.dict.heard.Set(31*time.Minute + 12*time.Second)
			a.dict.discard.Set(true)
		},
		"dictate-denied": func(a *App) {
			a.dict.err.Set(locales.DictateMicDenied())
			a.dict.allowMic.Set(true)
		},
		"first-run": func(a *App) {
			a.o.Models = t.TempDir()
		},
		"first-run-downloading": func(a *App) {
			a.o.Models = t.TempDir()
			f := a.fetches[offers[0].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
		},
		"guide-languages": func(a *App) {
			a.o.Models = t.TempDir()
			a.h.Languages = []string{"zh-Hans-CN", "en-US"}
			a.guide.Set(guideLanguages)
		},
		"guide-tinyasr": func(a *App) {
			a.o.Models = t.TempDir()
			a.h.Languages = []string{"uk-UA", "en-US"}
			a.guide.Set(guideLanguages)
		},
		"guide-downloading": func(a *App) {
			a.o.Models = t.TempDir()
			a.h.Languages = []string{"zh-Hans-CN", "en-US"}
			a.guide.Set(guideTry)
			a.mics.Set([]string{"Microphone Array (Senary Audio)"})
			f := a.fetches[offers[2].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
		},
		"guide-try": func(a *App) {
			a.guide.Set(guideTry)
			a.mics.Set([]string{"Microphone Array (Senary Audio)"})
		},
		"guide-saying": func(a *App) {
			a.guide.Set(guideTry)
			a.mics.Set([]string{"Microphone Array (Senary Audio)"})
			a.dict.phase.Set(dictRecording)
			a.dict.levels.Set(previewLevels)
			a.dict.heard.Set(4 * time.Second)
			a.dict.said.Set("明天下午三点开会，记得带上")
		},
		"guide-said": func(a *App) {
			a.guide.Set(guideTry)
			a.mics.Set([]string{"Microphone Array (Senary Audio)"})
			a.dict.results.Set([]spoken{{Text: "明天下午三点开会，记得带上笔记本。", At: time.Now().Add(time.Hour)}})
		},
		"settings-access": func(a *App) {
			a.page.Set(pageSettings)
			a.h.MicAllowed = func() bool { return false }
			a.h.KeysAllowed = func() bool { return false }
			a.checkAccess()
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
		"packs": func(a *App) {
			a.o.Models = t.TempDir()
			dir := filepath.Join(a.o.Models, tinyDir)
			os.Mkdir(dir, 0o755)
			for _, f := range tinyOffer([]string{"zh"}).Files {
				os.WriteFile(filepath.Join(a.o.Models, f.Name), nil, 0o644)
			}
			a.h.Languages = []string{"zh-Hans-CN", "en-US"}
			a.page.Set(pageSettings)
			a.packing.Set(true)
			f := a.fetches[packOffers[0].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
			a.fetches[packOffers[2].Name].err.Set("下载的文件已损坏")
		},
		"settings": func(a *App) {
			a.page.Set(pageSettings)
			a.devices.Set([]engine.Device{{Key: "gpu", Name: "AMD Radeon 780M Graphics"}, {Key: "CPU", Name: "AMD Ryzen 7 7840HS w/ Radeon 780M Graphics", CPU: true}})
			a.mics.Set([]string{"Microphone Array (Senary Audio)", "Headset Microphone (WH-1000XM5)"})
			a.setSettings(func(set *Settings) {
				set.AutoSave, set.Formats, set.ShortCues = true, transcript.Formats, true
				set.Replacements = []textfix.Replacement{{Heard: "cloud code", Typed: "Claude Code"}, {Heard: "我的邮箱", Typed: "me@example.com"}}
			})
			a.dict.results.Set([]spoken{{Text: "Hi.", At: time.Now()}})
			f := a.fetches[offers[2].Name]
			f.active.Set(true)
			f.progress.Set(0.37)
			a.fetches[offers[3].Name].err.Set("下载的文件已损坏")
		},
	}
	pills := map[string]func(d *dictation){
		"unfollowed": func(d *dictation) {
			d.phase.Set(dictRecording)
			d.levels.Set(previewLevels)
			d.heard.Set(7 * time.Second)
		},
		"recording": func(d *dictation) {
			d.following.Set(true)
			d.phase.Set(dictRecording)
			d.levels.Set(previewLevels)
			d.heard.Set(700 * time.Millisecond)
		},
		"said": func(d *dictation) {
			d.phase.Set(dictRecording)
			d.levels.Set(previewLevels)
			d.heard.Set(3 * time.Second)
			d.said.Set("还开，改到周四上午十点了。")
		},
		"said-long": func(d *dictation) {
			d.phase.Set(dictRecording)
			d.levels.Set(previewLevels)
			d.heard.Set(24 * time.Second)
			d.said.Set("还开，改到周四上午十点了。我今晚把笔记整理好发给大家，you can add comments there。另外会议室换到了三楼，记得提前十分钟到，投影仪要先试一下。")
		},
		"said-transcribing": func(d *dictation) {
			d.phase.Set(dictTranscribing)
			d.said.Set("还开，改到周四上午十点了。")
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
				Width: 880, Height: 264, Scale: 2, Frames: 1, Dark: dark,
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
			}
			comp := render.Composition{
				Width: 1350, Height: int(height), Scale: 1.5, Frames: 1, Dark: dark,
				View: func(render.Frame) {
					settings := returning(t)
					if name == "settings-unread" {
						settings = t.TempDir() // a folder can't be read as a file
					}
					a := New(Host{Post: func(func()) {}, SetTheme: func(string) {}, SetLanguage: func(string) {},
						OpenAtLogin: func() bool { return false }, SetOpenAtLogin: func(bool) error { return nil },
						SendTo: func() bool { return true }, SetSendTo: func(bool) error { return nil },
						Held: func(string) func() bool { return nil }, Mute: func() (func(), error) { return func() {}, nil },
						OpenPath: func(string) {}, ShowItem: func(string) {}, SaveFile: func(string, string, string, []string) string { return "" }}, Options{
						Models:   os.Getenv("TAPESCRIPT_MODELS"),
						Settings: settings,
						Version:  "0.1.0",
						Logs:     t.TempDir(),

						Library:    t.TempDir(),
						Recordings: t.TempDir(),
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

// tides are the lines of the documents drawn.
var tides = func() []transcript.Cue {
	var cs []transcript.Cue
	at := time.Duration(0)
	for _, s := range []string{
		"Welcome back, everyone.",
		"Last week we ended with the orbit of the moon, and today we get to what it does to the sea.",
		"High tide comes about twice a day, but not at the same time each day.",
		"The moon moves on while the earth turns, so the tide is some fifty minutes late the next day.",
		"我们先看一张表，再解释为什么两次高潮的高度不一样。",
		"The column on the left is the harbor, and the one on the right is the open coast.",
		"Notice how much narrower the range is on the open coast.",
		"That is the shape of the bay at work, not the moon.",
		"Questions so far?",
		"Good. Then let us work through the numbers for a spring tide.",
	} {
		end := at + time.Duration(len(s))*70*time.Millisecond
		cs = append(cs, transcript.Cue{Start: at, End: end, Text: s})
		at = end + 400*time.Millisecond
	}
	return cs
}()

func previewDocument(a *App, name string, ago, length time.Duration, lines []transcript.Cue) *document {
	at := time.Now().Add(-ago)
	source := name
	if name != "" {
		source = filepath.Join(a.o.Recordings, name)
		os.WriteFile(source, nil, 0o644)
	}
	d := newDocument(fmt.Sprint(len(a.docs.Peek())), source, at)
	d.kept, d.whole = true, true
	d.length.Set(length)
	d.lines.Set(lines)
	a.docs.Set(append(slices.Clone(a.docs.Peek()), d))
	return d
}

func previewJob(a *App, name string, st status, p float64, length time.Duration, err string) *job {
	d := previewDocument(a, name, 0, length, nil)
	d.kept, d.whole = false, false
	a.nextID++
	j := newJob(a.nextID, d)
	j.status.Set(st)
	j.progress.Set(p)
	j.err.Set(err)
	d.job.Set(j)
	a.jobs.Set(append(slices.Clone(a.jobs.Peek()), j))
	return j
}

// previewLibrary fills the library with files, a recording and dictations.
func previewLibrary(a *App) {
	previewDocument(a, "Lecture 11.mp4", 0, 58*time.Minute+12*time.Second, tides)
	previewDocument(a, "", 26*time.Hour, 12*time.Minute+40*time.Second, tides[4:])
	previewDocument(a, "Interview with the harbor master, second part, uncut.m4a", 27*time.Hour, 71*time.Minute+3*time.Second, tides[2:])
	previewDocument(a, "Rain.mp3", 74*time.Hour, 3*time.Minute, nil).problem.Set("无法保存到原文件所在文件夹：没有访问权限")
	now := time.Now()
	a.dict.results.Set([]spoken{
		{Text: "下周二之前把第三章的练习做完，周四上课一起对答案。", At: now.Add(-time.Second), Audio: "1.wav"},
		{At: now.Add(-2 * time.Second), Audio: "2.wav", Failed: true},
		{Text: strings.Repeat("Okay, that makes sense, and the tide table goes into the second part of the report. ", 4), At: now.Add(-3 * time.Second), Audio: "3.wav", Unsent: true},
		{Text: "Can you write that as an equation?", At: now.Add(-26 * time.Hour)},
	})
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

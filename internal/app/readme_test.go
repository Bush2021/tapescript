package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
)

// TestReadmePictures draws the README's pictures, light and dark, into the
// folder TAPESCRIPT_README names, in the language of MYGO_LOCALE.
func TestReadmePictures(t *testing.T) {
	dir := os.Getenv("TAPESCRIPT_README")
	if dir == "" {
		t.Skip("TAPESCRIPT_README is not set")
	}
	chinese := os.Getenv("MYGO_LOCALE") == "zh-Hans"
	lang := "en"
	files := []string{"Interview.mp3", "Lecture 12.mp4", "Podcast.m4a"}
	said := []string{
		"Let's move the meeting to Thursday at ten, and I'll send the notes tonight.",
		"Milk, eggs, bread, and something for dinner.",
		"Thanks for the photos. The one by the lake is my favorite.",
	}
	if chinese {
		lang = "zh-CN"
		files = []string{"采访.mp3", "第 12 讲.mp4", "播客.m4a"}
		said = []string{
			"会议改到周四上午十点，笔记我今晚发给大家。",
			"牛奶、鸡蛋、面包，再买点晚饭的菜。",
			"照片收到了，湖边那张我最喜欢。",
		}
	}
	models := t.TempDir()
	if err := os.WriteFile(filepath.Join(models, offers[0].Name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	scenes := map[string]func(a *App){
		"transcribe": func(a *App) {
			file := func(i int, st status, length time.Duration) *job {
				j := newJob(i, filepath.Join("media", files[i]))
				j.status.Set(st)
				j.duration.Set(length)
				return j
			}
			talk := file(1, running, 59*time.Minute+time.Second)
			talk.progress.Set(0.42)
			a.jobs.Set([]*job{file(0, done, 24*time.Minute+12*time.Second), talk, file(2, queued, 41*time.Minute+40*time.Second)})
		},
		"dictate": func(a *App) {
			a.page.Set(pageDictate)
			k, _ := ui.ParseKeyShortcut("Ctrl+Alt+Space")
			a.dict.shortcut.Set(k)
			a.o.Recordings = t.TempDir()
			// Today's dictations show no date, and no recording close to
			// its end.
			y, m, d := time.Now().Date()
			now := time.Date(y, m, d, 16, 20, 0, 0, time.Local)
			var all []spoken
			for i, text := range said {
				all = append(all, spoken{Text: text, At: now.Add(-time.Duration(i) * 47 * time.Minute), Audio: fmt.Sprintf("%d.wav", i)})
			}
			a.dict.results.Set(all)
		},
	}
	for name, scene := range scenes {
		for _, dark := range []bool{false, true} {
			comp := render.Composition{
				Width: 1840, Height: 1240, Scale: 2, Frames: 1, Dark: dark,
				View: func(render.Frame) {
					a := New(Host{Post: func(func()) {}, SetTheme: func(string) {}, SetLanguage: func(string) {},
						OpenPath: func(string) {}, SaveFile: func(string, string, string, []string) string { return "" }},
						Options{Models: models, Settings: returning(t), Version: "0.1.0", Logs: t.TempDir()})
					a.info.Set(engine.Info{Languages: []string{"en", "zh", "ja"}, Detects: true})
					scene(a)
					a.View()
				},
			}
			save(t, comp, filepath.Join(dir, fmt.Sprintf("%s-%s-%s.png", name, lang, themeName(dark))))
		}
	}
}

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/render"

	"tapescript/internal/engine"
	"tapescript/internal/transcript"
)

// readmeText is what the README's pictures show in a language.
type readmeText struct {
	lecture, talk, podcast string
	// lines are the lecture's, talked the talk's, live what is said
	// while a recording runs.
	lines, talked  []string
	live           string
	said, recorded []string
}

var readmeTexts = map[string]readmeText{
	"en": {
		lecture: "Lecture 12.mp4", talk: "Museum tour.m4a", podcast: "Podcast.mp3",
		lines: []string{
			"Last week we ended with the moon's orbit. Today we get to what it does to the sea.",
			"High tide comes about twice a day, but not at the same time each day.",
			"The moon moves on while the earth turns, so the tide is some fifty minutes late the next day.",
			"Look at the table. The column on the left is the harbor, the one on the right is the open coast.",
			"Notice how much narrower the range is on the open coast.",
			"That is the shape of the bay at work, not the moon.",
			"When the sun and the moon pull in a line, we get a spring tide.",
			"Let's work through the numbers for next Tuesday.",
			"The range at the harbor is four meters, against one and a half on the coast.",
			"So the same moon gives you two very different beaches.",
			"Keep that in mind when you plan the field trip.",
			"Questions so far? Good, then on to the tide clock.",
		},
		talked:   []string{"The glass on the left is from Murano. You can tell by the color at the rim."},
		live:     "Three things before Friday: the budget, the venue, and who opens the evening. The venue wants an answer by",
		said:     []string{"Let's move the meeting to Thursday at ten, and I'll send the notes tonight.", "Thanks for the photos. The one by the lake is my favorite."},
		recorded: []string{"Okay, notes from the site visit. The hall holds two hundred, and the stage is on the east side."},
	},
	"zh": {
		lecture: "第 12 讲 潮汐.mp4", talk: "博物馆讲解.m4a", podcast: "播客 睡眠.mp3",
		lines: []string{
			"上周讲到月球的轨道，今天来看它对海水做了什么。",
			"一天大约涨潮两次，但每天的时间都不一样。",
			"地球转动的时候月球也在走，所以第二天的潮水会晚五十分钟左右。",
			"看这张表，左边一列是港口，右边一列是外海。",
			"注意外海的潮差要小得多。",
			"这是海湾的形状造成的，和月球没有关系。",
			"太阳和月球在一条线上的时候，就会出现大潮。",
			"我们来算一下下周二的数字。",
			"港口的潮差有四米，外海只有一米五。",
			"同一个月球，两边的海滩看起来完全不同。",
			"安排实地考察的时候要记得这一点。",
			"到这里有问题吗？没有的话，接着讲潮汐钟。",
		},
		talked:   []string{"左边这件玻璃器来自穆拉诺，看杯口的颜色就能认出来。"},
		live:     "周五之前有三件事：预算、场地，还有晚会谁来开场。场地那边希望我们",
		said:     []string{"会议改到周四上午十点，笔记我今晚发给大家。", "照片收到了，湖边那张我最喜欢。"},
		recorded: []string{"记一下看场地的情况，大厅能坐两百人，舞台在东边。"},
	},
}

// TestReadmePictures draws the README's pictures, light and dark, into the
// folder TAPESCRIPT_README names, in the language of MYGO_LOCALE.
func TestReadmePictures(t *testing.T) {
	dir := os.Getenv("TAPESCRIPT_README")
	if dir == "" {
		t.Skip("TAPESCRIPT_README is not set")
	}
	lang := "en"
	if os.Getenv("MYGO_LOCALE") == "zh-Hans" {
		lang = "zh"
	}
	text := readmeTexts[lang]
	models := t.TempDir()
	if err := os.WriteFile(filepath.Join(models, offers[0].Name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cues := func(lines []string) []transcript.Cue {
		var out []transcript.Cue
		at := 41 * time.Second
		for i, l := range lines {
			end := at + time.Duration(5+i%3)*time.Second
			out = append(out, transcript.Cue{Start: at, End: end, Text: l})
			at = end + 400*time.Millisecond
		}
		return out
	}
	// Everything is of today, in the order listed.
	y, m, d := time.Now().Date()
	at := func(i int) time.Time {
		return time.Date(y, m, d, 16, 20, 0, 0, time.Local).Add(-time.Duration(i) * 47 * time.Minute)
	}
	library := func(a *App) *document {
		add := func(i int, name string, length time.Duration, lines []string) *document {
			d := previewDocument(a, name, 0, length, cues(lines))
			d.at = at(i)
			return d
		}
		running := previewJob(a, text.podcast, running, 0.42, 41*time.Minute+40*time.Second, "")
		running.doc.at = at(0)
		lecture := add(1, text.lecture, 59*time.Minute+time.Second, text.lines)
		add(3, "", 12*time.Minute+40*time.Second, text.recorded)
		add(5, text.talk, 24*time.Minute+12*time.Second, text.talked)
		var said []spoken
		for i, s := range text.said {
			said = append(said, spoken{Text: s, At: at(2 + 2*i), Audio: fmt.Sprintf("%d.wav", i)})
		}
		a.dict.results.Set(said)
		return lecture
	}
	scenes := map[string]func(a *App){
		"library":  func(a *App) { library(a) },
		"document": func(a *App) { a.opened.Set(library(a)) },
		"recording": func(a *App) {
			library(a)
			a.dict.phase.Set(dictRecording)
			a.dict.keeping.Set(true)
			a.dict.said.Set(text.live)
			a.dict.levels.Set(previewLevels)
			a.dict.heard.Set(12 * time.Second)
		},
	}
	for name, scene := range scenes {
		for _, dark := range []bool{false, true} {
			comp := render.Composition{
				Width: 1760, Height: 1160, Scale: 2, Frames: 1, Dark: dark,
				View: func(render.Frame) {
					a := New(Host{Post: func(func()) {}, SetTheme: func(string) {}, SetLanguage: func(string) {},
						OpenPath: func(string) {}, ShowItem: func(string) {}, SaveFile: func(string, string, string, []string) string { return "" }},
						Options{Models: models, Settings: returning(t), Library: t.TempDir(), Recordings: t.TempDir()})
					a.info.Set(engine.Info{Languages: cohereLanguages, Detects: true})
					scene(a)
					a.View()
				},
			}
			save(t, comp, filepath.Join(dir, fmt.Sprintf("%s-%s-%s.png", name, lang, themeName(dark))))
		}
	}
}

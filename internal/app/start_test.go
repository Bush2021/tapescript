package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

// offline is a network that is down.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }

// startTester shows the app as it first runs, over an empty models
// folder.
func startTester(t *testing.T, h Host) (*App, *ui.Tester, string, string) {
	models, settings := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
	var post func(func())
	h.Post = func(fn func()) { post(fn) }
	h.SetTheme = func(string) {}
	a := New(h, Options{Models: models, Settings: settings, Client: &http.Client{Transport: offline{}}})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 1000)
	t.Cleanup(tt.Close)
	tt.Frame()
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			t.Errorf("static effects: %v", e)
		}
	})
	return a, tt, models, settings
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
}

// The first run suggests a model for the languages of the system, goes on
// while it downloads, and has the user dictate.
func TestGuide(t *testing.T) {
	x := make([]float32, 16000)
	a, tt, models, settings := startTester(t, Host{
		Languages: []string{"zh-Hans-CN", "en-US", "en-GB", "xx"},
		Record:    fakeMic(x, 16000, nil),
		Focused:   func() bool { return true },
		Held:      func(string) func() bool { return nil },
	})
	small, nano, large := offers[2], offers[0], offers[3]
	if !tt.HasText(locales.GuideLanguages()) || !tt.HasText(small.Label) || !tt.HasText(nano.Label) || tt.HasText(locales.StartFiles()) {
		t.Fatalf("%q", tt.Texts())
	}
	// Russian is none of the languages of Cohere's models.
	click(t, tt, "русский")
	if tt.HasText(nano.Label) || !tt.HasText(large.Label) {
		t.Errorf("for Russian: %q", tt.Texts())
	}
	click(t, tt, "русский")
	// The shortcut works on every step, and says what it lacks.
	a.shortcutPressed()
	tt.Frame()
	if !tt.HasText(locales.DictateNoModel()) {
		t.Errorf("the shortcut without a model: %q", tt.Texts())
	}
	click(t, tt, "中文")
	click(t, tt, locales.GuideDownload())
	if got := a.settings.Peek(); !slices.Equal(got.Speaks, []string{"en"}) || got.Model != nano.Name {
		t.Errorf("speaks %q, model %q", got.Speaks, got.Model)
	}
	waitFor(t, tt, 5*time.Second, "failed download", func() bool { return a.fetches[nano.Name].err.Peek() != "" })
	if !tt.HasText(locales.GuideTry()) || !tt.HasText(locales.ModelDownloadButton(nano.Label, kit.Size(nano.size()))) {
		t.Errorf("after a failed download: %q", tt.Texts())
	}
	f := a.fetches[nano.Name]
	f.active.Set(true)
	f.progress.Set(0.37)
	tt.Frame()
	if !tt.HasText(locales.ModelDownloading(0.37)) || !tt.HasText(locales.GuideTryWaiting()) {
		t.Errorf("while downloading: %q", tt.Texts())
	}
	f.active.Set(false)
	os.WriteFile(filepath.Join(models, nano.Name), []byte("x"), 0o644)
	f.err.Set("")
	a.refreshModels()
	tt.Frame()
	if tt.HasText(locales.DictateNoModel()) || !tt.HasText(locales.GuideTryHold(a.dict.shortcut.Peek().String())) {
		t.Errorf("with a model: %q", tt.Texts())
	}
	click(t, tt, locales.DictateStart())
	if !tt.HasText(locales.DictateStop()) {
		t.Errorf("dictating: %q", tt.Texts())
	}
	a.cancelDictation()
	tt.Frame()
	a.remember(spoken{Text: "hello there", At: time.Now()})
	tt.Frame()
	if !tt.HasText("hello there") {
		t.Errorf("what was said: %q", tt.Texts())
	}
	click(t, tt, locales.GuideBack())
	if !tt.HasText(locales.GuideNext()) {
		t.Errorf("back with the model here: %q", tt.Texts())
	}
	click(t, tt, locales.GuideNext())
	click(t, tt, locales.GuideStart())
	if !tt.HasText(locales.StartFiles()) || !tt.HasText(a.stayNote()) {
		t.Errorf("after the guide: %q", tt.Texts())
	}
	if again := New(Host{Post: func(func()) {}}, Options{Models: models, Settings: settings}); again.guide.Peek() != guideDone {
		t.Error("the guide comes again")
	}
}

// The library offers the model chosen in the guide, also when its download
// failed, and the note that the app stays shows once.
func TestGuideKeepsTheChoice(t *testing.T) {
	a, tt, _, _ := startTester(t, Host{Languages: []string{"en-US"}})
	cohere := offers[1]
	click(t, tt, cohere.Label)
	click(t, tt, locales.GuideDownload())
	waitFor(t, tt, 5*time.Second, "failed download", func() bool { return a.fetches[cohere.Name].err.Peek() != "" })
	click(t, tt, locales.GuideStart())
	if !tt.HasText(locales.ModelDownloadButton(cohere.Label, kit.Size(cohere.size()))) || !tt.HasText(locales.ModelFailed(a.fetches[cohere.Name].err.Peek())) {
		t.Errorf("%q", tt.Texts())
	}
	// The window opened again.
	again := ui.NewTester(a.View, 900, 680)
	defer again.Close()
	again.Frame()
	if again.HasText(a.stayNote()) {
		t.Error("the note shows each time the window opens")
	}
}

// A model wanted again while its canceled download still ends is
// downloaded.
func TestDownloadAgainWhileCanceled(t *testing.T) {
	asked := make(chan struct{}, 4)
	a, tt, _, _ := startTester(t, Host{})
	a.o.Client = &http.Client{Transport: waiting(asked)}
	a.takeOffer(offers[0].Name)
	<-asked
	a.takeOffer(offers[1].Name)
	a.takeOffer(offers[0].Name)
	waitFor(t, tt, 5*time.Second, "the other download to end", func() bool { return !a.fetches[offers[1].Name].active.Peek() })
	time.Sleep(50 * time.Millisecond)
	tt.Frame()
	if !a.fetches[offers[0].Name].active.Peek() {
		t.Error("nothing downloads")
	}
	a.cancelDownload(offers[0])
	waitFor(t, tt, 5*time.Second, "the download to end", func() bool { return !a.fetches[offers[0].Name].active.Peek() })
}

// waiting is a network that says it was asked, and never answers.
type waiting chan struct{}

func (w waiting) RoundTrip(r *http.Request) (*http.Response, error) {
	w <- struct{}{}
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// Files the system hands to the app end the guide, too.
func TestOpenEndsGuide(t *testing.T) {
	a, tt, _, _ := startTester(t, Host{})
	media := filepath.Join(t.TempDir(), "lesson.mp4")
	os.WriteFile(media, []byte("x"), 0o644)
	a.Open([]string{media}, "")
	tt.Frame()
	if !tt.HasText("lesson.mp4") {
		t.Errorf("%q", tt.Texts())
	}
}

// Files chosen in the guide are queued, and end it.
func TestGuideTakesFiles(t *testing.T) {
	media := filepath.Join(t.TempDir(), "lesson.mp4")
	os.WriteFile(media, []byte("x"), 0o644)
	a, tt, _, _ := startTester(t, Host{PickFiles: func(string, string, []string) []string { return []string{media} }})
	a.guide.Set(guideTry)
	tt.Frame()
	click(t, tt, locales.GuidePick())
	if a.guide.Peek() != guideDone || !tt.HasText("lesson.mp4") {
		t.Errorf("%q", tt.Texts())
	}
}

func TestSuggest(t *testing.T) {
	for _, c := range []struct {
		languages []string
		want      []string
	}{
		{nil, []string{"Cohere Transcribe 2 Nano", "Cohere Transcribe 2"}},
		{[]string{"en", "fr"}, []string{"Cohere Transcribe 2 Nano", "Cohere Transcribe 2"}},
		{[]string{"en", "zh"}, []string{"Qwen3-ASR 0.6B", "Cohere Transcribe 2 Nano"}},
		{[]string{"zh", "hi"}, []string{"Qwen3-ASR 0.6B", "Qwen3-ASR 1.7B"}},
		{[]string{"en", "uk", "zh"}, []string{"TinyASR"}},
		{[]string{"no", "ckb"}, []string{"TinyASR"}},
	} {
		var got []string
		for _, o := range suggest(c.languages) {
			got = append(got, o.Label)
			for _, l := range c.languages {
				if !slices.Contains(o.Languages, l) {
					t.Errorf("%s does not hear %s", o.Label, l)
				}
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.languages, got)
		}
	}
}

// The library takes a drop at once after the guide is skipped, and gets
// its model in place.
func TestSkippedGuideOpensLibrary(t *testing.T) {
	a, tt, _, _ := startTester(t, Host{})
	click(t, tt, locales.GuideSkip())
	first := offers[0]
	for _, want := range []string{locales.StartFiles(), locales.StartRecording(), locales.NoModelsDetailFirst(), locales.ModelDownloadButton(first.Label, kit.Size(first.size())), locales.ModelsOther(), a.stayNote()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if a.page.Peek() != pageLibrary {
		t.Errorf("opens on %q", a.page.Peek())
	}

	// A download shows where it was asked for.
	f := a.fetches[first.Name]
	f.active.Set(true)
	f.progress.Set(0.37)
	tt.Frame()
	if a.page.Peek() != pageLibrary || !tt.HasText(first.Label) || !tt.HasText(locales.ModelDownloading(0.37)) || !tt.HasText(locales.ActionCancelDownload()) {
		t.Errorf("the download is not in place: %q", tt.Texts())
	}
	f.active.Set(false)
	f.err.Set("disk full")
	tt.Frame()
	if !tt.HasText(locales.ModelFailed("disk full")) || !tt.HasText(locales.ModelsOther()) {
		t.Errorf("a failed download: %q", tt.Texts())
	}

	// A file dropped meanwhile waits for the model.
	media := filepath.Join(t.TempDir(), "lesson.mp4")
	os.WriteFile(media, []byte("x"), 0o644)
	a.add([]string{media})
	tt.Frame()
	if !tt.HasText("lesson.mp4") || !tt.HasText(locales.StatusNoModel()) || !tt.HasText(locales.NoModelsTitle()) {
		t.Errorf("a waiting file: %q", tt.Texts())
	}
	if err := tt.Click(locales.ModelsOther()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page.Peek() != pageSettings {
		t.Errorf("Other models opens %q", a.page.Peek())
	}
}

// Settings asks for the microphone while the app lacks it, and nothing
// once it has it.
func TestDictateAsksForAccess(t *testing.T) {
	mic := false
	asked := 0
	a, tt, _, _ := startTester(t, Host{
		MicAllowed: func() bool { return mic },
		AllowMic: func(done func()) {
			asked++
			mic = true
			done()
		},
	})
	a.endGuide()
	a.page.Set(pageSettings)
	tt.Frame()
	if !tt.HasText(locales.AccessMic()) {
		t.Fatalf("%q", tt.Texts())
	}
	if err := tt.Click(locales.PasteAllow()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked != 1 || tt.HasText(locales.AccessMic()) {
		t.Errorf("asked %d times; %q", asked, tt.Texts())
	}
}

func TestSidebarFollowsThePage(t *testing.T) {
	a, tt, _, _ := startTester(t, Host{})
	a.endGuide()
	a.page.Set(pageSettings)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleTab, locales.PageSettings())
	if !ok {
		info, ok = tt.AccessNamed(locales.PageSettings())
	}
	if !ok || !info.Selected {
		t.Errorf("Settings is not marked in the sidebar: %+v", info)
	}
}

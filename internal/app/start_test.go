package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

// startTester shows the app as it first runs, over an empty models
// folder.
func startTester(t *testing.T, h Host) (*App, *ui.Tester, string, string) {
	models, settings := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
	var post func(func())
	h.Post = func(fn func()) { post(fn) }
	h.SetTheme = func(string) {}
	a := New(h, Options{Models: models, Settings: settings})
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

// The first run opens on the files, which take a drop at once and get
// their model in place, and says once that the app stays in the tray.
func TestFirstRunOpensOnFiles(t *testing.T) {
	a, tt, models, settings := startTester(t, Host{})
	first := offers[0]
	for _, want := range []string{locales.EmptyTitle(), locales.NoModelsDetailFirst(), locales.ModelDownloadButton(first.Label, kit.Size(first.Download.Size)), locales.ModelsOther(), a.stayNote()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if a.page.Peek() != pageFiles {
		t.Errorf("opens on %q", a.page.Peek())
	}
	b, _ := os.ReadFile(settings)
	if string(b) == "" || !New(Host{Post: func(func()) {}}, Options{Models: models, Settings: settings}).settings.Peek().TrayTold {
		t.Errorf("the tray note is not kept as told: %s", b)
	}

	// A download shows where it was asked for.
	f := a.fetches[first.Name]
	f.active.Set(true)
	f.progress.Set(0.37)
	tt.Frame()
	if a.page.Peek() != pageFiles || !tt.HasText(first.Label) || !tt.HasText(locales.ModelDownloading(0.37)) || !tt.HasText(locales.ActionCancelDownload()) {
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
	if !tt.HasText("lesson.mp4") || !tt.HasText(locales.StatusNoModel()) || !tt.HasText(locales.NoModelsTitle()) || !tt.HasText(locales.OptionOutputDetail()) {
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

// Dictate asks for the microphone while the app lacks it, and nothing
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
	a.page.Set(pageDictate)
	tt.Frame()
	if !tt.HasText(locales.AccessMic()) || !tt.HasText(locales.NoModelsDetailDictate()) {
		t.Fatalf("%q", tt.Texts())
	}
	if err := tt.Click(locales.PasteAllow()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked != 1 || tt.HasText(locales.AccessMic()) {
		t.Errorf("asked %d times; %q", asked, tt.Texts())
	}
	a.page.Set(pageFiles)
	tt.Frame()
	if tt.HasText(locales.AccessMic()) {
		t.Errorf("Files asks for the microphone: %q", tt.Texts())
	}
}

func TestSidebarFollowsThePage(t *testing.T) {
	a, tt, _, _ := startTester(t, Host{})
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

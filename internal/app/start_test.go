package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
	}, 900, 2000)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt, models, settings
}

func TestStartGuidesFirstRun(t *testing.T) {
	mic := false
	asked := 0
	a, tt, models, settings := startTester(t, Host{
		MicAllowed: func() bool { return mic },
		AllowMic: func(done func()) {
			asked++
			mic = true
			done()
		},
	})
	for _, want := range []string{locales.PageStart(), locales.StartModel(), locales.StartAllow(), locales.StartTry(), locales.DictateNoModel()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click(locales.PasteAllow()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked != 1 || !tt.HasText(locales.StartAllowed()) {
		t.Errorf("asked %d times; %q", asked, tt.Texts())
	}
	os.WriteFile(filepath.Join(models, offers[0].Name), []byte("x"), 0o644)
	a.refreshModels()
	tt.Frame()
	if tt.HasText(locales.DictateNoModel()) || !tt.HasText(locales.DictateHint(a.dict.shortcut.Peek().String())) {
		t.Errorf("no try with a model: %q", tt.Texts())
	}
	if err := tt.Click(locales.StartDone()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page.Peek() != pageFiles || tt.HasText(locales.PageStart()) {
		t.Errorf("page %q after Done: %q", a.page.Peek(), tt.Texts())
	}
	var set Settings
	b, _ := os.ReadFile(settings)
	if err := json.Unmarshal(b, &set); err != nil || !set.Welcomed {
		t.Errorf("settings %s: %v", b, err)
	}
	again := New(Host{Post: func(func()) {}}, Options{Models: models, Settings: settings})
	if again.page.Peek() != pageFiles {
		t.Errorf("the next run opens %q", again.page.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %v", e)
	}
}

func TestStartLeavesOutAccessGiven(t *testing.T) {
	_, tt, _, _ := startTester(t, Host{MicAllowed: func() bool { return true }})
	if tt.HasText(locales.StartAllow()) {
		t.Errorf("asks for access the app has: %q", tt.Texts())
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

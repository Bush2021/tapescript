package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/download"
	"tapescript/locales"
)

// plainTester shows the app with no models and no engine.
func plainTester(t *testing.T, h Host) (*App, *ui.Tester) {
	return plainTesterIn(t, t.TempDir(), h)
}

// plainTesterIn shows the app over the models folder dir, with no engine.
func plainTesterIn(t *testing.T, dir string, h Host) (*App, *ui.Tester) {
	var post func(func())
	h.Post = func(fn func()) { post(fn) }
	if h.SetTheme == nil {
		h.SetTheme = func(string) {}
	}
	a := New(h, Options{Models: dir, Settings: returning(t)})
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		a.View()
	}, 900, 680)
	t.Cleanup(tt.Close)
	return a, tt
}

// returning returns a settings file of a user who has run the app before.
func returning(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"trayTold": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenQueuesArguments(t *testing.T) {
	a, tt := plainTester(t, Host{})
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.mp3"), []byte("x"), 0o644)
	a.Open([]string{"-models", "elsewhere", "a.mp3"}, dir)
	tt.Frame()
	jobs := a.jobs.Peek()
	if len(jobs) != 1 || jobs[0].doc.source != filepath.Join(dir, "a.mp3") {
		t.Fatalf("jobs %v", jobs)
	}
}

func TestQuitAsksWhileBusy(t *testing.T) {
	quit, shown := 0, 0
	a, tt := plainTester(t, Host{Quit: func() { quit++ }, Show: func() { shown++ }})
	a.RequestQuit()
	if quit != 1 {
		t.Fatal("an idle app asked")
	}
	a.leaving = false
	j := newJob(1, newDocument("1", "a.mp3", time.Now()))
	j.status.Set(running)
	a.jobs.Set([]*job{j})
	tt.Frame()
	a.RequestQuit()
	tt.Frame()
	if quit != 1 || shown != 1 || !tt.HasText(locales.QuitTitle()) {
		t.Fatalf("quit %d, shown %d: %q", quit, shown, tt.Texts())
	}
	if err := tt.Click(locales.QuitKeep()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if quit != 1 || tt.HasText(locales.QuitTitle()) {
		t.Fatalf("kept: quit %d", quit)
	}
	a.RequestQuit()
	tt.Frame()
	if err := tt.Click(locales.QuitButton()); err != nil {
		t.Fatal(err)
	}
	if quit != 2 {
		t.Errorf("quit %d", quit)
	}
}

func TestOpenAtLogin(t *testing.T) {
	on := false
	a, tt := plainTester(t, Host{
		OpenAtLogin:    func() bool { return on },
		SetOpenAtLogin: func(v bool) error { on = v; return nil },
	})
	a.page.Set(pageSettings)
	tt.Resize(900, 2000)
	tt.Frame()
	if err := tt.Click(locales.LoginLabel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !on || !a.login.Peek() {
		t.Fatalf("on %v, shown %v", on, a.login.Peek())
	}
}

func TestSendTo(t *testing.T) {
	on, set := true, 0
	a, tt := plainTester(t, Host{
		SendTo:    func() bool { return on },
		SetSendTo: func(v bool) error { on = v; set++; return nil },
	})
	if set != 1 {
		t.Errorf("the shortcut was pointed at this executable %d times", set)
	}
	a.page.Set(pageSettings)
	tt.Resize(900, 2000)
	tt.Frame()
	if err := tt.Click(locales.SendToLabel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if on || a.sendTo.Peek() {
		t.Fatalf("on %v, shown %v", on, a.sendTo.Peek())
	}
}

// TestOffers asks the server of each model offered for its first byte,
// and checks the size it says, when OFFERS_TEST is set; with
// OFFERS_FETCH it downloads the first and checks its digest too.
func TestOffers(t *testing.T) {
	if os.Getenv("OFFERS_TEST") == "" {
		t.Skip("OFFERS_TEST is not set")
	}
	var files []part
	for _, o := range slices.Concat(offers, packOffers, []offer{tinyOffer(nil)}) {
		files = append(files, o.Files...)
	}
	for _, f := range files {
		req, _ := http.NewRequest(http.MethodGet, f.URL, nil)
		req.Header.Set("Range", "bytes=0-0")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		cr := resp.Header.Get("Content-Range")
		total, _ := strconv.ParseInt(cr[strings.LastIndex(cr, "/")+1:], 10, 64)
		if resp.StatusCode != http.StatusPartialContent || total != f.Size {
			t.Errorf("%s: %s, %q", f.Name, resp.Status, cr)
		}
	}
	if os.Getenv("OFFERS_FETCH") == "" {
		return
	}
	path := filepath.Join(t.TempDir(), offers[0].Name)
	if err := download.Fetch(context.Background(), http.DefaultClient, offers[0].Files[0].File, path, func(float64) {}); err != nil {
		t.Fatal(err)
	}
}

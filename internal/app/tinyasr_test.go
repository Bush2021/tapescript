package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tapescript/internal/download"
	"tapescript/internal/engine"
	"tapescript/locales"
)

// TinyASR's offers take the packs of the languages asked for, English from
// another language's pack where that has it.
func TestTinyOffer(t *testing.T) {
	for _, c := range []struct{ languages, packs string }{
		{"", "en-ru-uk"},
		{"en zh", "zh en-ru-uk"},
		{"es en it", "en-es-it-pt"},
		{"fa bn", "fa bn"},
	} {
		var got []string
		for _, f := range tinyOffer(strings.Fields(c.languages)).Files[len(tinyShared):] {
			got = append(got, strings.TrimSuffix(filepath.Base(f.Name), ".tzf.gz"))
		}
		if s := strings.Join(got, " "); s != c.packs {
			t.Errorf("%q: %q, not %q", c.languages, s, c.packs)
		}
	}
	for _, o := range append(slices.Clone(packOffers), tinyOffer(nil)) {
		for _, f := range slices.Concat(o.Shared, o.Files) {
			if f.Size == 0 || len(f.SHA256) != 64 {
				t.Errorf("%s has no size or digest", f.Name)
			}
		}
	}
}

// Packs come one by one, the files they share once, and TinyASR is a model
// once a pack and those are there; it goes with its last pack.
func TestPacks(t *testing.T) {
	var asked []string
	srv, fake := packServer(t)
	helpers := []part{fake(engine.TinyVAD), fake(engine.TinyLID)}
	models := t.TempDir()
	a, tt := plainTesterIn(t, models, Host{})
	client := srv.Client()
	a.o.Client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Path[1:])
		return client.Transport.RoundTrip(r)
	})}
	fetch := func(file string) {
		t.Helper()
		var last float64
		if err := a.fetchFiles(context.Background(), offer{Files: []part{fake(file)}, Shared: helpers}, models, func(p float64) {
			if p < last || p > 1 {
				t.Errorf("%s: progress %v after %v", file, p, last)
			}
			last = p
		}); err != nil || last != 1 {
			t.Fatalf("%s: %v, progress %v", file, err, last)
		}
		a.refreshModels()
		tt.Frame()
	}
	fetch("zh.tzf.gz")
	fetch("ja.tzf.gz")
	if want := []string{engine.TinyVAD, engine.TinyLID, "zh.tzf.gz", "ja.tzf.gz"}; !slices.Equal(asked, want) {
		t.Errorf("downloaded %q", asked)
	}
	if m := a.models.Peek(); len(m) != 1 || m[0] != (Model{tinyDir, "TinyASR", "zh.tzf.gz ja.tzf.gz"}) || a.modelLabel() != "TinyASR" {
		t.Errorf("models %+v", m)
	}
	waitFor(t, tt, 5*time.Second, "its languages", func() bool { return slices.Equal(a.info.Peek().Languages, []string{"zh", "ja"}) })

	a.page.Set(pageSettings)
	tt.Resize(900, 2400)
	tt.Frame()
	if !tt.HasText("中文 · 日本語") {
		t.Errorf("settings: %q", tt.Texts())
	}
	click(t, tt, locales.PacksChoose())
	if !tt.HasText(locales.PacksTitle()) || !tt.HasText("English · русский · українська") {
		t.Errorf("the packs: %q", tt.Texts())
	}
	click(t, tt, locales.PacksDone())

	a.deletePack(tinyDir + "/zh.tzf.gz")
	if m := a.models.Peek(); len(m) != 1 || m[0].Packs != "ja.tzf.gz" {
		t.Errorf("one deleted: %+v", m)
	}
	a.deletePack(tinyDir + "/ja.tzf.gz")
	if left, _ := os.ReadDir(models); len(left) > 0 || len(a.models.Peek()) > 0 {
		t.Errorf("all deleted: %v, %+v", left, a.models.Peek())
	}
}

// For a language only TinyASR hears, the guide gets it with the packs of
// all the languages chosen.
func TestGuideOffersTinyASR(t *testing.T) {
	asked := make(chan struct{}, 4)
	a, tt, _, _ := startTester(t, Host{Languages: []string{"uk-UA", "zh-CN"}})
	a.o.Client = &http.Client{Transport: waiting(asked)}
	if !tt.HasText("українська") || !tt.HasText("TinyASR") || tt.HasText(offers[2].Label) {
		t.Fatalf("%q", tt.Texts())
	}
	click(t, tt, locales.GuideDownload())
	<-asked
	if a.settings.Peek().Model != tinyDir || !a.fetches[tinyDir].active.Peek() {
		t.Errorf("model %q", a.settings.Peek().Model)
	}
	if o, _ := a.offerNamed(tinyDir); !slices.Equal(o.Languages, []string{"en", "ru", "uk", "zh"}) {
		t.Errorf("languages %q", o.Languages)
	}
	a.cancelDownload(offer{Name: tinyDir})
	waitFor(t, tt, 5*time.Second, "the download to end", func() bool { return !a.fetches[tinyDir].active.Peek() })
}

// TinyASR wanted with more packs while it downloads gets them too.
func TestMorePacksWhileDownloading(t *testing.T) {
	srv, fake := packServer(t)
	release := make(chan struct{})
	asked := make(chan string, 8)
	a, tt := plainTesterIn(t, t.TempDir(), Host{})
	client := srv.Client()
	a.o.Client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked <- r.URL.Path[1:]
		<-release
		return client.Transport.RoundTrip(r)
	})}
	uk, ja := fake("en-ru-uk.tzf.gz"), fake("ja.tzf.gz")
	a.download(offer{Name: tinyDir, Files: []part{uk}})
	<-asked
	a.download(offer{Name: tinyDir, Files: []part{uk, ja}})
	close(release)
	waitFor(t, tt, 5*time.Second, "the other pack", func() bool { return len(asked) > 0 })
	if got := <-asked; got != "ja.tzf.gz" {
		t.Errorf("then downloaded %s", got)
	}
	waitFor(t, tt, 5*time.Second, "the downloads to end", func() bool { return !a.fetches[tinyDir].active.Peek() })
	if n := len(asked); n > 0 {
		t.Errorf("%d more downloads", n)
	}
}

// A pack deleted while another downloads leaves the files both need.
func TestDeletePackWhileDownloading(t *testing.T) {
	models := t.TempDir()
	dir := filepath.Join(models, tinyDir)
	os.Mkdir(dir, 0o755)
	for _, f := range []string{engine.TinyVAD, engine.TinyLID, "zh.tzf.gz"} {
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644)
	}
	asked := make(chan struct{}, 4)
	a, tt := plainTesterIn(t, models, Host{})
	a.o.Client = &http.Client{Transport: waiting(asked)}
	ja := packOffers[slices.IndexFunc(packOffers, func(o offer) bool { return o.Name == tinyDir+"/ja.tzf.gz" })]
	a.download(ja)
	<-asked
	a.deletePack(tinyDir + "/zh.tzf.gz")
	for _, f := range []string{engine.TinyVAD, engine.TinyLID} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	a.cancelDownload(ja)
	waitFor(t, tt, 5*time.Second, "the download to end", func() bool { return !a.fetches[ja.Name].active.Peek() })
}

// The settings say why a pack did not come, and cancel the guide's
// download, with the dialog closed.
func TestPacksRow(t *testing.T) {
	a, tt := plainTesterIn(t, t.TempDir(), Host{})
	a.page.Set(pageSettings)
	tt.Resize(900, 2400)
	tt.Frame()
	a.o.Client = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("no network") })}
	a.download(packOffers[0])
	f := a.fetches[packOffers[0].Name]
	waitFor(t, tt, 5*time.Second, "the download to fail", func() bool { return f.err.Peek() != "" })
	if !tt.HasText(locales.ModelFailed(f.err.Peek())) {
		t.Errorf("no reason: %q", tt.Texts())
	}
	a.o.Client = &http.Client{Transport: waiting(make(chan struct{}, 4))}
	a.download(tinyOffer(nil))
	tt.Frame()
	click(t, tt, locales.ActionCancelDownload())
	waitFor(t, tt, 5*time.Second, "the download to end", func() bool { return !a.fetches[tinyDir].active.Peek() })
}

// The characters are chosen for Cantonese as for Mandarin.
func TestCantoneseCharacters(t *testing.T) {
	a, tt := plainTesterIn(t, t.TempDir(), Host{})
	a.page.Set(pageSettings)
	tt.Resize(900, 2400)
	for l, want := range map[string]bool{"yue": true, "zh": true, "ja": false} {
		a.info.Set(engine.Info{Languages: []string{l}})
		tt.Frame()
		if tt.HasText(locales.ChineseLabel()) != want {
			t.Errorf("%s: shown %v", l, !want)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// packServer serves files of TinyASR that hold their own path.
func packServer(t *testing.T) (*httptest.Server, func(file string) part) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.URL.Path)) }))
	t.Cleanup(srv.Close)
	return srv, func(file string) part {
		sum := sha256.Sum256([]byte("/" + file))
		return part{tinyDir + "/" + file, download.File{URL: srv.URL + "/" + file, Size: int64(len(file) + 1), SHA256: hex.EncodeToString(sum[:])}}
	}
}

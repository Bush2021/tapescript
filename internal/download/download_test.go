package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func serve(body []byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m.gguf", time.Time{}, strings.NewReader(string(body)))
	}))
}

func file(url string, body []byte) File {
	sum := sha256.Sum256(body)
	return File{URL: url, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}
}

func TestFetchResumes(t *testing.T) {
	body := []byte(strings.Repeat("model bytes ", 100000))
	srv := serve(body)
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(path+".part", body[:5000], 0o644)
	var last float64
	if err := Fetch(context.Background(), srv.Client(), file(srv.URL, body), path, func(p float64) { last = p }); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(body) || last != 1 {
		t.Errorf("%d bytes, progress %v", len(got), last)
	}
	if _, err := os.Stat(path + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Error("the part is left")
	}
}

func TestFetchRejectsCorrupt(t *testing.T) {
	body := []byte("not the model")
	srv := serve(body)
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "m.gguf")
	f := file(srv.URL, body)
	f.SHA256 = strings.Repeat("0", 64)
	if err := Fetch(context.Background(), srv.Client(), f, path, func(float64) {}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("err %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 0 {
		t.Errorf("left %d files", len(entries))
	}
}

func TestFetchStoppedKeepsPart(t *testing.T) {
	body := []byte(strings.Repeat("x", 1<<22))
	srv := serve(body)
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "m.gguf")
	ctx, cancel := context.WithCancel(context.Background())
	err := Fetch(ctx, srv.Client(), file(srv.URL, body), path, func(p float64) {
		if p > 0.2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if st, err := os.Stat(path + ".part"); err != nil || st.Size() == 0 {
		t.Errorf("no part kept: %v", err)
	}
}

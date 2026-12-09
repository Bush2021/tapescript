// Command runtime puts transcribe.cpp's prebuilt library for a platform
// into resources/<platform>/transcribe, which the app ships. Run it from
// the module's root: go run ./scripts/runtime -platform darwin-arm64
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const version = "0.6.0"

// builds are the release's archives for each platform, with their SHA-256.
var builds = map[string]struct{ name, sha256 string }{
	"windows-amd64": {"windows-x86_64-cpu-vulkan", "d30604227513b5b6545544940806379b5d4e2349efd47265d4db6611cdab453f"},
	"darwin-arm64":  {"macos-arm64-metal", "fd0449374270bf29e38669dbb503d9ab646b0ee6f04a6fff208f2e76c41bde2a"},
	"darwin-amd64":  {"macos-x86_64-cpu", "0b5382a82b973c6d2bed58a6fb309af0eb863fc3296a220d5f548dc2c7c3967f"},
}

func main() {
	platform := flag.String("platform", runtime.GOOS+"-"+runtime.GOARCH, "windows-amd64, darwin-arm64 or darwin-amd64")
	flag.Parse()
	log.SetFlags(0)
	b, ok := builds[*platform]
	if !ok {
		log.Fatalf("no transcribe.cpp build for %s", *platform)
	}
	if err := fetch(b.name, b.sha256, filepath.Join("resources", *platform, "transcribe")); err != nil {
		log.Fatal(err)
	}
}

func fetch(name, sum, dest string) error {
	archive := "transcribe-native-" + version + "-" + name + ".tar.gz"
	resp, err := http.Get("https://github.com/handy-computer/transcribe.cpp/releases/download/v" + version + "/" + archive)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", archive, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
		return fmt.Errorf("%s has SHA-256 %x, not %s", archive, got, sum)
	}
	// Unpack beside dest, then swap it in, so that a failure leaves the old
	// library whole.
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".transcribe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := untar(data, tmp, "transcribe-native-"+name+"/"); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// untar writes the files under prefix in the gzipped tar data into dir.
func untar(data []byte, dir, prefix string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		rel, ok := strings.CutPrefix(h.Name, prefix)
		if !ok || rel == "" {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if !strings.HasPrefix(path, filepath.Clean(dir)+string(filepath.Separator)) {
			return fmt.Errorf("%s leaves the archive's folder", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, h.FileInfo().Mode().Perm()|0o200)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		}
	}
}

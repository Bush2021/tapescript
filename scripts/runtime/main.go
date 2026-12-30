// Command runtime puts the speech libraries for a platform into
// resources/<platform>/transcribe, which the app ships: transcribe.cpp's,
// prebuilt, and TinyASR's, built here with Rust and git. Run it from the
// module's root: go run ./scripts/runtime -platform darwin-arm64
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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const version = "0.6.0"

// tinyCommit is the commit of github.com/dkaraush/tinyasr to build.
const tinyCommit = "c2e03f26442ab2e4b9e14c3919a85eede2f86d84"

// builds are, for each platform, the release's archive with its SHA-256,
// and what TinyASR is built for and as. The app isn't shipped for Linux:
// its tests with real models are.
var builds = map[string]struct{ name, sha256, target, library string }{
	"windows-amd64": {"windows-x86_64-cpu-vulkan", "d30604227513b5b6545544940806379b5d4e2349efd47265d4db6611cdab453f", "x86_64-pc-windows-msvc", "tinyasr.dll"},
	"darwin-arm64":  {"macos-arm64-metal", "fd0449374270bf29e38669dbb503d9ab646b0ee6f04a6fff208f2e76c41bde2a", "aarch64-apple-darwin", "libtinyasr.dylib"},
	"darwin-amd64":  {"macos-x86_64-cpu", "0b5382a82b973c6d2bed58a6fb309af0eb863fc3296a220d5f548dc2c7c3967f", "x86_64-apple-darwin", "libtinyasr.dylib"},
	"linux-amd64":   {"linux-x86_64-cpu-vulkan", "6c5825c73f98f7413c66450fabb31e9c3213434f9491356aa78e09ea8964da6d", "x86_64-unknown-linux-gnu", "libtinyasr.so"},
}

func main() {
	platform := flag.String("platform", runtime.GOOS+"-"+runtime.GOARCH, "windows-amd64, darwin-arm64, darwin-amd64 or linux-amd64")
	flag.Parse()
	log.SetFlags(0)
	b, ok := builds[*platform]
	if !ok {
		log.Fatalf("no speech libraries for %s", *platform)
	}
	dest := filepath.Join("resources", *platform, "transcribe")
	// Unpack and build beside dest, then swap it in, so that a failure
	// leaves the old libraries whole.
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		log.Fatal(err)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".transcribe-")
	if err != nil {
		log.Fatal(err)
	}
	err = fetch(b.name, b.sha256, tmp)
	if err == nil {
		err = buildTiny(b.target, b.library, tmp)
	}
	if err == nil {
		err = os.RemoveAll(dest)
	}
	if err == nil {
		err = os.Rename(tmp, dest)
	}
	if err != nil {
		os.RemoveAll(tmp)
		log.Fatal(err)
	}
}

// buildTiny builds TinyASR's library for a Rust target into dir, and puts
// its license into licenses/tinyasr there.
func buildTiny(target, library, dir string) error {
	src, err := os.MkdirTemp("", "tinyasr-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)
	run := func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = src
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if strings.HasSuffix(target, "-msvc") {
			// Windows doesn't come with Visual C++'s runtime.
			cmd.Env = append(os.Environ(), "RUSTFLAGS=-C target-feature=+crt-static")
		}
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("building TinyASR: %s %s: %w", name, args[0], err)
		}
		return nil
	}
	// The repository holds gigabytes of models: take only the code.
	for _, args := range [][]string{
		{"git", "init", "-q"},
		{"git", "remote", "add", "origin", "https://github.com/dkaraush/tinyasr"},
		{"git", "sparse-checkout", "set", "--no-cone", "/Cargo.toml", "/LICENSE", "/src/"},
		{"git", "fetch", "-q", "--depth=1", "--filter=blob:none", "origin", tinyCommit},
		{"git", "checkout", "-q", "FETCH_HEAD"},
		{"rustup", "target", "add", target},
		{"cargo", "rustc", "--release", "--features", "c-api", "--crate-type", "cdylib", "--target", target},
	} {
		if err := run(args[0], args[1:]...); err != nil {
			return err
		}
	}
	for from, to := range map[string]string{
		filepath.Join("target", target, "release", library): library,
		"LICENSE": filepath.Join("licenses", "tinyasr", "LICENSE"),
	} {
		b, err := os.ReadFile(filepath.Join(src, from))
		if err != nil {
			return err
		}
		to = filepath.Join(dir, to)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, b, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// fetch unpacks transcribe.cpp's archive of the name into dir.
func fetch(name, sum, dir string) error {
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
	return untar(data, dir, "transcribe-native-"+name+"/")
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

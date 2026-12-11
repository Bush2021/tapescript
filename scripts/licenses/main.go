// Command licenses writes resources/licenses.txt, the licenses of what
// the app ships: Go, the Go modules and Rust crates built into it, and
// transcribe.cpp. Run it from the module's root after changing a
// dependency.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The systems the app is built for, as Go and Rust name them.
var targets = []struct{ goos, goarch, rust string }{
	{"windows", "amd64", "x86_64-pc-windows-msvc"},
	{"darwin", "arm64", "aarch64-apple-darwin"},
	{"darwin", "amd64", "x86_64-apple-darwin"},
}

const crates = "internal/mic/rust/Cargo.toml"

// licenseFile matches the files that hold a license or its notices.
var licenseFile = regexp.MustCompile(`(?i)^(un)?(licen[cs]e|copying|notice)([-._].*)?$`)

type part struct{ name, license, dir string }

func main() {
	var parts []part
	goroot, err := output("go", "env", "GOROOT")
	if err != nil {
		log.Fatal(err)
	}
	parts = append(parts, part{name: "Go", dir: strings.TrimSpace(goroot)})
	parts = append(parts, goModules()...)
	parts = append(parts, rustCrates()...)
	parts = append(parts, part{name: "OpenCC dictionaries", dir: filepath.Join("internal", "hanzi", "data")})
	runtime := filepath.Join("resources", "windows-amd64", "transcribe", "licenses")
	parts = append(parts, part{name: "transcribe.cpp", dir: runtime})
	filepath.WalkDir(runtime, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != runtime && len(licenses(path)) > 0 {
			rel, _ := filepath.Rel(runtime, path)
			parts = append(parts, part{name: "transcribe.cpp: " + filepath.ToSlash(rel), dir: path})
		}
		return nil
	})

	var b bytes.Buffer
	b.WriteString("Tapescript is built with the software below, under these licenses.\n")
	// The full texts of licenses that crates name without shipping them.
	var apache string
	var named []string
	for _, p := range parts {
		texts := licenses(p.dir)
		fmt.Fprintf(&b, "\n\n==== %s ====\n", p.name)
		if p.license != "" {
			fmt.Fprintf(&b, "License: %s\n", p.license)
		}
		if len(texts) == 0 {
			if p.license == "" {
				b.WriteString("No license file.\n")
			}
			named = append(named, p.license)
		}
		for _, t := range texts {
			if apache == "" && strings.Contains(t, "Version 2.0, January 2004") && !strings.Contains(t, "MIT") {
				apache = t
			}
			b.WriteString("\n")
			b.WriteString(strings.TrimSpace(t))
			b.WriteString("\n")
		}
	}
	if slices.ContainsFunc(named, func(l string) bool { return strings.Contains(l, "Apache-2.0") }) {
		if apache == "" {
			log.Fatal("no text of Apache-2.0 to give the crates that name it")
		}
		fmt.Fprintf(&b, "\n\n==== Apache-2.0 ====\n\n%s\n", strings.TrimSpace(apache))
	}
	if slices.ContainsFunc(named, func(l string) bool { return strings.Contains(l, "MIT") }) {
		fmt.Fprintf(&b, "\n\n==== MIT ====\n\n%s\n", mit)
	}
	if err := os.WriteFile(filepath.Join("resources", "licenses.txt"), b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

// goModules are the modules of the packages the app builds from, on any
// of its systems.
func goModules() []part {
	seen := map[string]part{}
	for _, t := range targets {
		cmd := exec.Command("go", "list", "-deps", "-tags", "mygo_nowebview", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
		cmd.Env = append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			log.Fatalf("go list for %s: %v", t.goos, err)
		}
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			name, dir, ok := strings.Cut(sc.Text(), "\t")
			if ok {
				seen[name] = part{name: name, dir: dir}
			}
		}
	}
	return sorted(seen)
}

// rustCrates are the crates of the microphone's library, on any of the
// app's systems.
func rustCrates() []part {
	type meta struct {
		Packages []struct {
			ID, Name, Version, License string
			ManifestPath               string `json:"manifest_path"`
			Source                     *string
		}
		Resolve struct{ Nodes []struct{ ID string } }
	}
	seen := map[string]part{}
	for _, t := range targets {
		out, err := output("cargo", "metadata", "--format-version", "1", "--locked", "--manifest-path", crates, "--filter-platform", t.rust)
		if err != nil {
			log.Fatalf("cargo metadata for %s: %v", t.rust, err)
		}
		var m meta
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			log.Fatal(err)
		}
		used := map[string]bool{}
		for _, n := range m.Resolve.Nodes {
			used[n.ID] = true
		}
		for _, p := range m.Packages {
			// The app's own crate has no source.
			if p.Source == nil || !used[p.ID] {
				continue
			}
			name := p.Name + " " + p.Version
			seen[name] = part{name: name, license: p.License, dir: filepath.Dir(p.ManifestPath)}
		}
	}
	return sorted(seen)
}

func sorted(m map[string]part) []part {
	var out []part
	for _, p := range m {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b part) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return out
}

// licenses reads the license files in dir.
func licenses(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() || !licenseFile.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		// Some ship with Windows line ends, which would make the list
		// differ by where it was written.
		if err == nil {
			out = append(out, strings.ReplaceAll(string(b), "\r\n", "\n"))
		}
	}
	return out
}

func output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return string(out), err
}

// mit is the MIT license, for the crates that name it without shipping
// it; their authors hold the copyright.
const mit = `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`

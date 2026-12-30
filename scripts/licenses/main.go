// Command licenses writes resources/licenses.txt, the licenses of what
// the app ships: Go, the Go modules built into it, and the speech
// libraries, which scripts/runtime puts there for this system first. Run
// it from the module's root after changing a dependency.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// The systems the app is built for.
var targets = []struct{ goos, goarch string }{
	{"windows", "amd64"},
	{"darwin", "arm64"},
	{"darwin", "amd64"},
}

// licenseFile matches the files that hold a license or its notices.
var licenseFile = regexp.MustCompile(`(?i)^(un)?(licen[cs]e|copying|notice)([-._].*)?$`)

type part struct{ name, dir string }

func main() {
	var parts []part
	goroot, err := output("go", "env", "GOROOT")
	if err != nil {
		log.Fatal(err)
	}
	parts = append(parts, part{name: "Go", dir: strings.TrimSpace(goroot)})
	parts = append(parts, goModules()...)
	parts = append(parts, part{name: "OpenCC dictionaries", dir: filepath.Join("internal", "hanzi", "data")})
	// The same for every system.
	speech := filepath.Join("resources", runtime.GOOS+"-"+runtime.GOARCH, "transcribe", "licenses")
	tiny := filepath.Join(speech, "tinyasr")
	for _, dir := range []string{speech, tiny} {
		if len(licenses(dir)) == 0 {
			log.Fatalf("no license in %s: run go run ./scripts/runtime first", dir)
		}
	}
	parts = append(parts, part{name: "TinyASR", dir: tiny}, part{name: "transcribe.cpp", dir: speech})
	filepath.WalkDir(speech, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != speech && path != tiny && len(licenses(path)) > 0 {
			rel, _ := filepath.Rel(speech, path)
			parts = append(parts, part{name: "transcribe.cpp: " + filepath.ToSlash(rel), dir: path})
		}
		return nil
	})

	var b bytes.Buffer
	b.WriteString("Tapescript is built with the software below, under these licenses.\n")
	for _, p := range parts {
		texts := licenses(p.dir)
		fmt.Fprintf(&b, "\n\n==== %s ====\n", p.name)
		if len(texts) == 0 {
			b.WriteString("No license file.\n")
		}
		for _, t := range texts {
			b.WriteString("\n")
			b.WriteString(strings.TrimSpace(t))
			b.WriteString("\n")
		}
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

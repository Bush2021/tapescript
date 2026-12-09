//go:build darwin || linux

package engine

import (
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

func openLibrary(dir string) (uintptr, error) {
	name := "libtranscribe.so"
	if runtime.GOOS == "darwin" {
		name = "libtranscribe.dylib"
	}
	return purego.Dlopen(filepath.Join(dir, name), purego.RTLD_NOW|purego.RTLD_LOCAL)
}

func symbol(lib uintptr, name string) (uintptr, error) { return purego.Dlsym(lib, name) }

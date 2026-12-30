//go:build darwin || linux

package engine

import (
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

// openLibrary loads the library of the name in dir.
func openLibrary(dir, name string) (uintptr, error) {
	ext := ".so"
	if runtime.GOOS == "darwin" {
		ext = ".dylib"
	}
	return purego.Dlopen(filepath.Join(dir, "lib"+name+ext), purego.RTLD_NOW|purego.RTLD_LOCAL)
}

func symbol(lib uintptr, name string) (uintptr, error) { return purego.Dlsym(lib, name) }

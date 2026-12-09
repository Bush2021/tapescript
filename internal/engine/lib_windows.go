package engine

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// openLibrary loads transcribe.dll with the directory it is in searched
// for its own libraries, the ggml backends.
func openLibrary(dir string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(filepath.Join(dir, "transcribe.dll"), 0,
		windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS)
	return uintptr(h), err
}

func symbol(lib uintptr, name string) (uintptr, error) {
	return windows.GetProcAddress(windows.Handle(lib), name)
}

package engine

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// openLibrary loads the library of the name in dir, which is searched for
// its own libraries too, as transcribe.cpp's ggml backends.
func openLibrary(dir, name string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(filepath.Join(dir, name+".dll"), 0,
		windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS)
	return uintptr(h), err
}

func symbol(lib uintptr, name string) (uintptr, error) {
	return windows.GetProcAddress(windows.Handle(lib), name)
}

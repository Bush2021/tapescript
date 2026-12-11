package app

import (
	"syscall"
	"testing"
)

// holdFile opens path as a program that shares it with no one, as a
// virus scanner may at login, and returns what lets it go.
func holdFile(t *testing.T, path string) func() {
	name, _ := syscall.UTF16PtrFromString(path)
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { syscall.CloseHandle(h) }
}

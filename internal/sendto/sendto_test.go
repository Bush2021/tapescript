//go:build windows

package sendto

import (
	"os"
	"testing"
)

// TestShortcut adds and removes a shortcut in the real Send to menu when
// SENDTO_TEST is set.
func TestShortcut(t *testing.T) {
	if os.Getenv("SENDTO_TEST") == "" {
		t.Skip("SENDTO_TEST is not set")
	}
	const name = "sendto-test-shortcut"
	if err := Enable(name); err != nil {
		t.Fatal(err)
	}
	if !Enabled(name) {
		t.Error("no shortcut after Enable")
	}
	p, _ := path(name)
	st, err := os.Stat(p)
	if err != nil || st.Size() == 0 {
		t.Errorf("shortcut: %v", err)
	}
	if err := Disable(name); err != nil {
		t.Fatal(err)
	}
	if Enabled(name) {
		t.Error("shortcut left after Disable")
	}
}

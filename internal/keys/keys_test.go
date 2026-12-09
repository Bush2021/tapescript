package keys

import (
	"runtime"
	"testing"
)

func TestHeld(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("reads the keyboard on Windows only")
	}
	for _, acc := range []string{"Ctrl+Alt+Space", "Alt+F9", "Ctrl+Shift+d", "Ctrl+K", "Ctrl+Num5"} {
		h := Held(acc)
		if h == nil {
			t.Errorf("%s: no key", acc)
			continue
		}
		h()
	}
	if Held("Ctrl+Nothing") != nil {
		t.Error("an unknown key is held")
	}
}

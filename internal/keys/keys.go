// Package keys tells whether a key is held down, in any program.
package keys

import "strings"

// Held returns what reports whether the key of an accelerator, such as
// "Ctrl+Alt+Space", is held down, or nil where it cannot tell.
func Held(accelerator string) func() bool {
	parts := strings.Split(accelerator, "+")
	key := parts[len(parts)-1]
	if key == "" && len(parts) > 1 {
		key = "+"
	}
	return held(key)
}

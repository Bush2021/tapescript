// Package paste types text into the program in front, through the
// clipboard, which it then puts back as it was, or key by key.
package paste

import "errors"

// ErrElevated means the program in front runs as administrator, and
// Windows drops the keys that a program without those rights sends it.
var ErrElevated = errors.New("paste: the program in front runs as administrator")

// ErrNoAccess means macOS has not let the app press keys for the user:
// it needs the Accessibility permission.
var ErrNoAccess = errors.New("paste: the app may not press keys")

// ErrMoved means another window came in front before the keys went, and
// nothing was typed.
var ErrMoved = errors.New("paste: another window is in front")

// Method is how the text gets into the program.
type Method int

const (
	// CtrlV pastes with Ctrl+V, Cmd+V on macOS.
	CtrlV Method = iota
	// ShiftInsert pastes with Shift+Insert, which terminals take on
	// Windows.
	ShiftInsert
	// Type presses a key for each character, for programs that take no
	// paste. The clipboard is left alone.
	Type
)

// Options say how to type the text.
type Options struct {
	Method Method
	// Keep leaves the text on the clipboard as if the user had copied
	// it, instead of putting back what the clipboard held.
	Keep bool
	// Enter presses Enter after the text.
	Enter bool
	// Target, when not 0, is the window that must still be in front as
	// the keys go. Windows checks it after waiting for the user to lift
	// the modifiers of the shortcut.
	Target uint64
}

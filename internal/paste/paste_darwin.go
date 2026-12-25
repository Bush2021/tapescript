package paste

import (
	"log"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

const (
	keyV        = 9        // kVK_ANSI_V
	keyReturn   = 36       // kVK_Return
	flagCommand = 0x100000 // kCGEventFlagMaskCommand
	hidEventTap = 0        // kCGHIDEventTap
	// How long the program in front has to read the clipboard after
	// Cmd+V, before it is put back.
	pasteWait = 400 * time.Millisecond
)

var (
	loadOnce sync.Once
	loadErr  error

	axIsProcessTrusted    func() bool
	cgEventCreateKeyboard func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags       func(event uintptr, flags uint64)
	cgEventSetUnicode     func(event uintptr, n uint64, chars *uint16)
	cgEventPost           func(tap uint32, event uintptr)
	cfRelease             func(ref uintptr)
)

func load() error {
	loadOnce.Do(func() {
		const rtld = purego.RTLD_NOW | purego.RTLD_GLOBAL
		ax, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", rtld)
		if err != nil {
			loadErr = err
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", rtld)
		if err != nil {
			loadErr = err
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", rtld)
		if err != nil {
			loadErr = err
			return
		}
		purego.RegisterLibFunc(&axIsProcessTrusted, ax, "AXIsProcessTrusted")
		purego.RegisterLibFunc(&cgEventCreateKeyboard, cg, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlags, cg, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventSetUnicode, cg, "CGEventKeyboardSetUnicodeString")
		purego.RegisterLibFunc(&cgEventPost, cg, "CGEventPost")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	})
	return loadErr
}

// Front is the process of the app in front, which has the keyboard.
func Front() uint64 {
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	app := ws.Send(objc.RegisterName("frontmostApplication"))
	if app == 0 {
		return 0
	}
	return uint64(objc.Send[int32](app, objc.RegisterName("processIdentifier")))
}

// Text types text into the program in front: it puts the text on the
// clipboard and presses Cmd+V, or presses keys that carry the text. Unless
// o.Keep, a pasted text is concealed from clipboard managers and what the
// clipboard held is put back.
func Text(text string, o Options) error {
	if err := load(); err != nil {
		return err
	}
	if !axIsProcessTrusted() {
		if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
			return err
		}
		return ErrNoAccess
	}
	if o.Method == Type {
		typeText(text)
		enter(o)
		if o.Keep {
			if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
				log.Printf("clipboard: not kept: %v", err)
			}
		}
		return nil
	}
	if o.Keep {
		if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
			return err
		}
		press(keyV, flagCommand)
		enter(o)
		return nil
	}
	backup, err := mygo.Clipboard.Read()
	if err != nil {
		return err
	}
	if err := mygo.Clipboard.Write(transfer.TextData(text), mygo.ClipboardOptions{Concealed: true}); err != nil {
		return err
	}
	press(keyV, flagCommand)
	time.Sleep(pasteWait)
	// Unless the user copied something meanwhile.
	if mygo.Clipboard.ReadText() == text {
		err = mygo.Clipboard.Write(backup)
	}
	enter(o)
	return err
}

// enter presses Enter if o asks for it, once the text is in.
func enter(o Options) {
	if o.Enter {
		press(keyReturn, 0)
	}
}

func press(key uint16, flags uint64) {
	for _, down := range []bool{true, false} {
		ev := cgEventCreateKeyboard(0, key, down)
		// The flags of the event, not the keys the user still holds, are
		// what the program reads.
		cgEventSetFlags(ev, flags)
		cgEventPost(hidEventTap, ev)
		cfRelease(ev)
	}
}

// typeText presses keys that carry the text, a few characters each, as
// macOS takes at most 20 UTF-16 units an event.
func typeText(text string) {
	u := utf16.Encode([]rune(text))
	for len(u) > 0 {
		n := min(len(u), 20)
		// A surrogate pair stays in one event.
		if n < len(u) && utf16.IsSurrogate(rune(u[n-1])) && u[n-1] < 0xDC00 {
			n--
		}
		for _, down := range []bool{true, false} {
			ev := cgEventCreateKeyboard(0, 0, down)
			cgEventSetFlags(ev, 0)
			cgEventSetUnicode(ev, uint64(n), &u[0])
			cgEventPost(hidEventTap, ev)
			cfRelease(ev)
		}
		u = u[n:]
	}
}

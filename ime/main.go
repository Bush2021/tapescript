//go:build windows

// Ime logs the WM_KEYDOWN a MyGo window gets for Ctrl chords while Microsoft
// Pinyin is on, and which of them reach ui.Shortcut.
package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	imm32      = syscall.NewLazyDLL("imm32.dll")
	sendInput  = user32.NewProc("SendInput")
	getFocus   = user32.NewProc("GetFocus")
	setLong    = user32.NewProc("SetWindowLongPtrW")
	callProc   = user32.NewProc("CallWindowProcW")
	loadKL     = user32.NewProc("LoadKeyboardLayoutW")
	activateKL = user32.NewProc("ActivateKeyboardLayout")
	getKL      = user32.NewProc("GetKeyboardLayout")
	foreground = user32.NewProc("SetForegroundWindow")
	getFore    = user32.NewProc("GetForegroundWindow")
	getCtx     = imm32.NewProc("ImmGetContext")
	getOpen    = imm32.NewProc("ImmGetOpenStatus")
	setOpen    = imm32.NewProc("ImmSetOpenStatus")
	getConv    = imm32.NewProc("ImmGetConversionStatus")
	setConv    = imm32.NewProc("ImmSetConversionStatus")
	old        uintptr
)

type input struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

var mapVK = user32.NewProc("MapVirtualKeyW")

func key(vk uint16, up bool) {
	sc, _, _ := mapVK.Call(uintptr(vk), 0)
	in := input{typ: 1, vk: vk, scan: uint16(sc)}
	if up {
		in.flags = 2
	}
	sendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	time.Sleep(40 * time.Millisecond)
}

func chord(keys ...uint16) {
	for _, k := range keys {
		key(k, false)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		key(keys[i], true)
	}
	time.Sleep(300 * time.Millisecond)
}

func main() {
	text := ui.NewSignal("")
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "ime-probe", Width: 500, Height: 300, Content: ui.View(func() {
			ui.Shortcut(ui.Cmd, ui.KeyK, func() { fmt.Println("      shortcut Ctrl+K ran") })
			ui.Shortcut(ui.Cmd, ui.KeyN, func() { fmt.Println("      shortcut Ctrl+N ran") })
			ui.Shortcut(ui.Cmd, ui.KeyPeriod, func() { fmt.Println("      shortcut Ctrl+. ran") })
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyF, func() { fmt.Println("      shortcut Ctrl+Shift+F ran") })
			ui.TextInput(text).AutoFocus()
		})})
		go run(w, text)
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
}

func onMain(w *mygo.Window, fn func()) {
	done := make(chan bool)
	w.Update(func() { fn(); close(done) })
	<-done
}

func run(w *mygo.Window, text *ui.Signal[string]) {
	time.Sleep(2 * time.Second)
	w.Focus()
	time.Sleep(time.Second)
	onMain(w, func() {
		h, _, _ := getFocus.Call()
		f, _, _ := getFore.Call()
		fmt.Printf("focus %#x foreground %#x\n", h, f)
		p, _ := syscall.UTF16PtrFromString("00000804")
		kl, _, _ := loadKL.Call(uintptr(unsafe.Pointer(p)), 1)
		activateKL.Call(kl, 0)
		now, _, _ := getKL.Call(0)
		fmt.Printf("layout loaded %#x active %#x\n", kl, now)
		old, _, _ = setLong.Call(h, ^uintptr(3), syscall.NewCallback(func(h, m, wp, lp uintptr) uintptr {
			switch m {
			case 0x100, 0x104:
				fmt.Printf("    WM_KEYDOWN vk=%#x scan=%#x\n", wp, lp>>16&0xff)
			case 0x10d:
				fmt.Println("    WM_IME_STARTCOMPOSITION")
			case 0x10e:
				fmt.Println("    WM_IME_ENDCOMPOSITION")
			}
			r, _, _ := callProc.Call(old, h, m, wp, lp)
			return r
		}))
	})
	time.Sleep(3 * time.Second)
	status := func() {
		onMain(w, func() {
			h, _, _ := getFocus.Call()
			c, _, _ := getCtx.Call(h)
			o, _, _ := getOpen.Call(c)
			var conv, sent uint32
			getConv.Call(c, uintptr(unsafe.Pointer(&conv)), uintptr(unsafe.Pointer(&sent)))
			fmt.Printf("  IME context %#x open=%d conversion=%#x text=%q\n", c, o, conv, text.Peek())
		})
	}
	status()
	onMain(w, func() {
		h, _, _ := getFocus.Call()
		c, _, _ := getCtx.Call(h)
		setOpen.Call(c, 1)
		setConv.Call(c, 1, 0)
	})
	status()
	do := func(name string, keys ...uint16) { fmt.Println(name); chord(keys...) }
	const ctrl, shift = 0x11, 0x10
	fmt.Println("== is Pinyin composing? type n, i")
	do("n", 'N')
	do("i", 'I')
	status()
	do("Escape", 0x1B)
	status()
	fmt.Println("== chords, idle")
	do("Ctrl+K", ctrl, 'K')
	do("Ctrl+N", ctrl, 'N')
	do("Ctrl+.", ctrl, 0xBE)
	do("Ctrl+Shift+F", ctrl, shift, 'F')
	fmt.Println("== chords, while composing")
	do("n", 'N')
	do("Ctrl+K", ctrl, 'K')
	do("Ctrl+N", ctrl, 'N')
	status()
	do("Escape", 0x1B)
	os.Exit(0)
}

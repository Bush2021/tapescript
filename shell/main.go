//go:build windows

// Shell measures how long a window stops answering while mygo.Shell opens
// something, called from a goroutine.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	findWindow   = user32.NewProc("FindWindowW")
	sendTimeout  = user32.NewProc("SendMessageTimeoutW")
	isHung       = user32.NewProc("IsHungAppWindow")
	enumWindows  = user32.NewProc("EnumWindows")
	getText      = user32.NewProc("GetWindowTextW")
	getClass     = user32.NewProc("GetClassNameW")
	isVisible    = user32.NewProc("IsWindowVisible")
	getWindowPID = user32.NewProc("GetWindowThreadProcessId")
)

func u16(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

func ownWindows() (out []string) {
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		getWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if v, _, _ := isVisible.Call(h); v != 0 && int(pid) == os.Getpid() {
			t, c := make([]uint16, 200), make([]uint16, 200)
			getText.Call(h, uintptr(unsafe.Pointer(&t[0])), 200)
			getClass.Call(h, uintptr(unsafe.Pointer(&c[0])), 200)
			out = append(out, fmt.Sprintf("%s %q", syscall.UTF16ToString(c), syscall.UTF16ToString(t)))
		}
		return 1
	})
	enumWindows.Call(cb, 0)
	return out
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "probe-window", Width: 400, Height: 300, Content: ui.View(func() { ui.Text("probe") })})
		go run()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
}

func run() {
	time.Sleep(3 * time.Second)
	hwnd, _, _ := findWindow.Call(0, u16("probe-window"))
	fmt.Printf("window %#x\n", hwnd)
	var last atomic.Int64 // the last time the window answered
	var hung atomic.Bool
	last.Store(time.Now().UnixNano())
	go func() {
		for {
			var r uintptr
			ok, _, _ := sendTimeout.Call(hwnd, 0, 0, 0, 0, 100, uintptr(unsafe.Pointer(&r)))
			if ok != 0 {
				last.Store(time.Now().UnixNano())
			}
			if h, _, _ := isHung.Call(hwnd); h != 0 {
				hung.Store(true)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	measure := func(name string, fn func() error) {
		hung.Store(false)
		done := make(chan error, 1)
		start := time.Now()
		go func() { done <- fn() }()
		var worst time.Duration
		var took time.Duration
		var err error
		returned := false
		var seen []string
		for time.Since(start) < 90*time.Second {
			worst = max(worst, time.Since(time.Unix(0, last.Load())))
			select {
			case err = <-done:
				returned, took = true, time.Since(start)
			default:
			}
			if returned && time.Since(start) > took+2*time.Second {
				break
			}
			if !returned && seen == nil && time.Since(start) > 60*time.Second {
				seen = ownWindows()
			}
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Printf("%-46s returned=%v after %6.2fs  window silent for up to %6.2fs  IsHungAppWindow=%v  err=%v\n", name, returned, took.Seconds(), worst.Seconds(), hung.Load(), err)
		if seen != nil {
			fmt.Println("   own windows after 60s:", seen)
		}
	}
	dead := `\\192.0.2.1\share\report.txt`
	measure("idle", func() error { time.Sleep(2 * time.Second); return nil })
	measure("OpenPath(C:\\Windows)", func() error { return mygo.Shell.OpenPath(`C:\Windows`) })
	measure("ShowItemInFolder(unreachable share)", func() error { mygo.Shell.ShowItemInFolder(dead); return nil })
	time.Sleep(25 * time.Second)
	measure("OpenPath(unreachable share)", func() error { return mygo.Shell.OpenPath(dead) })
	measure("OpenPath(unreachable share, another host)", func() error { return mygo.Shell.OpenPath(`\\198.51.100.7\share\report.txt`) })
	measure("ShellExecute off the main thread, by cmd", func() error {
		return exec.Command("cmd", "/c", "start", "", `\\203.0.113.9\share\report.txt`).Run()
	})
	os.Exit(0)
}

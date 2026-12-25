//go:build windows

// Shell opens one target with mygo.Shell and measures how long the window
// takes to answer meanwhile: messages sent to it, functions posted to the
// app's main thread, and a click.
//
//	shell <name> <goroutine|handler> <external|path> <target>
package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	findWindow   = user32.NewProc("FindWindowW")
	sendTimeout  = user32.NewProc("SendMessageTimeoutW")
	postMessage  = user32.NewProc("PostMessageW")
	isHung       = user32.NewProc("IsHungAppWindow")
	enumWindows  = user32.NewProc("EnumWindows")
	getText      = user32.NewProc("GetWindowTextW")
	getClass     = user32.NewProc("GetClassNameW")
	isVisible    = user32.NewProc("IsWindowVisible")
	getWindowPID = user32.NewProc("GetWindowThreadProcessId")
	foreground   = user32.NewProc("GetForegroundWindow")
	threadID     = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

func u16(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

func describe(h uintptr) string {
	t, c := make([]uint16, 200), make([]uint16, 200)
	getText.Call(h, uintptr(unsafe.Pointer(&t[0])), 200)
	getClass.Call(h, uintptr(unsafe.Pointer(&c[0])), 200)
	return fmt.Sprintf("%s %q", syscall.UTF16ToString(c), syscall.UTF16ToString(t))
}

func windows() (out []string) {
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := isVisible.Call(h); v != 0 {
			var pid uint32
			getWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
			own := ""
			if int(pid) == os.Getpid() {
				own = "OWN "
			}
			out = append(out, own+describe(h))
		}
		return 1
	})
	enumWindows.Call(cb, 0)
	return out
}

var (
	win           *mygo.Window
	clicks        atomic.Int64
	started, over atomic.Int64
	result        error
)

func open() {
	started.Store(time.Now().UnixNano())
	if os.Args[3] == "path" {
		result = mygo.Shell.OpenPath(os.Args[4])
	} else {
		result = mygo.Shell.OpenExternal(os.Args[4])
	}
	over.Store(time.Now().UnixNano())
}

func main() {
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{Title: "probe-window", Width: 400, Height: 300, Content: ui.View(func() {
			ui.Button("probe").Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).OnClick(func() { clicks.Add(1) })
		})})
		go run()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
}

func run() {
	time.Sleep(3 * time.Second)
	hwnd, _, _ := findWindow.Call(0, u16("probe-window"))
	var main uintptr
	got := make(chan struct{})
	win.Update(func() { main, _, _ = threadID.Call(); close(got) })
	<-got

	now := func() int64 { return time.Now().UnixNano() }
	var sent, posted atomic.Int64
	var hung atomic.Bool
	sent.Store(now())
	posted.Store(now())
	go func() {
		for {
			var r uintptr
			if ok, _, _ := sendTimeout.Call(hwnd, 0, 0, 0, 0, 100, uintptr(unsafe.Pointer(&r))); ok != 0 {
				sent.Store(now())
			}
			if h, _, _ := isHung.Call(hwnd); h != 0 {
				hung.Store(true)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	go func() {
		for {
			ran := make(chan struct{})
			win.Update(func() { posted.Store(now()); close(ran) })
			<-ran
			time.Sleep(20 * time.Millisecond)
		}
	}()
	click := func() {
		const at = 100<<16 | 100
		postMessage.Call(hwnd, 0x200, 0, at)
		postMessage.Call(hwnd, 0x201, 1, at)
		postMessage.Call(hwnd, 0x202, 0, at)
	}
	click()
	time.Sleep(time.Second)
	fmt.Printf("%s (%s) main thread %d, clicks before: %d\n", os.Args[1], os.Args[2], main, clicks.Load())

	before := clicks.Load()
	if os.Args[2] == "handler" {
		win.Update(open)
	} else {
		go open()
	}
	const limit = 40 * time.Second
	var worstSent, worstPosted, clicked time.Duration
	var clickedAt time.Time
	var seen []string
	var front string
	start := time.Now()
	for time.Since(start) < limit {
		worstSent = max(worstSent, time.Since(time.Unix(0, sent.Load())))
		worstPosted = max(worstPosted, time.Since(time.Unix(0, posted.Load())))
		if clickedAt.IsZero() && time.Since(start) > 2*time.Second {
			clickedAt = time.Now()
			click()
		}
		if clicked == 0 && !clickedAt.IsZero() && clicks.Load() > before {
			clicked = time.Since(clickedAt)
		}
		if seen == nil && time.Since(start) > 6*time.Second {
			seen = windows()
			h, _, _ := foreground.Call()
			front = describe(h)
		}
		if t := over.Load(); t != 0 && time.Since(time.Unix(0, t)) > 7*time.Second {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	took := "still open after 40 s"
	if t := over.Load(); t != 0 {
		took = fmt.Sprintf("returned after %.2f s, err=%v", time.Duration(t-started.Load()).Seconds(), result)
	}
	click2 := "never answered"
	if clicked != 0 {
		click2 = fmt.Sprintf("answered after %.2f s", clicked.Seconds())
	}
	fmt.Printf("  %s\n  longest silence: sent messages %.2f s, main thread %.2f s; click %s; IsHungAppWindow=%v\n  after 6 s in front: %s\n  windows: %v\n",
		took, worstSent.Seconds(), worstPosted.Seconds(), click2, hung.Load(), front, seen)
	os.Exit(0)
}

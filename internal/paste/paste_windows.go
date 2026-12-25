package paste

import (
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
)

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      [2]int32
	private uint32
}

// foreground is the window that has the keyboard, which simulated keys go to.
type foreground struct {
	hwnd uintptr
	pid  uint32
}

func foregroundWindow() foreground {
	var fg foreground
	fg.hwnd, _, _ = procGetForegroundWindow.Call()
	if fg.hwnd != 0 {
		procGetWindowThreadProcessId.Call(fg.hwnd, uintptr(unsafe.Pointer(&fg.pid)))
	}
	return fg
}

// Front is the window that has the keyboard.
func Front() uint64 { return uint64(foregroundWindow().hwnd) }

// elevated reports whether a process runs elevated. A process the app may
// not query counts as elevated: Windows guards it as well.
func elevated(pid uint32) bool {
	const processQueryLimitedInformation = 0x1000
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h)
	var token syscall.Token
	if err := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &token); err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer token.Close()
	var on, n uint32
	if syscall.GetTokenInformation(token, syscall.TokenElevation, (*byte)(unsafe.Pointer(&on)), 4, &n) != nil {
		return false
	}
	return on != 0
}

// globalPtr turns an address that Windows returned into a pointer without
// the conversion that go vet warns of: the memory is not Go's.
func globalPtr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

var (
	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procPeekMessageW               = user32.NewProc("PeekMessageW")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procMsgWaitForMultipleObjects  = user32.NewProc("MsgWaitForMultipleObjects")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procEnumClipboardFormats       = user32.NewProc("EnumClipboardFormats")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	procSendInput                  = user32.NewProc("SendInput")
	procMapVirtualKeyW             = user32.NewProc("MapVirtualKeyW")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
)

const (
	clipboardClass = "Tapescript.Paste"
	// Clipboard history and managers open the clipboard as soon as it
	// changes, to read it: opening it is retried for this long.
	openWait = 100 * time.Millisecond
	// How long the user's modifiers may stay held before Ctrl+V goes
	// anyway, with them lifted.
	modifierWait = 300 * time.Millisecond
	// How long the program in front has to read the text that Ctrl+V asks
	// it to paste, before the clipboard is put back. A program reads it as
	// it handles the key, which a busy one does late.
	pasteWait = 400 * time.Millisecond
	// The most a backup of the clipboard holds.
	backupCap = 64 << 20

	hwndMessage    = ^uintptr(2) // HWND_MESSAGE, -3
	qsAllInput     = 0x04FF
	pmRemove       = 1
	gmemMoveable   = 0x2
	errClassExists = syscall.Errno(1410)

	cfBitmap          = 2
	cfMetafilePict    = 3
	cfPalette         = 9
	cfUnicodeText     = 13
	cfEnhMetafile     = 14
	cfOwnerDisplay    = 0x80
	cfDspBitmap       = 0x82
	cfDspMetafilePict = 0x83
	cfDspEnhMetafile  = 0x8E
	cfPrivateFirst    = 0x200
	cfGDIObjLast      = 0x3FF

	vkReturn   = 0x0D
	vkShift    = 0x10
	vkControl  = 0x11
	vkInsert   = 0x2D
	vkV        = 0x56
	vkLWin     = 0x5B
	vkRWin     = 0x5C
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
	// Unassigned, so no program acts on it. Pressed while Alt is down, it
	// keeps the release of Alt from opening the menu bar.
	vkMask = 0xE8

	inputKeyboard        = 1
	keyeventfExtendedKey = 0x1
	keyeventfKeyUp       = 0x2
	keyeventfUnicode     = 0x4
)

// Formats that keep a clipboard out of Win+V's history, the cloud
// clipboard and clipboard managers: what the app puts there only passes
// through, and what it puts back is not new to the user.
var privateMarkers = []string{"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"}

var errClipboardBusy = errors.New("paste: another program keeps the clipboard open")

var modifiers = []uint16{vkLShift, vkRShift, vkLControl, vkRControl, vkLMenu, vkRMenu, vkLWin, vkRWin}

// Text types text into the program in front: it puts the text on the
// clipboard and presses Ctrl+V, or Shift+Insert, or presses a key for
// each character. Unless o.Keep, a pasted text stays out of the
// clipboard's history and what the clipboard held is put back. A program
// that runs as administrator gets nothing, and ErrElevated: the text is
// left on the clipboard for the user to paste.
func Text(text string, o Options) error {
	errc := make(chan error, 1)
	go func() {
		// The clipboard's owner is a window, whose thread must pump its
		// messages while it owns it.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		errc <- paste(text, o)
	}()
	return <-errc
}

func paste(text string, o Options) error {
	c, err := newClipboard()
	if err != nil {
		return err
	}
	defer procDestroyWindow.Call(c.hwnd)
	fg := foregroundWindow()
	if fg.hwnd != 0 && !elevated(uint32(os.Getpid())) && elevated(fg.pid) {
		if err := c.put(text, false); err != nil {
			return err
		}
		return ErrElevated
	}
	const poll = 10 * time.Millisecond
	held := waitModifiers(keyDown, int(modifierWait/poll), func() { pump(poll) })
	if o.Target != 0 && uint64(foregroundWindow().hwnd) != o.Target {
		return ErrMoved
	}
	keys := release(held)
	if o.Method == Type {
		keys = append(keys, typeKeys(text)...)
		if o.Enter {
			keys = append(keys, enter()...)
		}
		if err := sendInput(keys); err != nil {
			return err
		}
		if o.Keep {
			if err := c.put(text, false); err != nil {
				log.Printf("clipboard: not kept: %v", err)
			}
		}
		return nil
	}
	keys = append(keys, pasteKeys(o.Method)...)
	if o.Enter {
		keys = append(keys, enter()...)
	}
	if o.Keep {
		if err := c.put(text, false); err != nil {
			return err
		}
		return sendInput(keys)
	}
	b, err := c.backup()
	if err != nil {
		return err
	}
	if err := c.put(text, true); err != nil {
		return err
	}
	ours := clipboardSequence()
	if err := sendInput(keys); err != nil {
		return err
	}
	pump(pasteWait)
	if clipboardSequence() != ours {
		log.Printf("clipboard: not restored: changed after the paste")
		return nil
	}
	if err := c.open(); err != nil {
		log.Printf("clipboard: not restored: %v", err)
		return nil
	}
	defer closeClipboard()
	if err := b.restore(); err != nil {
		log.Printf("clipboard: restored in part: %v", err)
	}
	return nil
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

// clipboard is a thread's access to the clipboard, through a message-only
// window that owns what the thread puts there.
type clipboard struct {
	hwnd uintptr
}

func newClipboard() (*clipboard, error) {
	class, _ := syscall.UTF16PtrFromString(clipboardClass)
	instance, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassEx{wndProc: procDefWindowProcW.Addr(), instance: instance, className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 && err != errClassExists {
		return nil, fmt.Errorf("RegisterClassExW: %w", err)
	}
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	return &clipboard{hwnd}, nil
}

// pump handles the thread's messages for d. Programs wait for the
// clipboard's owner to answer the messages they send it, so its thread
// must not stop pumping for long.
func pump(d time.Duration) {
	deadline := time.Now().Add(d)
	var m winMsg
	for {
		for {
			if r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove); r == 0 {
				break
			}
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		ms := (left + time.Millisecond - 1) / time.Millisecond
		procMsgWaitForMultipleObjects.Call(0, 0, 0, uintptr(ms), qsAllInput)
	}
}

func clipboardSequence() uint32 {
	n, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(n)
}

func (c *clipboard) open() error {
	deadline := time.Now().Add(openWait)
	for {
		if r, _, _ := procOpenClipboard.Call(c.hwnd); r != 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return errClipboardBusy
		}
		pump(5 * time.Millisecond)
	}
}

func closeClipboard() { procCloseClipboard.Call() }

// put puts text alone on the clipboard, kept out of its history when
// private.
func (c *clipboard) put(text string, private bool) error {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	defer closeClipboard()
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	if err := setData(cfUnicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), 2*len(u))); err != nil {
		return err
	}
	if private {
		return markPrivate()
	}
	return nil
}

func markPrivate() error {
	zero := []byte{0, 0, 0, 0}
	for _, name := range privateMarkers {
		p, _ := syscall.UTF16PtrFromString(name)
		id, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
		if err := setData(uint32(id), zero); err != nil {
			return err
		}
	}
	return nil
}

type clipFormat struct {
	id   uint32
	data []byte
}

// clipBackup is what the clipboard held, format by format.
type clipBackup struct {
	formats []clipFormat
	size    int
}

// hglobal reports whether a format's data is memory from GlobalAlloc,
// which can be copied out and back. The others are GDI handles, or
// private handles the system knows nothing of.
func hglobal(id uint32) bool {
	switch id {
	case cfBitmap, cfMetafilePict, cfPalette, cfEnhMetafile, cfOwnerDisplay, cfDspBitmap, cfDspMetafilePict, cfDspEnhMetafile:
		return false
	}
	return id < cfPrivateFirst || id > cfGDIObjLast
}

// fits reports whether n more bytes stay within the cap. A format too
// large is left out, and the smaller ones after it are still kept.
func (b *clipBackup) fits(n int) bool { return n > 0 && b.size+n <= backupCap }

func (b *clipBackup) add(id uint32, data []byte) {
	b.formats = append(b.formats, clipFormat{id, data})
	b.size += len(data)
}

func (c *clipboard) backup() (*clipBackup, error) {
	if err := c.open(); err != nil {
		return nil, err
	}
	defer closeClipboard()
	b := &clipBackup{}
	for id := enumFormat(0); id != 0; id = enumFormat(id) {
		if !hglobal(id) {
			continue
		}
		h, _, _ := procGetClipboardData.Call(uintptr(id))
		if h == 0 {
			continue
		}
		size, _, _ := procGlobalSize.Call(h)
		if !b.fits(int(size)) {
			continue
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			continue
		}
		b.add(id, append([]byte(nil), unsafe.Slice((*byte)(globalPtr(p)), size)...))
		procGlobalUnlock.Call(h)
	}
	return b, nil
}

func enumFormat(id uint32) uint32 {
	next, _, _ := procEnumClipboardFormats.Call(uintptr(id))
	return uint32(next)
}

// restore puts the backup back on the clipboard, which the caller has
// opened with its window: emptying it makes the window the owner, and
// SetClipboardData fails while the clipboard has none.
func (b *clipBackup) restore() error {
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	if len(b.formats) == 0 {
		return nil
	}
	var first error
	for _, f := range b.formats {
		if err := setData(f.id, f.data); err != nil && first == nil {
			first = err
		}
	}
	if err := markPrivate(); err != nil && first == nil {
		first = err
	}
	return first
}

func setData(id uint32, data []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	copy(unsafe.Slice((*byte)(globalPtr(p)), len(data)), data)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(uintptr(id), h); r == 0 {
		procGlobalFree.Call(h) // the clipboard took it only on success
		return fmt.Errorf("SetClipboardData(%d): %w", id, err)
	}
	return nil
}

// keyInput is an INPUT holding a KEYBDINPUT.
type keyInput struct {
	typ uint32
	keybdInput
	_ [8]byte // the union is as large as MOUSEINPUT
}

type keybdInput struct {
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
}

func keyEvent(vk uint16, up bool) keyInput {
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC
	in := keyInput{typ: inputKeyboard, vk: vk, scan: uint16(scan)}
	switch vk {
	case vkRControl, vkRMenu, vkLWin, vkRWin, vkInsert:
		in.flags |= keyeventfExtendedKey
	}
	if up {
		in.flags |= keyeventfKeyUp
	}
	return in
}

// waitModifiers polls down until no modifier is held, at most tries times
// with sleep between, and returns the modifiers still held then.
func waitModifiers(down func(vk uint16) bool, tries int, sleep func()) []uint16 {
	for i := 0; ; i++ {
		var held []uint16
		for _, vk := range modifiers {
			if down(vk) {
				held = append(held, vk)
			}
		}
		if len(held) == 0 || i >= tries {
			return held
		}
		sleep()
	}
}

// release lifts the held modifiers, after the masking key.
func release(held []uint16) []keyInput {
	if len(held) == 0 {
		return nil
	}
	in := []keyInput{keyEvent(vkMask, false), keyEvent(vkMask, true)}
	for _, vk := range held {
		in = append(in, keyEvent(vk, true))
	}
	return in
}

func pasteKeys(m Method) []keyInput {
	if m == ShiftInsert {
		return []keyInput{keyEvent(vkShift, false), keyEvent(vkInsert, false), keyEvent(vkInsert, true), keyEvent(vkShift, true)}
	}
	return []keyInput{keyEvent(vkControl, false), keyEvent(vkV, false), keyEvent(vkV, true), keyEvent(vkControl, true)}
}

func enter() []keyInput {
	return []keyInput{keyEvent(vkReturn, false), keyEvent(vkReturn, true)}
}

// typeKeys presses a key for each UTF-16 unit of text, as the program
// reads a character typed; a line break is Enter.
func typeKeys(text string) []keyInput {
	var in []keyInput
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(text, "\r\n", "\n"))) {
		if u == '\n' {
			in = append(in, enter()...)
			continue
		}
		for _, up := range []bool{false, true} {
			k := keyInput{typ: inputKeyboard, scan: u, flags: keyeventfUnicode}
			if up {
				k.flags |= keyeventfKeyUp
			}
			in = append(in, k)
		}
	}
	return in
}

func keyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func sendInput(in []keyInput) error {
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		// A send cut short, as by another program's input, leaves keys
		// down: the keys pressed go up whatever was sent.
		up := []keyInput{keyEvent(vkV, true), keyEvent(vkInsert, true), keyEvent(vkReturn, true), keyEvent(vkControl, true), keyEvent(vkShift, true)}
		procSendInput.Call(uintptr(len(up)), uintptr(unsafe.Pointer(&up[0])), unsafe.Sizeof(up[0]))
		return fmt.Errorf("SendInput sent %d of %d keys: %w", n, len(in), err)
	}
	return nil
}

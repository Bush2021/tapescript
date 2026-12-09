// Package sendto puts the app in Explorer's Send to menu, which hands it
// the files and folders chosen.
package sendto

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported says the system has a Send to menu.
const Supported = true

var (
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	coCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidShellLink = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = windows.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// Slots of IShellLinkW and IPersistFile's vtables.
const (
	slotQueryInterface = 0
	slotRelease        = 2
	slotSetPath        = 20
	slotSave           = 6
)

// path is the shortcut's place: the menu shows its name.
func path(name string) (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_SendTo, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name+".lnk"), nil
}

// Enabled says the menu has the shortcut called name.
func Enabled(name string) bool {
	p, err := path(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// Enable adds a shortcut called name to the running executable.
func Enable(name string) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// The calling thread may have COM already, in another mode.
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	var link unsafe.Pointer
	if hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1 /* CLSCTX_INPROC_SERVER */, uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link))); hr != 0 {
		return syscall.Errno(hr)
	}
	defer call(link, slotRelease)
	if hr := call(link, slotSetPath, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(exe)))); hr != 0 {
		return syscall.Errno(hr)
	}
	var file unsafe.Pointer
	if hr := call(link, slotQueryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file))); hr != 0 {
		return syscall.Errno(hr)
	}
	defer call(file, slotRelease)
	if hr := call(file, slotSave, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(p))), 1); hr != 0 {
		return syscall.Errno(hr)
	}
	return nil
}

// Disable removes the shortcut called name.
func Disable(name string) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// call calls method slot of the COM object obj.
func call(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*int(unsafe.Sizeof(uintptr(0)))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return hr
}

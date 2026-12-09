package mute

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	coCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	clsidDeviceEnumerator = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidDeviceEnumerator   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidEndpointVolume     = windows.GUID{Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

// Slots of the vtables of IMMDeviceEnumerator, IMMDevice and
// IAudioEndpointVolume.
const (
	slotRelease                 = 2
	slotGetDefaultAudioEndpoint = 4
	slotActivate                = 3
	slotSetMute                 = 14
	slotGetMute                 = 15

	eRender     = 0
	eMultimedia = 1
	clsctxAll   = 0x17
)

// Mute mutes the default output device, unless it is muted already, and
// returns what unmutes it.
func Mute() (restore func(), err error) {
	errc := make(chan error, 1)
	var muted bool
	onThread(func() {
		vol, err := endpointVolume()
		if err != nil {
			errc <- err
			return
		}
		defer call(vol, slotRelease)
		var was int32
		if hr := call(vol, slotGetMute, uintptr(unsafe.Pointer(&was))); hr != 0 {
			errc <- syscall.Errno(hr)
			return
		}
		if was != 0 {
			errc <- nil
			return
		}
		if hr := call(vol, slotSetMute, 1, 0); hr != 0 {
			errc <- syscall.Errno(hr)
			return
		}
		muted = true
		errc <- nil
	})
	if err := <-errc; err != nil || !muted {
		return func() {}, err
	}
	return func() {
		onThread(func() {
			vol, err := endpointVolume()
			if err != nil {
				return
			}
			defer call(vol, slotRelease)
			call(vol, slotSetMute, 0, 0)
		})
	}, nil
}

// onThread runs fn on a thread of its own with COM, and waits for it.
func onThread(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err == nil {
			defer windows.CoUninitialize()
		}
		fn()
	}()
	<-done
}

// endpointVolume is the volume control of the default output device.
func endpointVolume() (unsafe.Pointer, error) {
	var enum unsafe.Pointer
	if hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidDeviceEnumerator)), 0, clsctxAll, uintptr(unsafe.Pointer(&iidDeviceEnumerator)), uintptr(unsafe.Pointer(&enum))); hr != 0 {
		return nil, syscall.Errno(hr)
	}
	defer call(enum, slotRelease)
	var dev unsafe.Pointer
	if hr := call(enum, slotGetDefaultAudioEndpoint, eRender, eMultimedia, uintptr(unsafe.Pointer(&dev))); hr != 0 {
		return nil, syscall.Errno(hr)
	}
	defer call(dev, slotRelease)
	var vol unsafe.Pointer
	if hr := call(dev, slotActivate, uintptr(unsafe.Pointer(&iidEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&vol))); hr != 0 {
		return nil, syscall.Errno(hr)
	}
	return vol, nil
}

// call calls method slot of the COM object obj.
func call(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*int(unsafe.Sizeof(uintptr(0)))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return hr
}

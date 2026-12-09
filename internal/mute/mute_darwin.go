package mute

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type propertyAddress struct {
	selector, scope, element uint32
}

const (
	systemObject = 1
	// Four-character codes of CoreAudio's properties and scopes.
	defaultOutput = 0x644F7574 // 'dOut'
	scopeGlobal   = 0x676C6F62 // 'glob'
	scopeOutput   = 0x6F757470 // 'outp'
	propertyMute  = 0x6D757465 // 'mute'
)

var (
	loadOnce sync.Once
	loadErr  error
	getData  func(object uint32, addr *propertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size *uint32, data unsafe.Pointer) int32
	setData  func(object uint32, addr *propertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size uint32, data unsafe.Pointer) int32
)

func load() error {
	loadOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			loadErr = err
			return
		}
		purego.RegisterLibFunc(&getData, lib, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&setData, lib, "AudioObjectSetPropertyData")
	})
	return loadErr
}

// Mute mutes the default output device, unless it is muted already, and
// returns what unmutes it.
func Mute() (restore func(), err error) {
	if err := load(); err != nil {
		return func() {}, err
	}
	var dev uint32
	size := uint32(4)
	addr := propertyAddress{defaultOutput, scopeGlobal, 0}
	if st := getData(systemObject, &addr, 0, nil, &size, unsafe.Pointer(&dev)); st != 0 {
		return func() {}, fmt.Errorf("mute: the default output device: status %d", st)
	}
	mute := propertyAddress{propertyMute, scopeOutput, 0}
	var was uint32
	size = 4
	if st := getData(dev, &mute, 0, nil, &size, unsafe.Pointer(&was)); st != 0 {
		return func() {}, fmt.Errorf("mute: the device cannot be muted: status %d", st)
	}
	if was != 0 {
		return func() {}, nil
	}
	on := uint32(1)
	if st := setData(dev, &mute, 0, nil, 4, unsafe.Pointer(&on)); st != 0 {
		return func() {}, fmt.Errorf("mute: status %d", st)
	}
	return func() {
		off := uint32(0)
		setData(dev, &mute, 0, nil, 4, unsafe.Pointer(&off))
	}, nil
}

package keys

import (
	"syscall"
)

var procGetAsyncKeyState = syscall.NewLazyDLL("user32.dll").NewProc("GetAsyncKeyState")

// virtualKeys are the virtual-key codes of the keys accelerators name.
var virtualKeys = map[string]uintptr{
	"Space": 0x20, "Enter": 0x0D, "Tab": 0x09, "Backspace": 0x08, "Escape": 0x1B,
	"Delete": 0x2E, "Insert": 0x2D, "Home": 0x24, "End": 0x23, "PageUp": 0x21, "PageDown": 0x22,
	"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
	";": 0xBA, "=": 0xBB, "+": 0xBB, ",": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF, "`": 0xC0,
	"[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE,
	"Num0": 0x60, "Num1": 0x61, "Num2": 0x62, "Num3": 0x63, "Num4": 0x64, "Num5": 0x65,
	"Num6": 0x66, "Num7": 0x67, "Num8": 0x68, "Num9": 0x69, "NumMult": 0x6A, "NumAdd": 0x6B,
	"NumSub": 0x6D, "NumDec": 0x6E, "NumDiv": 0x6F,
}

func held(key string) func() bool {
	vk, ok := virtualKeys[key]
	switch {
	case ok:
	case len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= '0' && key[0] <= '9'):
		vk = uintptr(key[0])
	case len(key) == 1 && key[0] >= 'a' && key[0] <= 'z':
		vk = uintptr(key[0] - 'a' + 'A')
	case len(key) >= 2 && key[0] == 'F':
		n := 0
		for _, c := range key[1:] {
			if c < '0' || c > '9' {
				return nil
			}
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > 24 {
			return nil
		}
		vk = uintptr(0x70 + n - 1)
	default:
		return nil
	}
	return func() bool {
		r, _, _ := procGetAsyncKeyState.Call(vk)
		return r&0x8000 != 0
	}
}

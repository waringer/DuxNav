//go:build windows

package win

import (
	"image/color"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

var (
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procSendMessage           = user32.NewProc("SendMessageW")
)

func TestColorRef(t *testing.T) {
	if got := colorRef(color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}); got != 0x00563412 {
		t.Fatalf("colorRef: %#08x", got)
	}
}

func TestCaptionTextColor(t *testing.T) {
	c := Caption{Fg: color.NRGBA{R: 1}, FgInactive: color.NRGBA{R: 2}}
	if c.textColor(true) != c.Fg || c.textColor(false) != c.FgInactive {
		t.Fatal("text colors of active and inactive windows")
	}
}

// attribute reads the 32-bit DWM attribute a of hwnd; false if Windows
// cannot report it.
func attribute(hwnd uintptr, a uint32) (uint32, bool) {
	var v uint32
	r, _, _ := procDwmGetWindowAttribute.Call(hwnd, uintptr(a), uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	return v, r == 0
}

// TestSetCaption: the colors reach DWM on the window thread, and the title
// color follows WM_NCACTIVATE. Windows 11 reports the dark mode but not the
// colors back; those are recorded on their way.
func TestSetCaption(t *testing.T) {
	set := map[uint32]uint32{}
	t.Cleanup(func() { setAttribute = dwmSetAttribute })
	setAttribute = func(hwnd uintptr, a, v uint32) error {
		set[a] = v
		return dwmSetAttribute(hwnd, a, v)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000,
		100, 100, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(hwnd)
	h := Attach(hwnd, nil)
	c := Caption{
		Dark:       true,
		Bg:         color.NRGBA{R: 0x5a, G: 0x2d, B: 0x82, A: 0xff},
		Fg:         color.NRGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff},
		FgInactive: color.NRGBA{R: 0x8c, G: 0x8c, B: 0x8c, A: 0xff},
		Border:     color.NRGBA{R: 0x3c, G: 0x3c, B: 0x3c, A: 0xff},
	}
	h.SetCaption(c)
	pump(t, func() bool { v, ok := attribute(hwnd, dwmwaDarkMode); return ok && v == 1 })
	if set[dwmwaCaptionColor] != colorRef(c.Bg) || set[dwmwaBorderColor] != colorRef(c.Border) {
		t.Errorf("caption %#08x, border %#08x", set[dwmwaCaptionColor], set[dwmwaBorderColor])
	}
	procSendMessage.Call(hwnd, wmNCActivate, 0, 0)
	if v := set[dwmwaTextColor]; v != colorRef(c.FgInactive) {
		t.Errorf("inactive title %#08x, want %#08x", v, colorRef(c.FgInactive))
	}
	procSendMessage.Call(hwnd, wmNCActivate, 1, 0)
	if v := set[dwmwaTextColor]; v != colorRef(c.Fg) {
		t.Errorf("active title %#08x, want %#08x", v, colorRef(c.Fg))
	}
	// Light again.
	c.Dark = false
	h.SetCaption(c)
	pump(t, func() bool { v, _ := attribute(hwnd, dwmwaDarkMode); return v == 0 })
}

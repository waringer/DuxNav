//go:build windows

package win

import (
	"image/color"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

// Attributes of DwmSetWindowAttribute.
const (
	dwmwaDarkModeOld  = 19 // DWMWA_USE_IMMERSIVE_DARK_MODE before Windows 10 20H1
	dwmwaDarkMode     = 20 // DWMWA_USE_IMMERSIVE_DARK_MODE
	dwmwaBorderColor  = 34 // the attributes from here on need Windows 11
	dwmwaCaptionColor = 35
	dwmwaTextColor    = 36

	wmNCActivate = 0x0086
	wmAppCaption = wmApp + 0x107
)

// Caption are the colors of the title bar and the frame of a window. Dark
// asks for the dark title bar buttons (and, on Windows 10, which has no own
// colors, for the dark title bar).
type Caption struct {
	Dark       bool
	Bg         color.NRGBA // title bar
	Fg         color.NRGBA // title of the active window
	FgInactive color.NRGBA // title of an inactive window
	Border     color.NRGBA
}

// textColor is the title color of c in an active or inactive window.
func (c Caption) textColor(active bool) color.NRGBA {
	if active {
		return c.Fg
	}
	return c.FgInactive
}

// colorRef is c as a COLORREF (0x00bbggrr).
func colorRef(c color.NRGBA) uint32 {
	return uint32(c.B)<<16 | uint32(c.G)<<8 | uint32(c.R)
}

// SetCaption gives the title bar and the frame the colors of c
// (asynchronously, on the window thread). The title color follows the
// activation of the window from then on.
func (h *Hook) SetCaption(c Caption) {
	h.mu.Lock()
	h.caption = &c
	h.mu.Unlock()
	procPostMessage.Call(h.hwnd, wmAppCaption, 0, 0)
}

// applyCaption sets all attributes of the caption on the window thread.
func (h *Hook) applyCaption() {
	h.mu.Lock()
	c := h.caption
	h.mu.Unlock()
	if c == nil {
		return
	}
	var dark uint32
	if c.Dark {
		dark = 1
	}
	if setAttribute(h.hwnd, dwmwaDarkMode, dark) != nil {
		setAttribute(h.hwnd, dwmwaDarkModeOld, dark)
	}
	// Windows 10 refuses these (E_INVALIDARG); it keeps the system colors.
	setAttribute(h.hwnd, dwmwaCaptionColor, colorRef(c.Bg))
	setAttribute(h.hwnd, dwmwaBorderColor, colorRef(c.Border))
	fg, _, _ := procGetForeground.Call()
	setAttribute(h.hwnd, dwmwaTextColor, colorRef(c.textColor(fg == h.hwnd)))
}

// activated sets the title color when the window was activated or
// deactivated (WM_NCACTIVATE): DWM has no title color of its own for
// inactive windows.
func (h *Hook) activated(active bool) {
	h.mu.Lock()
	c := h.caption
	h.mu.Unlock()
	if c != nil {
		setAttribute(h.hwnd, dwmwaTextColor, colorRef(c.textColor(active)))
	}
}

// setAttribute sets a DWM attribute; tests replace it (Windows cannot
// report the colors back).
var setAttribute = dwmSetAttribute

// dwmSetAttribute sets the DWM attribute a of hwnd to the 32-bit value v.
func dwmSetAttribute(hwnd uintptr, a uint32, v uint32) error {
	if err := procDwmSetWindowAttribute.Find(); err != nil {
		return err
	}
	r, _, _ := procDwmSetWindowAttribute.Call(hwnd, uintptr(a), uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	if r != 0 {
		return windows.Errno(r)
	}
	return nil
}

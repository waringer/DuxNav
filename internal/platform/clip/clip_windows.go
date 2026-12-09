//go:build windows

// Package clip reads and writes the system clipboard: file lists (as
// Explorer does, CF_HDROP plus "Preferred DropEffect"), text and images.
package clip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")

	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
	procGlobalFree   = kernel32.NewProc("GlobalFree")

	cfDropEffect = registerFormat("Preferred DropEffect")
	cfPNG        = registerFormat("PNG")
)

const (
	cfUnicodeText = 13
	cfHDROP       = 15
	cfDIB         = 8
	gmemMoveable  = 0x2

	dropEffectCopy = 1
	dropEffectMove = 2
	dropEffectLink = 4
)

func registerFormat(name string) uintptr {
	p, _ := syscall.UTF16PtrFromString(name)
	r, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(p)))
	return r
}

// ErrBusy means another program holds the clipboard open.
var ErrBusy = errors.New("clipboard is in use by another program")

// ErrEmpty means the clipboard has no data of the requested kind.
var ErrEmpty = errors.New("nothing suitable on the clipboard")

func open(owner uintptr) error {
	for range 20 {
		if r, _, _ := procOpenClipboard.Call(owner); r != 0 {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ErrBusy
}

func closeClipboard() { procCloseClipboard.Call() }

func available(f uintptr) bool {
	r, _, _ := procIsClipboardFormatAvailable.Call(f)
	return r != 0
}

// Content tells what kinds of data the clipboard holds.
type Content struct {
	Files, Text, Image bool
}

// Any reports whether something can be pasted.
func (c Content) Any() bool { return c.Files || c.Text || c.Image }

// Available checks the clipboard without opening it.
func Available() Content {
	return Content{
		Files: available(cfHDROP),
		Text:  available(cfUnicodeText),
		Image: available(cfPNG) || available(cfDIB),
	}
}

// Sequence changes whenever the clipboard contents change.
func Sequence() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

// globalBytes copies the contents of a global memory handle.
func globalBytes(h uintptr) []byte {
	if h == 0 {
		return nil
	}
	size, _, _ := procGlobalSize.Call(h)
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(h)
	return bytes.Clone(unsafe.Slice((*byte)(unsafe.Add(nil, p)), size))
}

func get(f uintptr) []byte {
	h, _, _ := procGetClipboardData.Call(f)
	return globalBytes(h)
}

// set puts data on the opened clipboard; the system owns the memory then.
func set(f uintptr, data []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return err
	}
	p, _, _ := procGlobalLock.Call(h)
	copy(unsafe.Slice((*byte)(unsafe.Add(nil, p)), len(data)), data)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(f, h); r == 0 {
		procGlobalFree.Call(h)
		return err
	}
	return nil
}

// ReadFiles returns the files on the clipboard and whether they were cut
// (to be moved) rather than copied.
func ReadFiles() (paths []string, move bool, err error) {
	if err := open(0); err != nil {
		return nil, false, err
	}
	defer closeClipboard()
	paths = decodeDropFiles(get(cfHDROP))
	if len(paths) == 0 {
		return nil, false, ErrEmpty
	}
	if eff := get(cfDropEffect); len(eff) >= 4 {
		e := binary.LittleEndian.Uint32(eff)
		move = e&dropEffectMove != 0 && e&dropEffectCopy == 0
	}
	return paths, move, nil
}

// WriteFiles puts paths on the clipboard as Explorer does, to be copied or
// (cut) moved by the program that pastes them.
func WriteFiles(paths []string, cut bool) error {
	if err := open(owner()); err != nil {
		return err
	}
	defer closeClipboard()
	procEmptyClipboard.Call()
	if err := set(cfHDROP, encodeDropFiles(paths)); err != nil {
		return err
	}
	eff := uint32(dropEffectCopy | dropEffectLink)
	if cut {
		eff = dropEffectMove
	}
	return set(cfDropEffect, binary.LittleEndian.AppendUint32(nil, eff))
}

// ClearIf empties the clipboard if it has not changed since seq (after
// pasting cut files, as Explorer does).
func ClearIf(seq uint32) {
	if Sequence() != seq || open(owner()) != nil {
		return
	}
	defer closeClipboard()
	if Sequence() == seq {
		procEmptyClipboard.Call()
	}
}

// ReadText returns the text on the clipboard.
func ReadText() (string, error) {
	if err := open(0); err != nil {
		return "", err
	}
	defer closeClipboard()
	b := get(cfUnicodeText)
	if len(b) < 2 {
		return "", ErrEmpty
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return syscall.UTF16ToString(u), nil
}

// ReadImage returns the image on the clipboard as PNG.
func ReadImage() ([]byte, error) {
	if err := open(0); err != nil {
		return nil, err
	}
	defer closeClipboard()
	if b := get(cfPNG); len(b) > 8 && bytes.HasPrefix(b, []byte("\x89PNG")) {
		return b, nil
	}
	img, err := decodeDIB(get(cfDIB))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const dropFilesSize = 20

func encodeDropFiles(paths []string) []byte {
	var u []uint16
	for _, p := range paths {
		u = append(u, utf16.Encode([]rune(p))...)
		u = append(u, 0)
	}
	u = append(u, 0)
	b := make([]byte, dropFilesSize, dropFilesSize+2*len(u))
	binary.LittleEndian.PutUint32(b[0:], dropFilesSize)
	binary.LittleEndian.PutUint32(b[16:], 1) // fWide
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

func decodeDropFiles(b []byte) []string {
	if len(b) < dropFilesSize {
		return nil
	}
	off := binary.LittleEndian.Uint32(b[0:])
	wide := binary.LittleEndian.Uint32(b[16:]) != 0
	if int(off) > len(b) {
		return nil
	}
	b = b[off:]
	var out []string
	if !wide { // ANSI: rare, only ASCII is decoded correctly
		for len(b) > 0 && b[0] != 0 {
			i := bytes.IndexByte(b, 0)
			if i < 0 {
				break
			}
			out = append(out, string(b[:i]))
			b = b[i+1:]
		}
		return out
	}
	var cur []uint16
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c != 0 {
			cur = append(cur, c)
			continue
		}
		if len(cur) == 0 {
			break
		}
		out = append(out, string(utf16.Decode(cur)))
		cur = cur[:0]
	}
	return out
}

// decodeDIB decodes an uncompressed 24 or 32 bit device-independent
// bitmap (CF_DIB), the format nearly every program provides.
func decodeDIB(b []byte) (image.Image, error) {
	if len(b) < 40 {
		return nil, ErrEmpty
	}
	le := binary.LittleEndian
	hdr := int(le.Uint32(b[0:]))
	w := int(int32(le.Uint32(b[4:])))
	h := int(int32(le.Uint32(b[8:])))
	bpp := int(le.Uint16(b[14:]))
	comp := le.Uint32(b[16:])
	colors := int(le.Uint32(b[32:]))
	topDown := h < 0
	if topDown {
		h = -h
	}
	if w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 || (bpp != 24 && bpp != 32) || (comp != 0 && comp != 3) {
		return nil, errors.New("unsupported image format on the clipboard")
	}
	off := hdr + colors*4
	if comp == 3 && hdr == 40 {
		off += 12 // the masks follow the header
	}
	stride := (w*bpp/8 + 3) &^ 3
	if off+stride*h > len(b) {
		return nil, errors.New("truncated image on the clipboard")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for y := range h {
		row := b[off+y*stride:]
		dy := h - 1 - y
		if topDown {
			dy = y
		}
		for x := range w {
			p := row[x*bpp/8:]
			c := color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255}
			if bpp == 32 {
				c.A = p[3]
				alpha = alpha || p[3] != 0
			}
			img.SetNRGBA(x, dy, c)
		}
	}
	if bpp == 32 && !alpha { // the fourth byte is unused, not transparency
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img, nil
}

package dnd

import (
	"image"
	"runtime"
	"testing"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// linkData is an empty shell data object with the formats of formats set,
// as a browser offers a dragged link.
func linkData(t *testing.T, d *dropTarget, formats map[string][]byte) unsafe.Pointer {
	t.Helper()
	var obj unsafe.Pointer
	hr, _, _ := procSHCreateDataObject.Call(0, 0, 0, 0, uintptr(unsafe.Pointer(&iidIDataObject)), uintptr(unsafe.Pointer(&obj)))
	if err := com.Check("SHCreateDataObject", hr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { com.Release(obj) })
	for name, b := range formats {
		if hr := d.setHGlobal(obj, name, b); hr != 0 {
			t.Fatalf("SetData(%s): %#x", name, hr)
		}
	}
	return obj
}

// A link from a browser goes to OverURL and DropURL with its title; the
// effect falls back to what the browser allows.
func TestDropTargetURL(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uninit, err := com.InitOLE()
	if err != nil {
		t.Fatal(err)
	}
	defer uninit()

	const addr = "https://example.com/a"
	for _, c := range []struct {
		name    string
		formats map[string][]byte
		want    URL
	}{
		{"chromium", map[string][]byte{
			"UniformResourceLocatorW": le16(addr),
			"FileGroupDescriptorW":    groupDescriptor("Example Domain.url"),
		}, URL{addr, "Example Domain"}},
		{"firefox", map[string][]byte{
			"UniformResourceLocatorW": le16(addr),
			"text/x-moz-url":          le16(addr + "\nMoz Title"),
		}, URL{addr, "Moz Title"}},
		{"ansi only", map[string][]byte{
			"UniformResourceLocator": append([]byte(addr), 0),
		}, URL{URL: addr}},
		{"moz only", map[string][]byte{
			"text/x-moz-url": le16(addr + "\nMoz Title"),
		}, URL{addr, "Moz Title"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTarget{overURL: Link}
			d := newTarget(0, f)
			data := linkData(t, d, c.formats)
			obj := unsafe.Pointer(d)
			call := func(i int, args ...uintptr) {
				t.Helper()
				if hr := com.Call(obj, i, args...); hr != 0 {
					t.Fatalf("method %d: 0x%x", i, hr)
				}
			}
			eff := &testEffect
			*eff = uint32(Copy) // only Copy: the link becomes a copy
			call(3, uintptr(data), 0, pointl(10, 20), uintptr(unsafe.Pointer(eff)))
			if f.url != c.want || Effect(*eff) != Copy || f.pt != image.Pt(10, 20) {
				t.Fatalf("enter: %+v effect %d", f.url, *eff)
			}
			*eff = uint32(Copy | Link)
			call(6, uintptr(data), 0, pointl(3, 4), uintptr(unsafe.Pointer(eff)))
			if f.urlDrops != 1 || f.url != c.want || f.effect != Link || f.drops != 0 {
				t.Fatalf("drop: %d %+v effect %v, file drops %d", f.urlDrops, f.url, f.effect, f.drops)
			}
		})
	}

	// Refused by the target: no DropURL.
	f := &fakeTarget{overURL: None}
	d := newTarget(0, f)
	data := linkData(t, d, map[string][]byte{"UniformResourceLocatorW": le16(addr)})
	eff := &testEffect
	*eff = uint32(Copy | Link)
	com.Call(unsafe.Pointer(d), 6, uintptr(data), 0, pointl(3, 4), uintptr(unsafe.Pointer(eff)))
	if f.urlDrops != 0 || Effect(*eff) != None {
		t.Fatalf("refused: %d drops, effect %d", f.urlDrops, *eff)
	}
}

func TestURLEffect(t *testing.T) {
	for _, c := range []struct{ e, allowed, want Effect }{
		{Link, Copy | Link, Link},
		{Link, Copy, Copy},
		{Link, Move, None},
		{Copy, Link, Link},
		{None, Copy | Link, None},
	} {
		if got := urlEffect(c.e, c.allowed); got != c.want {
			t.Errorf("urlEffect(%v, %v) = %v, want %v", c.e, c.allowed, got, c.want)
		}
	}
}

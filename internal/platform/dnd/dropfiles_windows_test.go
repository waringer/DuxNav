package dnd

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/hdrop"
)

// TestReadHDROPChecked: a target reads CF_HDROP only within the block the
// source gave.
func TestReadHDROPChecked(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer initOLE(t)()

	block := func() []byte {
		b, err := hdrop.Encode([]string{`C:\a`})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	long := block()[:20]
	for range 4000 { // no NUL
		long = append(long, 'x', 0)
	}
	inHeader := block()
	inHeader[0] = 4
	for _, c := range []struct {
		name string
		b    []byte
		want []string
	}{
		{"good", block(), []string{`C:\a`}},
		{"path without end", long, nil},
		{"offset in the header", inHeader, nil},
	} {
		d := newTarget(0, &fakeTarget{})
		obj := linkData(t, d, nil)
		h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(c.b)))
		p, _, _ := procGlobalLock.Call(h)
		copy(unsafe.Slice((*byte)(comPtr(p)), len(c.b)), c.b)
		procGlobalUnlock.Call(h)
		fe, stg := &d.io.fe, &d.io.stg
		*fe = formatEtc{cfFormat: cfHDROP, dwAspect: dvaspectContent, lindex: -1, tymed: tymedHGlobal}
		*stg = stgMedium{tymed: tymedHGlobal, handle: h}
		if hr := com.Call(obj, 7, uintptr(unsafe.Pointer(fe)), uintptr(unsafe.Pointer(stg)), 1); hr != 0 { // SetData
			t.Fatalf("SetData: %#x", hr)
		}
		if got := d.readHDROP(obj); !slices.Equal(got, c.want) {
			t.Errorf("%s: %d paths %.80q, want %q", c.name, len(got), got, c.want)
		}
	}
}

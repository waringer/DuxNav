//go:build windows

package dnd

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// A server (a drag from the tree or Explorer's network) has no file system
// path and no CF_HDROP: the target takes its name from the shell item and
// only links it.
func TestDropServer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uninit, err := com.InitOLE()
	if err != nil {
		t.Fatal(err)
	}
	defer uninit()
	data, free, err := dataObject(0, []string{`\\localhost`})
	if err != nil {
		t.Skipf("no data object for \\\\localhost: %v", err)
	}
	defer free()

	f := &fakeTarget{over: Move}
	d := newTarget(0, f)
	obj := unsafe.Pointer(d)
	eff := &testEffect
	*eff = uint32(Copy | Move | Link)
	if hr := com.Call(obj, 3, uintptr(data), 0, pointl(1, 2), uintptr(unsafe.Pointer(eff))); hr != 0 { // DragEnter
		t.Fatalf("DragEnter %#x", hr)
	}
	if !slices.Equal(f.paths, []string{`\\localhost`}) || Effect(*eff) != Link {
		t.Fatalf("enter: paths %q effect %d", f.paths, *eff)
	}
	*eff = uint32(Copy | Move | Link)
	if hr := com.Call(obj, 6, uintptr(data), 0, pointl(1, 2), uintptr(unsafe.Pointer(eff))); hr != 0 { // Drop
		t.Fatalf("Drop %#x", hr)
	}
	if f.drops != 1 || f.effect != Link || f.allowed != Link {
		t.Fatalf("drop: %d effect %v allowed %v", f.drops, f.effect, f.allowed)
	}
}

func TestIsServer(t *testing.T) {
	for path, want := range map[string]bool{
		`\\srv`:       true,
		`\\10.0.0.1`:  true,
		`\\srv\share`: false,
		`\\`:          false,
		`C:\`:         false,
		`::{20D04FE0-3AEA-1069-A2D8-08002B30309D}`: false,
	} {
		if got := isServer(path); got != want {
			t.Errorf("isServer(%q) = %v, want %v", path, got, want)
		}
	}
}

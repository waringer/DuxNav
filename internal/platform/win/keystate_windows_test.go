//go:build windows

package win

import (
	"runtime"
	"slices"
	"syscall"
	"testing"
	"unsafe"
)

// restoreKeyCalls puts the replaced system calls back after the test.
func restoreKeyCalls(t *testing.T) {
	t.Helper()
	q, r, p, rel, fg := queueKeyDown, realKeyDown, keysPending, releaseKeys, foreground
	t.Cleanup(func() { queueKeyDown, realKeyDown, keysPending, releaseKeys, foreground = q, r, p, rel, fg })
}

// TestReleaseStaleMods: only modifiers that are down in the queue's state
// but up in reality are released, and only when the state is not merely
// behind and the window is in front.
func TestReleaseStaleMods(t *testing.T) {
	restoreKeyCalls(t)
	const hwnd = 0x10
	for _, c := range []struct {
		name        string
		queue, real []uintptr
		pending     bool
		fg          uintptr
		want        []uintptr
	}{
		{"stuck Ctrl", []uintptr{vkControl}, nil, false, hwnd, []uintptr{vkControl, vkLControl, vkRControl}},
		{"Ctrl held", []uintptr{vkControl}, []uintptr{vkControl}, false, hwnd, nil},
		{"release still queued", []uintptr{vkControl}, nil, true, hwnd, nil},
		{"in the background", []uintptr{vkControl}, nil, false, hwnd + 4, nil},
		{"nothing down", nil, nil, false, hwnd, nil},
		{"pressed, not yet in the queue", nil, []uintptr{vkControl}, false, hwnd, nil},
		{"Shift held, Alt stuck", []uintptr{vkShift, vkMenu}, []uintptr{vkShift}, false, hwnd, []uintptr{vkMenu, vkLMenu, vkRMenu}},
		{"Ctrl and Win stuck", []uintptr{vkControl, vkRWin}, nil, false, hwnd, []uintptr{vkControl, vkLControl, vkRControl, vkRWin}},
	} {
		queueKeyDown = func(vk uintptr) bool { return slices.Contains(c.queue, vk) }
		realKeyDown = func(vk uintptr) bool { return slices.Contains(c.real, vk) }
		keysPending = func() bool { return c.pending }
		foreground = func() uintptr { return c.fg }
		var got []uintptr
		releaseKeys = func(vks []uintptr) { got = append(got, vks...) }
		releaseStaleMods(hwnd, wmKeyDown)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: released %#x, want %#x", c.name, got, c.want)
		}
	}
}

// TestStuckCtrlMessages: each of the messages releases a stuck Ctrl before
// the window handles it, with the real key state of this thread (it is not
// shared with other threads, no key is pressed).
func TestStuckCtrlMessages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	restoreKeyCalls(t)
	realKeyDown = func(uintptr) bool { return false } // whatever the user types meanwhile
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000,
		100, 100, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(hwnd)
	Attach(hwnd, nil)
	foreground = func() uintptr { return hwnd }

	const vkA = 0x41
	set := func(b byte) {
		var ks [256]byte
		ks[vkControl], ks[vkLControl], ks[vkA] = b, b, b
		if r, _, err := procSetKeyboardState.Call(uintptr(unsafe.Pointer(&ks))); r == 0 {
			t.Fatalf("SetKeyboardState: %v", err)
		}
	}
	defer set(0)
	for _, m := range []uintptr{wmSetFocus, wmKeyDown, wmSysKeyDown, wmPointerDown, wmPointerUpdate, wmPointerWheel} {
		set(0x80)
		if !queueKeyDown(vkControl) || !queueKeyDown(vkLControl) {
			t.Fatal("Ctrl is not down in the key state")
		}
		// Not SendMessage: pointer messages without a valid pointer id did
		// not arrive that way.
		wndProc(hwnd, m, 0, 0)
		if queueKeyDown(vkControl) || queueKeyDown(vkLControl) {
			t.Errorf("message %#x: Ctrl still down", m)
		}
		if !queueKeyDown(vkA) {
			t.Errorf("message %#x: another key was released", m)
		}
	}
}

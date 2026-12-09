//go:build windows

package com

import (
	"syscall"
	"testing"
	"unsafe"
)

// fakeObj is a COM object whose method 3 grows the goroutine stack (which
// moves it) and then writes 42 through its pointer argument.
type fakeObj struct{ vtbl *[4]uintptr }

var fakeVtbl = [4]uintptr{0, 0, 0, syscall.NewCallback(func(this, p uintptr) uintptr {
	deep(200)
	*(*uint32)(*(*unsafe.Pointer)(unsafe.Pointer(&p))) = 42
	return 0
})}

// deep uses a lot of stack.
func deep(n int) byte {
	var buf [512]byte
	buf[n%len(buf)] = byte(n)
	if n == 0 {
		return buf[0]
	}
	return deep(n-1) + buf[n%len(buf)]
}

// A pointer to a local passed to Call must stay valid while the stack moves
// during the call.
func TestCallPointerToLocal(t *testing.T) {
	obj := &fakeObj{vtbl: &fakeVtbl}
	for range 20 {
		done := make(chan uint32)
		go func() { // a fresh goroutine has a small stack
			var v uint32
			Call(unsafe.Pointer(obj), 3, uintptr(unsafe.Pointer(&v)))
			done <- v
		}()
		if v := <-done; v != 42 {
			t.Fatalf("got %d: the write went to a stale address", v)
		}
	}
}

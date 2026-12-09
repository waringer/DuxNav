//go:build windows

package com

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procOleInitialize    = ole32.NewProc("OleInitialize")
	procOleUninitialize  = ole32.NewProc("OleUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

// GUID is a COM interface or class identifier.
type GUID struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}

// Common interface identifiers.
var (
	IIDIUnknown     = GUID{0x00000000, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	IIDIShellFolder = GUID{0x000214E6, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	IIDIPersistFile = GUID{0x0000010b, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// Error is a failed HRESULT.
type Error struct {
	Op string
	HR uintptr
}

func (e *Error) Error() string { return fmt.Sprintf("%s: HRESULT 0x%08x", e.Op, uint32(e.HR)) }

// Unwrap returns the system error of an HRESULT from FACILITY_WIN32
// (0x8007xxxx), so that errors.Is(err, fs.ErrPermission) matches
// E_ACCESSDENIED; nil for other HRESULTs.
func (e *Error) Unwrap() error {
	if h := uint32(e.HR); h&0xFFFF0000 == 0x80070000 {
		return syscall.Errno(h & 0xFFFF)
	}
	return nil
}

// Check returns nil for a successful HRESULT (S_OK, S_FALSE, ...).
func Check(op string, hr uintptr) error {
	if int32(hr) < 0 {
		return &Error{op, hr}
	}
	return nil
}

// Call invokes method i of the COM object obj.
//
// Like syscall.Proc.Call it is marked uintptrescapes: a pointer converted to
// uintptr in its argument list is moved to the heap and kept alive until
// Call returns. Without that, a pointer to a local went stale when the stack
// moved during the call (a COM callback into Go may grow it).
//
//go:uintptrescapes
func Call(obj unsafe.Pointer, i int, args ...uintptr) uintptr {
	vt := *(**[64]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vt[i], append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// Release releases obj (nil is ignored).
func Release(obj unsafe.Pointer) {
	if obj != nil {
		Call(obj, 2)
	}
}

// QueryInterface asks obj for another interface; nil if unsupported.
func QueryInterface(obj unsafe.Pointer, iid *GUID) unsafe.Pointer {
	var out unsafe.Pointer
	if Call(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))) != 0 {
		return nil
	}
	return out
}

// CreateInstance creates an in-process COM object.
func CreateInstance(clsid, iid *GUID) (unsafe.Pointer, error) {
	const clsctxInprocServer = 1
	var out unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := Check("CoCreateInstance", hr); err != nil {
		return nil, err
	}
	return out, nil
}

// InitSTA makes the calling OS thread a single-threaded apartment. Lock the
// goroutine to its thread before and call the returned function when done.
func InitSTA() (func(), error) {
	const coinitApartmentThreaded = 0x2
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if err := Check("CoInitializeEx", hr); err != nil {
		return nil, err
	}
	return func() { procCoUninitialize.Call() }, nil
}

// InitOLE is InitSTA plus OLE (clipboard, drag & drop), as shell context
// menus need it.
func InitOLE() (func(), error) {
	hr, _, _ := procOleInitialize.Call(0)
	if err := Check("OleInitialize", hr); err != nil {
		return nil, err
	}
	return func() { procOleUninitialize.Call() }, nil
}

// Free releases memory allocated by COM (PIDLs, strings).
func Free(p unsafe.Pointer) {
	if p != nil {
		procCoTaskMemFree.Call(uintptr(p))
	}
}

var procOleFlushClipboard = ole32.NewProc("OleFlushClipboard")

// FlushClipboard renders data put on the clipboard by this thread (shell
// "Copy"), so it stays available after the thread ends.
func FlushClipboard() { procOleFlushClipboard.Call() }

package dnd

import (
	"runtime"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// holdOLE keeps OLE initialized on a thread of its own until the returned
// function is called, as the thread of Register does in DuxNav: otherwise
// the tests' OLE threads come and go, and every last OleUninitialize tears
// OLE down for the process. Once (H1b) a full run failed with OleInitialize:
// HRESULT 0x8007057f (ERROR_CANNOT_FIND_WND_CLASS) that never came again;
// this keeps the tests in the state DuxNav runs in.
func holdOLE() func() {
	stop, ready := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		uninit, err := com.InitOLE()
		close(ready)
		if err != nil {
			return // the tests that need OLE report it
		}
		<-stop
		uninit()
	}()
	<-ready
	return func() { close(stop) }
}

// initOLE initializes OLE on the current (locked) thread for the rest of
// the test; the returned function uninitializes it. A failure ends the test
// with the stacks of all goroutines, for the threads that used OLE then.
func initOLE(t *testing.T) func() {
	t.Helper()
	uninit, err := com.InitOLE()
	if err != nil {
		t.Fatalf("%v\n%s", err, allStacks())
	}
	return uninit
}

// oleFailed logs the stacks of all goroutines if err is a failure of
// OleInitialize (on a thread of a drag).
func oleFailed(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "OleInitialize") {
		t.Logf("%v\n%s", err, allStacks())
	}
}

func allStacks() []byte {
	buf := make([]byte, 1<<20)
	return buf[:runtime.Stack(buf, true)]
}

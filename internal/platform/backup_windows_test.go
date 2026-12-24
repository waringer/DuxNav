package platform

import (
	"errors"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

// threadToken reports whether the current thread has a token of its own.
func threadToken(t *testing.T) bool {
	t.Helper()
	var tok windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &tok)
	if errors.Is(err, windows.ERROR_NO_TOKEN) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	tok.Close()
	return true
}

// WithBackup runs f with a token of its own for the thread, also without
// administrator rights, and leaves none behind, also after a panic. That it
// opens folders of the system shows only an elevated process.
func TestWithBackup(t *testing.T) {
	runtime.LockOSThread() // WithBackup runs on this thread
	defer runtime.UnlockOSThread()
	ran := false
	WithBackup(func() {
		ran = true
		if !threadToken(t) {
			t.Error("no token for the thread")
		}
	})
	if !ran {
		t.Error("f did not run")
	}
	if threadToken(t) {
		t.Fatal("the thread keeps the token")
	}
	func() {
		defer func() { recover() }()
		WithBackup(func() { panic("x") })
	}()
	if threadToken(t) {
		t.Fatal("the thread keeps the token after a panic")
	}
}

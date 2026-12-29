package testtemp

import (
	"os"
	"runtime"
	"time"
)

// Goroutines returns the stacks of all goroutines, for the message of a test
// that waited in vain: what it waited for is often in one of them.
func Goroutines() string {
	buf := make([]byte, 1<<20)
	return string(buf[:runtime.Stack(buf, true)])
}

// retryFor is how long Retry tries again, retryPause how long it waits in
// between.
const (
	retryFor   = 5 * time.Second
	retryPause = 10 * time.Millisecond
)

// Retry runs f again for a while as long as it fails because something has a
// file or folder open: a listing or probe of DuxNav in the background, a
// watch that is just ending, a virus scanner. Windows refuses to rename or
// remove a folder then, with one of several errors (see Held). Any other
// error is returned at once.
//
// It is for what a test does to the disk itself, not for the code under
// test. It may be called from any goroutine.
func Retry(f func() error) error {
	for end := time.Now().Add(retryFor); ; time.Sleep(retryPause) {
		err := f()
		if err == nil || !Held(err) || time.Now().After(end) {
			return err
		}
	}
}

// Rename is os.Rename with Retry.
func Rename(from, to string) error {
	return Retry(func() error { return os.Rename(from, to) })
}

// Remove is os.Remove with Retry; a folder has to be empty.
func Remove(path string) error {
	return Retry(func() error { return os.Remove(path) })
}

// RemoveAll is os.RemoveAll with Retry.
func RemoveAll(path string) error {
	return Retry(func() error { return os.RemoveAll(path) })
}

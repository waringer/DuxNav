package job

import (
	"io/fs"
	"testing"

	"golang.org/x/sys/windows"
)

// TestRecycleUnreachable: a server that is away does not make the job take
// entries there for gone (see TestRetryUnreachableTarget for the codes).
func TestRecycleUnreachable(t *testing.T) {
	for _, code := range []windows.Errno{windows.ERROR_BAD_NETPATH, windows.ERROR_NETNAME_DELETED} {
		down := &fs.PathError{Op: "lstat", Path: `\\srv\share\x`, Err: code}
		t.Run(code.Error(), func(t *testing.T) {
			t.Run("no bin", func(t *testing.T) { noBinUnreadable(t, down) })
			t.Run("shell", func(t *testing.T) { recycleUnreadable(t, down) })
		})
	}
}

// TestUnreachableText: a server that is away is not called "Not found".
func TestUnreachableText(t *testing.T) {
	e := Error{Path: `\\srv\share\x`, Err: &fs.PathError{Op: "lstat", Path: `\\srv\share\x`, Err: windows.ERROR_BAD_NETPATH}}
	why := windows.ERROR_BAD_NETPATH.Error()
	if got := e.Reason().Error(); got != why {
		t.Errorf("message %q", got)
	}
	if got := e.Error(); got != e.Path+": "+why {
		t.Errorf("error %q", got)
	}
}

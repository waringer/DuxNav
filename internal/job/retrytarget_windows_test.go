package job

import (
	"io/fs"
	"testing"

	"golang.org/x/sys/windows"
)

// TestRetryUnreachableTarget: a server that is away for a moment does not
// make the job overwrite a file there without a question. Go counts
// ERROR_BAD_NETPATH as fs.ErrNotExist, but not the other one. The errors of
// the elevated helper are told apart alike.
func TestRetryUnreachableTarget(t *testing.T) {
	for _, code := range []windows.Errno{windows.ERROR_BAD_NETPATH, windows.ERROR_NETNAME_DELETED} {
		for _, elevated := range []bool{false, true} {
			t.Run(code.Error(), func(t *testing.T) {
				retryUnreachable(t, &fs.PathError{Op: "lstat", Path: `\\srv\share\x`, Err: code}, elevated)
			})
		}
	}
}

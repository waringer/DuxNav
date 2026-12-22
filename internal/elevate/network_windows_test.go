package elevate

import (
	"io/fs"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestNetworkErrorIdentity: an unreachable server is still told from a
// missing entry after the error came from the helper.
func TestNetworkErrorIdentity(t *testing.T) {
	for _, code := range []windows.Errno{windows.ERROR_BAD_NETPATH, windows.ERROR_NETNAME_DELETED, windows.ERROR_SEM_TIMEOUT} {
		c := pair(t, errFS{err: &fs.PathError{Op: "remove", Path: tp("x"), Err: code}})
		if err := c.Remove(tp("x")); !platform.IsNetworkError(err) {
			t.Errorf("%v: %v (%T) is no network error", code, err, err)
		}
	}
}

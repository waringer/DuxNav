package elevation

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// Helper and starter are this program, elevated, hidden, by the shared start
// (which takes the command from Windows, see platform.ShellExecute).
func TestRunasSelf(t *testing.T) {
	var got platform.ShellStart
	var proc windows.Handle
	var fail error
	old := shellExecute
	t.Cleanup(func() { shellExecute = old })
	shellExecute = func(s platform.ShellStart) (windows.Handle, error) {
		got = s
		return proc, fail
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	proc = 42
	h, err := runasSelf(7, StartFlag, `C:\a b\p.exe`)
	want := platform.ShellStart{File: exe, Params: StartFlag + ` "C:\a b\p.exe"`, Admin: true, Owner: 7, Show: windows.SW_HIDE, Process: true}
	if err != nil || h != 42 || got != want {
		t.Errorf("%v, %v\n got %+v\nwant %+v", h, err, got, want)
	}
	proc = 0
	if _, err := runasSelf(0, HelperFlag); err == nil {
		t.Error("no process: no error")
	}
	fail = platform.ErrDeclined
	if _, err := runasSelf(0, HelperFlag); !errors.Is(err, ErrDeclined) {
		t.Errorf("declined: %v", err)
	}
	fail = windows.ERROR_ACCESS_DENIED
	if _, err := runasSelf(0, HelperFlag); !errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, ErrDeclined) {
		t.Errorf("failed: %v", err)
	} else if err.Error() != windows.ERROR_ACCESS_DENIED.Error() {
		t.Errorf("the user reads %q", err)
	}
	fail = windows.ERROR_ACCESS_DISABLED_BY_POLICY
	if _, err := runasSelf(0, HelperFlag); err != ErrBlocked {
		t.Errorf("blocked by a policy: %v", err)
	}
}

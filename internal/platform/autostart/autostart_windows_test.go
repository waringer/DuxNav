package autostart

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/windows/registry"
)

var testN atomic.Int32

// testRun returns entries below an own key of HKCU that the test removes at
// the end; the real Run key is never touched.
func testRun(t *testing.T) Run {
	t.Helper()
	root := fmt.Sprintf(`Software\DuxNav-test-%d-%d`, os.Getpid(), testN.Add(1))
	t.Cleanup(func() {
		for _, p := range []string{root + `\Explorer\StartupApproved\Run`, root + `\Explorer\StartupApproved`, root + `\Explorer`, root + `\Run`, root} {
			if err := registry.DeleteKey(registry.CURRENT_USER, p); err != nil && !errors.Is(err, registry.ErrNotExist) {
				t.Errorf("cleanup %s: %v", p, err)
			}
		}
	})
	return Run{Root: root}
}

func status(t *testing.T, r Run) (State, string) {
	t.Helper()
	st, exe, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st, exe
}

func setApproval(t *testing.T, r Run, first byte) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, r.approved(), registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v := make([]byte, 12)
	v[0] = first
	v[4] = 0x5a // a time stamp, as the Task Manager writes it
	if err := k.SetBinaryValue(Name, v); err != nil {
		t.Fatal(err)
	}
}

func TestEnableDisable(t *testing.T) {
	r := testRun(t)
	if st, _ := status(t, r); st != Off {
		t.Fatalf("fresh: %v", st)
	}
	exe := `C:\Tools\DuxNav\duxnav.exe`
	if err := r.Enable(exe); err != nil {
		t.Fatal(err)
	}
	if st, got := status(t, r); st != On || got != exe {
		t.Fatalf("enabled: %v %q", st, got)
	}
	if cmd, _ := readString(r.run(), Name); cmd != `"`+exe+`" --autostart` {
		t.Fatalf("command %q", cmd)
	}
	if _, err := readBinary(r.approved(), Name); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("approval written without one before: %v", err)
	}
	if err := r.Disable(); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(t, r); st != Off {
		t.Fatalf("disabled: %v", st)
	}
	if err := r.Disable(); err != nil {
		t.Fatalf("disable twice: %v", err)
	}
}

// TestTaskManager: an approval with an odd first byte is Disabled; Enable
// enables it again, Disable removes it.
func TestTaskManager(t *testing.T) {
	r := testRun(t)
	exe := `C:\Tools\DuxNav\duxnav.exe`
	if err := r.Enable(exe); err != nil {
		t.Fatal(err)
	}
	setApproval(t, r, 2)
	if st, _ := status(t, r); st != On {
		t.Fatalf("approved: %v", st)
	}
	setApproval(t, r, 3)
	if st, got := status(t, r); st != Disabled || got != exe {
		t.Fatalf("disabled in the Task Manager: %v %q", st, got)
	}
	if err := r.Enable(exe); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(t, r); st != On {
		t.Fatalf("enabled again: %v", st)
	}
	if b, err := readBinary(r.approved(), Name); err != nil || len(b) != 12 || b[0] != 2 {
		t.Fatalf("approval %x %v", b, err)
	}
	setApproval(t, r, 3)
	if err := r.Disable(); err != nil {
		t.Fatal(err)
	}
	if _, err := readBinary(r.approved(), Name); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("approval left: %v", err)
	}
	if st, _ := status(t, r); st != Off {
		t.Fatalf("off: %v", st)
	}
}

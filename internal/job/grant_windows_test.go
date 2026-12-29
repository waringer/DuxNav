package job

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// Two real folders that swap their names, once before the Grant and once
// before its Undo: the other one keeps its rights. With the first one back
// "Retry" does it.
func TestGrantOtherFolder(t *testing.T) {
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	top := t.TempDir()
	a, b := filepath.Join(top, "a"), filepath.Join(top, "b")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { setDACL(t, p, "D:P(A;OICI;FA;;;"+me+")") }) // so that it can be removed
		setDACL(t, p, "D:P(A;OICI;0x110080;;;"+me+")")                 // may be renamed, but not listed
	}
	if _, err := os.ReadDir(a); err == nil {
		t.Skip("this account reads the folder whatever its rights")
	}
	swap := func() {
		t.Helper()
		for _, r := range [][2]string{{a, a + "2"}, {b, a}, {a + "2", b}} {
			if err := testtemp.Rename(r[0], r[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	place, err := platform.RealFolder(a)
	if err != nil {
		t.Fatal(err)
	}
	q := newQueue(t, Config{FS: local.FS{}})
	refused := func(s Spec) Info {
		t.Helper()
		wasA, wasB := daclOf(t, a), daclOf(t, b)
		swap()
		id := q.Add(withAsk(s))
		if f := failure(t, q, id); !errors.Is(f.Err, platform.ErrNotThere) || !f.CanRetry {
			t.Errorf("%v: failure %+v", s.Kind, f)
		}
		if daclOf(t, a) != wasB || daclOf(t, b) != wasA {
			t.Errorf("%v: changed: %s, %s", s.Kind, daclOf(t, a), daclOf(t, b))
		}
		swap()
		q.Answer(id, Retry)
		i := wait(t, q, id)
		noErrors(t, i)
		return i
	}
	was := daclOf(t, a)
	i := refused(GrantSpec(a, place))
	if _, err := os.ReadDir(a); err != nil || len(i.Undo) != 1 {
		t.Fatalf("not granted: %v, undo %v", err, i.Undo)
	}
	u, _ := UndoSpec(i.Undo)
	refused(u)
	if s := daclOf(t, a); s != was {
		t.Errorf("taken back: %s, was %s", s, was)
	}
}

// With real rights: a folder only the system may read opens for its owner,
// with what inherits from it; one that denies its owner is left as it was.
func TestGrantReal(t *testing.T) {
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	set := func(path, sddl string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			t.Fatal(err)
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) string {
		t.Helper()
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	for sddl, opens := range map[string]bool{
		"D:P(A;OICI;FA;;;SY)":                     true,
		"D:P(D;;CC;;;" + me + ")(A;OICI;FA;;;SY)": false, // CC: list folder
	} {
		dir := filepath.Join(t.TempDir(), "dir")
		sub := filepath.Join(dir, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "f.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { set(dir, "D:P(A;OICI;FA;;;"+me+")") }) // so that it can be removed
		set(dir, sddl)
		was := get(dir)
		if _, err := os.ReadDir(dir); err == nil {
			t.Skip("this account reads the folder whatever its rights")
		}
		q := newQueue(t, Config{FS: local.FS{}})
		place, err := platform.RealFolder(dir)
		if err != nil {
			t.Fatal(err)
		}
		id := q.Add(withAsk(GrantSpec(dir, place)))
		if !opens {
			if f := failure(t, q, id); !strings.Contains(f.Error.Error(), "nothing was changed") {
				t.Errorf("failure %v", f.Error)
			}
			q.Answer(id, SkipError)
			wait(t, q, id)
			if s := get(dir); s != was {
				t.Errorf("left %s, was %s", s, was)
			}
			continue
		}
		i := wait(t, q, id)
		noErrors(t, i)
		if b, err := os.ReadFile(filepath.Join(sub, "f.txt")); err != nil || string(b) != "x" {
			t.Errorf("the file below: %q, %v", b, err)
		}
		if err := os.WriteFile(filepath.Join(sub, "new.txt"), nil, 0o644); err == nil {
			t.Error("the right includes writing")
		}
		undoAsked(t, q, i.Undo)
		if s := get(dir); s != was {
			t.Errorf("taken back: %s, was %s", s, was)
		}
		if _, err := os.ReadDir(dir); err == nil {
			t.Error("the folder still opens")
		}
	}
}

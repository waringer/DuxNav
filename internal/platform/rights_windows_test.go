//go:build windows

package platform

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// guests stands in for the account that gets the right.
const guests = "S-1-5-32-546"

func rightsTree(t *testing.T) (dir, me string) {
	t.Helper()
	me, err := CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(t.TempDir(), "dir")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "f.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, me
}

// at is whatever folder lies at path.
func at(path string) Folder { return Folder{Path: path} }

// Two folders that swap their names after RealFolder: the calls refuse the
// other one, whatever its rights, and work again once the first is back.
func TestRightsOtherFolder(t *testing.T) {
	for _, denied := range []bool{false, true} {
		a, me := rightsTree(t)
		b := filepath.Join(filepath.Dir(a), "other")
		if err := os.Mkdir(b, 0o755); err != nil {
			t.Fatal(err)
		}
		sddl := "D:P(A;OICI;FR;;;BG)(A;OICI;FA;;;" + me + ")"
		if denied { // may be renamed, but not listed
			sddl = "D:P(A;OICI;FR;;;BG)(A;OICI;0x110080;;;" + me + ")"
		}
		for _, p := range []string{a, b} {
			setDACL(t, p, sddl)
			t.Cleanup(func() { setDACL(t, p, "D:P(A;OICI;FA;;;"+me+")") })
		}
		f, err := RealFolder(a)
		if err != nil || f.ID == "" {
			t.Fatalf("RealFolder = %+v, %v", f, err)
		}
		swap := func() {
			t.Helper()
			for _, r := range [][2]string{{a, a + "2"}, {b, a}, {a + "2", b}} {
				if err := os.Rename(r[0], r[1]); err != nil {
					t.Fatal(err)
				}
			}
		}
		for name, call := range rightsCalls {
			wasA, wasB := daclOf(t, a), daclOf(t, b)
			swap()
			if err := call(f); !errors.Is(err, ErrNotThere) {
				t.Errorf("denied %v: %s = %v, want ErrNotThere", denied, name, err)
			}
			if daclOf(t, a) != wasB || daclOf(t, b) != wasA {
				t.Errorf("denied %v: %s changed the rights: %s, %s", denied, name, daclOf(t, a), daclOf(t, b))
			}
			if name == "UserRights" { // without an ID only the place counts
				if err := call(at(f.Path)); err != nil {
					t.Errorf("denied %v: %s without an ID = %v", denied, name, err)
				}
			}
			swap()
			if err := call(f); err != nil {
				t.Errorf("denied %v: %s of the folder itself = %v", denied, name, err)
			}
		}
	}
}

// Granting must not follow a junction in the folder: what it leads to is
// not part of it.
func TestGrantReadNotThroughJunction(t *testing.T) {
	dir, me := rightsTree(t)
	out := filepath.Join(filepath.Dir(dir), "out")
	if err := os.MkdirAll(filepath.Join(out, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Unprotected as folders are: only that would take the entry over.
	setDACL(t, out, "D:(A;OICI;FA;;;"+me+")")
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, "j"), out).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, b)
	}
	before, beforeIn := daclOf(t, out), daclOf(t, filepath.Join(out, "in"))
	if _, _, err := GrantRead(at(dir), guests); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(daclOf(t, filepath.Join(dir, "sub")), ";;;BG)") {
		t.Fatal("sub did not inherit")
	}
	if s := daclOf(t, out); s != before {
		t.Errorf("the target of the junction: %s, was %s", s, before)
	}
	if s := daclOf(t, filepath.Join(out, "in")); s != beforeIn {
		t.Errorf("a folder in the target: %s, was %s", s, beforeIn)
	}
}

// The entry reaches what inherits, not a protected folder; the other
// entries stay, and SetUserRights brings back exactly what was there.
func TestGrantRead(t *testing.T) {
	_, me := rightsTree(t)
	for _, sddl := range []string{
		"D:P(A;OICI;FA;;;" + me + ")",
		"D:(A;OICI;FA;;;" + me + ")", // inherits itself
		"D:P(D;;WD;;;BG)(D;;WD;;;BU)(A;;FR;;;BG)(A;OICI;FA;;;" + me + ")(A;OICI;FR;;;SY)", // own entries of the account
	} {
		dir, _ := rightsTree(t)
		sub, closed := filepath.Join(dir, "sub"), filepath.Join(dir, "closed")
		if err := os.Mkdir(closed, 0o755); err != nil {
			t.Fatal(err)
		}
		setDACL(t, closed, "D:P(A;OICI;FA;;;"+me+")")
		setDACL(t, dir, sddl)
		was, wasClosed := daclOf(t, dir), daclOf(t, closed)
		before, after, err := GrantRead(at(dir), guests)
		if err != nil {
			t.Fatal(err)
		}
		if before == after {
			t.Errorf("%s: before = after", sddl)
		}
		got := daclOf(t, dir)
		if !strings.Contains(got, "(A;OICI;0x1200a9;;;BG)") || strings.HasPrefix(got, "D:P") != strings.HasPrefix(sddl, "D:P") {
			t.Errorf("%s: became %s", sddl, got)
		}
		if strings.LastIndex(got, "(D;") > strings.Index(got, "(A;OICI;0x1200a9;;;BG)") {
			t.Errorf("the new entry goes before one that denies: %s", got)
		}
		if strings.Replace(got, "(A;OICI;0x1200a9;;;BG)", "", 1) != was {
			t.Errorf("other entries changed: %s, was %s", got, was)
		}
		for _, p := range []string{sub, filepath.Join(sub, "f.txt")} {
			if s := daclOf(t, p); !strings.Contains(s, "0x1200a9;;;BG)") {
				t.Errorf("%s did not inherit: %s", p, s)
			}
		}
		if s := daclOf(t, closed); s != wasClosed {
			t.Errorf("protected folder: %s, was %s", s, wasClosed)
		}
		b2, a2, err := GrantRead(at(dir), guests)
		if err != nil || b2 != after || a2 != after || daclOf(t, dir) != got {
			t.Errorf("granted again: %v, %s", err, daclOf(t, dir))
		}
		if err := SetUserRights(at(dir), guests, before); err != nil {
			t.Fatal(err)
		}
		if s := daclOf(t, dir); s != was {
			t.Errorf("taken back: %s, was %s", s, was)
		}
		if s := daclOf(t, filepath.Join(sub, "f.txt")); strings.Contains(s, "0x1200a9;;;BG)") {
			t.Errorf("file still has it: %s", s)
		}
	}
}

// An entry that does not reach all that is below is not enough.
func TestGrantReadPartly(t *testing.T) {
	for _, flags := range []string{"", "OI", "CI", "OICINP", "OICIIO"} {
		dir, me := rightsTree(t)
		setDACL(t, dir, "D:P(A;"+flags+";0x1200a9;;;BG)(A;OICI;FA;;;"+me+")")
		if before, after, err := GrantRead(at(dir), guests); err != nil || before == after {
			t.Errorf("%q: %v, nothing added", flags, err)
		}
	}
}

// A denying entry removed by hand comes back in front.
func TestSetUserRightsDeny(t *testing.T) {
	dir, me := rightsTree(t)
	setDACL(t, dir, "D:P(D;;WD;;;BG)(A;OICI;FA;;;"+me+")")
	was := daclOf(t, dir)
	before, _, err := GrantRead(at(dir), guests)
	if err != nil {
		t.Fatal(err)
	}
	setDACL(t, dir, "D:P(A;OICI;FA;;;"+me+")")
	if err := SetUserRights(at(dir), guests, before); err != nil {
		t.Fatal(err)
	}
	if s := daclOf(t, dir); s != was {
		t.Errorf("%s, was %s", s, was)
	}
}

// UserRights tells the own entries of the account only; taking them back
// leaves an account added since.
func TestUserRights(t *testing.T) {
	dir, me := rightsTree(t)
	setDACL(t, dir, "D:P(A;OICI;FA;;;"+me+")")
	before, after, err := GrantRead(at(dir), guests)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := UserRights(at(dir), guests); err != nil || r != after {
		t.Errorf("after: %q, %v, want %q", r, err, after)
	}
	if r, err := UserRights(at(filepath.Join(dir, "sub")), guests); err != nil || r != "" {
		t.Errorf("inherited: %q, %v", r, err)
	}
	if _, _, err := GrantRead(at(dir), "S-1-5-32-545"); err != nil {
		t.Fatal(err)
	}
	if r, err := UserRights(at(dir), guests); err != nil || r != after {
		t.Errorf("with another account: %q, %v, want %q", r, err, after)
	}
	if err := SetUserRights(at(dir), guests, before); err != nil {
		t.Fatal(err)
	}
	if r, err := UserRights(at(dir), guests); err != nil || r != before {
		t.Errorf("taken back: %q, %v, want %q", r, err, before)
	}
	if s := daclOf(t, dir); !strings.Contains(s, ";;;BU)") || strings.Contains(s, ";;;BG)") {
		t.Errorf("became %s", s)
	}
	if _, err := UserRights(at(filepath.Join(dir, "missing")), guests); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestRightsErrors(t *testing.T) {
	dir, me := rightsTree(t)
	was := daclOf(t, dir)
	_, foreign, err := GrantRead(at(filepath.Join(dir, "sub")), me)
	if err != nil {
		t.Fatal(err)
	}
	_, users, err := GrantRead(at(filepath.Join(dir, "sub")), "S-1-5-32-545") // as long as guests
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"x", "00", "0000ffff00000000", foreign, users} {
		if err := SetUserRights(at(dir), guests, r); !errors.Is(err, errBadRights) {
			t.Errorf("%q: %v", r, err)
		}
	}
	if _, _, err := GrantRead(at(dir), "nobody"); err == nil {
		t.Error("a bad SID passed")
	}
	if s := daclOf(t, dir); s != was {
		t.Errorf("changed: %s, was %s", s, was)
	}
	if _, _, err := GrantRead(at(filepath.Join(dir, "missing")), guests); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	// me has the right to sub already: nothing would be written.
	for _, sid := range []string{guests, me} {
		if _, _, err := GrantRead(at(filepath.Join(dir, "sub.")), sid); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("sub. was taken for sub: %v", err)
		}
	}
}

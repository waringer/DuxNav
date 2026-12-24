package platform

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// What GrantRead relies on: Windows passes rights on that are set through a
// handle, also if the folder was renamed since. Only one that may list the
// folder holds it where it is.
func TestRightsByHandle(t *testing.T) {
	for _, hold := range []bool{true, false} {
		dir, me := rightsTree(t)
		setDACL(t, dir, "D:P(A;OICI;FA;;;"+me+")")
		access := uint32(windows.READ_CONTROL | windows.WRITE_DAC)
		if hold {
			access |= windows.FILE_LIST_DIRECTORY
		}
		h, err := openFolder(dir, access, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(dir, dir+"2"); (err != nil) != hold {
			t.Errorf("hold %v: rename: %v", hold, err)
		} else if err == nil {
			dir += "2"
		}
		up := filepath.Dir(dir)
		if err := os.Rename(up, up+"2"); err == nil {
			t.Errorf("hold %v: the folder above was renamed", hold)
			dir = filepath.Join(up+"2", filepath.Base(dir))
		}
		sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;0x1200a9;;;BG)(A;OICI;FA;;;" + me + ")")
		if err != nil {
			t.Fatal(err)
		}
		acl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
			t.Errorf("hold %v: %v", hold, err)
		}
		windows.CloseHandle(h)
		for _, p := range []string{dir, filepath.Join(dir, "sub"), filepath.Join(dir, "sub", "f.txt")} {
			if s := daclOf(t, p); !strings.Contains(s, "0x1200a9;;;BG)") {
				t.Errorf("hold %v: %s has not got it: %s", hold, p, s)
			}
		}
	}
}

// The owner may change the rights of a folder that gives it none, and anybody
// who may list the folder above can tell where it lies.
func TestOpenFolderDenied(t *testing.T) {
	dir, me := rightsTree(t)
	setDACL(t, dir, "D:P(A;OICI;FA;;;SY)")
	t.Cleanup(func() { setDACL(t, dir, "D:P(A;OICI;FA;;;"+me+")") })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("this account reads the folder whatever its rights")
	}
	for _, access := range []uint32{windows.READ_CONTROL | windows.WRITE_DAC, windows.READ_CONTROL, windows.FILE_READ_ATTRIBUTES} {
		h, err := openFolder(dir, access, true)
		if err != nil {
			t.Errorf("access %#x: %v", access, err)
			continue
		}
		if p, err := HandlePath(h); err != nil || filepath.Base(p) != "dir" {
			t.Errorf("access %#x: path %q, %v", access, p, err)
		}
		if access&windows.FILE_READ_ATTRIBUTES != 0 && HandleID(h) == "" {
			t.Errorf("access %#x: no ID", access)
		}
		windows.CloseHandle(h)
	}
	if _, err := openFolder(filepath.Join(filepath.Dir(dir), "missing"), windows.READ_CONTROL, true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

// An empty folder can become a junction while it is open: its rights do not
// reach the target then.
func TestOpenFolderBecomesLink(t *testing.T) {
	top := t.TempDir()
	dir, out := filepath.Join(top, "dir"), filepath.Join(top, "out")
	for _, p := range []string{dir, out} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h, err := openFolder(dir, windows.READ_CONTROL|windows.WRITE_DAC, false)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	// mklink cannot do it in place: take the data of a real junction.
	j := filepath.Join(top, "j")
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", j, out).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, b)
	}
	flags := uint32(windows.FILE_FLAG_BACKUP_SEMANTICS | windows.FILE_FLAG_OPEN_REPARSE_POINT)
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	jh, err := windows.CreateFile(windows.StringToUTF16Ptr(j), windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(jh)
	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(jh, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		t.Fatal(err)
	}
	dh, err := windows.CreateFile(windows.StringToUTF16Ptr(dir), windows.FILE_WRITE_ATTRIBUTES, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		t.Fatal(err)
	}
	const setReparsePoint = 0x900a4
	err = windows.DeviceIoControl(dh, setReparsePoint, &buf[0], n, nil, 0, &n, nil)
	windows.CloseHandle(dh)
	if err != nil {
		t.Skipf("cannot be made in place: %v", err)
	}
	before := daclOf(t, out)
	sd, err := windows.SecurityDescriptorFromString("D:(A;OICI;0x1200a9;;;BG)(A;OICI;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, _ := sd.DACL()
	if err := os.Mkdir(filepath.Join(out, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	in := daclOf(t, filepath.Join(out, "in"))
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Log(err)
	}
	if daclOf(t, out) != before {
		t.Error("the target of the junction changed")
	}
	if daclOf(t, filepath.Join(out, "in")) != in {
		t.Errorf("a folder in the target changed: %s, was %s", daclOf(t, filepath.Join(out, "in")), in)
	}
}

func mkJunction(t *testing.T, path, target string) {
	t.Helper()
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, b)
	}
}

// RealFolder resolves links and short names, also of a folder that denies all.
func TestRealFolder(t *testing.T) {
	dir, me := rightsTree(t)
	want, err := FinalPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(filepath.Dir(dir), "j")
	mkJunction(t, j, dir)
	long := filepath.Join(filepath.Dir(dir), "a long folder name")
	if err := os.Mkdir(long, 0o755); err != nil {
		t.Fatal(err)
	}
	setDACL(t, dir, "D:P(A;OICI;FA;;;SY)")
	t.Cleanup(func() { setDACL(t, dir, "D:P(A;OICI;FA;;;"+me+")") })
	id := ""
	for _, p := range []string{dir, j, strings.ToUpper(dir), strings.ReplaceAll(dir, `\`, "/")} {
		got, err := RealFolder(p)
		if id == "" {
			id = got.ID
		}
		if err != nil || got.Path != want || got.ID != id || id == "" {
			t.Errorf("RealFolder(%s) = %+v, %v, want %s, ID %q", p, got, err, want, id)
		}
	}
	if other, err := RealFolder(long); err != nil || other.ID == id {
		t.Errorf("another folder: %+v, %v", other, err)
	}
	buf := make([]uint16, 300)
	if n, err := windows.GetShortPathName(windows.StringToUTF16Ptr(long), &buf[0], uint32(len(buf))); err != nil {
		t.Errorf("short name: %v", err)
	} else if got, err := RealFolder(windows.UTF16ToString(buf[:n])); err != nil || filepath.Base(got.Path) != "a long folder name" {
		t.Errorf("of the short name: %+v, %v", got, err)
	}
	if _, err := RealFolder(filepath.Join(long, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

// rightsCalls are the calls that must not be redirected.
var rightsCalls = map[string]func(f Folder) error{
	"GrantRead":     func(f Folder) error { _, _, err := GrantRead(f, guests); return err },
	"UserRights":    func(f Folder) error { _, err := UserRights(f, guests); return err },
	"SetUserRights": func(f Folder) error { return SetUserRights(f, guests, "") },
}

// The rights calls refuse a path that leads elsewhere.
func TestRightsNotThroughLink(t *testing.T) {
	dir, me := rightsTree(t)
	setDACL(t, dir, "D:P(A;OICI;FR;;;BG)(A;OICI;FA;;;"+me+")")
	top := filepath.Dir(dir)
	mkJunction(t, filepath.Join(top, "j"), dir)
	mkJunction(t, filepath.Join(top, "up"), top)
	was := daclOf(t, dir)
	for name, call := range rightsCalls {
		for _, p := range []string{filepath.Join(top, "j"), filepath.Join(top, "up", "dir"), filepath.Join(top, "j", "sub")} {
			if err := call(at(p)); !errors.Is(err, ErrNotThere) {
				t.Errorf("%s(%s) = %v, want ErrNotThere", name, p, err)
			}
		}
	}
	if s := daclOf(t, dir); s != was {
		t.Errorf("changed: %s, was %s", s, was)
	}
}

// A junction that takes the place of the folder after the check changes
// nothing at its target. A folder the caller may list cannot be replaced at
// all; the rights of another one change where it is now.
func TestRightsNotRedirected(t *testing.T) {
	for _, held := range []bool{true, false} {
		for name, call := range rightsCalls {
			dir, me := rightsTree(t)
			out := filepath.Join(filepath.Dir(dir), "out")
			if err := os.MkdirAll(filepath.Join(out, "in"), 0o755); err != nil {
				t.Fatal(err)
			}
			setDACL(t, out, "D:(A;OICI;FR;;;BG)(A;OICI;FA;;;"+me+")")
			now := dir
			setDACL(t, dir, "D:P(A;OICI;FR;;;BG)(A;OICI;FA;;;"+me+")")
			if !held {
				now = dir + "2"
				setDACL(t, dir, "D:P(A;OICI;FR;;;BG)(A;OICI;0x110080;;;"+me+")") // delete, but not list
				t.Cleanup(func() { setDACL(t, now, "D:P(A;OICI;FA;;;"+me+")") })
			}
			wasOut, wasIn, was := daclOf(t, out), daclOf(t, filepath.Join(out, "in")), daclOf(t, dir)
			swapped := false
			rightsOpened = func() {
				if err := os.Rename(dir, dir+"2"); err == nil {
					swapped = true
					mkJunction(t, dir, out)
				}
			}
			err := call(at(dir))
			rightsOpened = func() {}
			if err != nil || swapped == held {
				t.Fatalf("%s, held %v: %v, swapped %v", name, held, err, swapped)
			}
			if daclOf(t, out) != wasOut || daclOf(t, filepath.Join(out, "in")) != wasIn {
				t.Errorf("%s, held %v: the target of the junction changed", name, held)
			}
			if (daclOf(t, now) != was) != (name != "UserRights") {
				t.Errorf("%s, held %v: the folder has %s, was %s", name, held, daclOf(t, now), was)
			}
		}
	}
}

// GrantRead tells by its rights whether an entry was written despite an error.
func TestGrantReadFailsLate(t *testing.T) {
	defer func(f func(windows.Handle, windows.SE_OBJECT_TYPE, windows.SECURITY_INFORMATION, *windows.SID, *windows.SID, *windows.ACL, *windows.ACL) error) {
		setSecurityInfo = f
	}(setSecurityInfo)
	busy := errors.New("busy")
	for _, written := range []bool{true, false} {
		dir, _ := rightsTree(t)
		setSecurityInfo = func(h windows.Handle, o windows.SE_OBJECT_TYPE, i windows.SECURITY_INFORMATION, a, b *windows.SID, c, d *windows.ACL) error {
			if written {
				if err := windows.SetSecurityInfo(h, o, i, a, b, c, d); err != nil {
					t.Fatal(err)
				}
			}
			return busy
		}
		before, after, err := GrantRead(at(dir), guests)
		if !errors.Is(err, busy) || (before != after) != written {
			t.Errorf("written %v: %q, %q, %v", written, before, after, err)
		}
		if now, err := UserRights(at(dir), guests); err != nil || now != after {
			t.Errorf("written %v: has %q, %v, want %q", written, now, err, after)
		}
	}
}

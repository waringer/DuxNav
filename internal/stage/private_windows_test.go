package stage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// accounts returns the SIDs in the DACL of path, sorted, and whether it is
// closed to the rights of the folder above.
func accounts(t *testing.T, path string) (sids []string, protected bool) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	ctl, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("%s: no DACL, %v", path, err)
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		sids = append(sids, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
	}
	slices.Sort(sids)
	return sids, ctl&windows.SE_DACL_PROTECTED != 0
}

// Other users cannot read a copy, also where the temp folder lets them.
func TestOpenCopyPrivate(t *testing.T) {
	tmp := fakeTemp(t)
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + me + ")(A;OICI;0x1200a9;;;BU)(A;OICI;0x1301bf;;;AU)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	share := func() {
		t.Helper()
		if err := windows.SetNamedSecurityInfo(tmp, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
			t.Fatal(err)
		}
	}
	share()
	const users = "S-1-5-32-545"
	write(t, filepath.Join(tmp, "probe"), "x")
	if got, _ := accounts(t, filepath.Join(tmp, "probe")); !slices.Contains(got, users) {
		t.Fatalf("the temp folder passes on %v, not %s", got, users)
	}

	want := []string{me, "S-1-5-18", "S-1-5-32-544"}
	slices.Sort(want)
	src := source("a.txt", "secret")
	src.Zone = []byte("[ZoneTransfer]\r\nZoneId=3\r\n")
	p, err := OpenCopy(t.Context(), src, noProgress)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { RemoveCopies() })
	check := func(what string) {
		t.Helper()
		if got, protected := accounts(t, filepath.Dir(p)); !slices.Equal(got, want) || !protected {
			t.Errorf("%s: folder: %v, protected %v; want %v", what, got, protected, want)
		}
		if got, _ := accounts(t, p); !slices.Equal(got, want) {
			t.Errorf("%s: copy: %v, want %v", what, got, want)
		}
	}
	check("new")
	// Windows passes rights on to what exists already, too.
	share()
	check("temp folder changed")
}

// A junction under the name of the folder leads the copy nowhere.
func TestOpenCopyJunction(t *testing.T) {
	fakeTemp(t)
	dir, target := fakeRandom(t), t.TempDir()
	if err := (local.FS{}).Junction(target, dir); err != nil {
		t.Fatal(err)
	}
	if p, err := OpenCopy(t.Context(), source("a", "secret"), noProgress); p != "" || !errors.Is(err, fs.ErrExist) {
		t.Errorf("%q, %v; want fs.ErrExist", p, err)
	}
	if es, err := os.ReadDir(target); err != nil || len(es) > 0 {
		t.Errorf("the target holds %v, %v", es, err)
	}
	if _, err := os.Lstat(dir); err != nil {
		t.Errorf("the junction is gone: %v", err)
	}
}

// A copy that a program keeps open stays, and goes with the next try; the
// others go at once.
func TestRemoveCopiesLocked(t *testing.T) {
	fakeTemp(t)
	var paths []string
	for range 3 {
		p, err := OpenCopy(t.Context(), source("a", "x"), noProgress)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	name, err := windows.UTF16PtrFromString(paths[1])
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveCopies(); err == nil {
		t.Error("no error for the open copy")
	}
	for i, p := range paths {
		if _, err := os.Stat(p); (err == nil) != (i == 1) {
			t.Errorf("copy %d: %v", i, err)
		}
	}
	windows.CloseHandle(h)
	if err := RemoveCopies(); err != nil {
		t.Error(err)
	}
	wantEmpty(t, "closed")
}

package testtemp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A temp folder below a hidden folder is replaced by one without; one given
// with short names by its long form; a suitable one stays.
func TestSuitable(t *testing.T) {
	root := longPath(t.TempDir())
	if hiddenOnWay(root) {
		t.Skipf("the temp folder %s is below a hidden folder", root)
	}

	if dir, _ := suitable(root); dir != "" {
		t.Fatalf("suitable folder replaced by %q", dir)
	}

	hid := filepath.Join(root, "Hidden Data")
	tmp := filepath.Join(hid, "Temp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	u, _ := windows.UTF16PtrFromString(hid)
	if err := windows.SetFileAttributes(u, windows.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	dir, created := suitable(tmp)
	if dir == "" || hiddenOnWay(dir) || strings.HasPrefix(dir, hid) {
		t.Fatalf("below a hidden folder: %q", dir)
	}
	if created {
		os.RemoveAll(dir)
	}

	// Given by its short name (if the volume has 8.3 names): the long one.
	vis := filepath.Join(root, "Visible Data")
	if err := os.MkdirAll(vis, 0o755); err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_PATH)
	in, _ := windows.UTF16PtrFromString(vis)
	n, err := windows.GetShortPathName(in, &buf[0], uint32(len(buf)))
	short := windows.UTF16ToString(buf[:n])
	if err != nil || short == "" || strings.EqualFold(short, vis) {
		t.Skip("no 8.3 names on this volume")
	}
	if dir, created := suitable(short); !strings.EqualFold(dir, vis) || created {
		t.Fatalf("short %q: %q (created %v), want %q", short, dir, created, vis)
	}
}

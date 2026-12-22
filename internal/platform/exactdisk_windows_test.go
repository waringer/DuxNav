package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// DiskFree asks for the folder itself: "only." is found, though there is no
// folder only.
func TestDiskFreeExact(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	if err := os.Mkdir(`\\?\`+dir+`\only.`, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, total, err := DiskFree(filepath.Join(dir, "only.")); err != nil || total == 0 {
		t.Errorf("total %d, %v", total, err)
	}
}

// A folder or file whose name ends with a dot or a space gets the icon of
// its type, not none and not that of its neighbor.
func TestIconIndexInexact(t *testing.T) {
	done, err := IconThread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	for _, n := range []string{"only.", "sp ", "x.txt"} { // the folder x.txt beside the file "x.txt."
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(long+"x.txt.", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	folder, err1 := IconIndex("x", true, false)
	text, err2 := IconIndex("x.txt", false, false)
	if err1 != nil || err2 != nil || folder == text {
		t.Fatalf("types: %d %v, %d %v", folder, err1, text, err2)
	}
	for _, c := range []struct {
		name string
		dir  bool
		want IconID
	}{{"only.", true, folder}, {"sp ", true, folder}, {"only.", false, folder}, {"x.txt.", false, text}} {
		path := filepath.Join(dir, c.name)
		if id, err := IconIndex(path, c.dir, true); err != nil || id != c.want {
			t.Errorf("%q, dir %v: icon %d, %v; want %d", c.name, c.dir, id, err, c.want)
		}
		if id, err := IconOverlay(path); err != nil || id.Overlay() != 0 {
			t.Errorf("%q: overlay %d, %v", c.name, id, err)
		}
	}
	if _, err := IconIndex(filepath.Join(dir, "gone."), false, true); err == nil {
		t.Error("gone.: no error")
	}
}

// The icons of foo\x.ico are not taken for those of "foo.\x.ico".
func TestIconsInexact(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	ico, err := os.ReadFile(filepath.Join("..", "..", "assets", "icon", "duxnav.ico"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"foo", "foo."} {
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(long+n+`\x.ico`, ico, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := IconCount(filepath.Join(dir, "foo", "x.ico")); n != 1 || err != nil {
		t.Fatalf("foo: %d icons, %v, want 1", n, err)
	}
	bad := filepath.Join(dir, "foo.", "x.ico")
	if n, err := IconCount(bad); n != 0 || !errors.Is(err, winpath.ErrInexact) {
		t.Errorf("IconCount = %d, %v", n, err)
	}
	if _, err := FileIconIndex(bad, 0); !errors.Is(err, winpath.ErrInexact) {
		t.Errorf("FileIconIndex: %v", err)
	}
}

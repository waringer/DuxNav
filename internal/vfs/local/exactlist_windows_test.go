package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestExactLinkKinds: Exact takes the kind of a link from the link itself and
// does not touch its target, which may lie on a server. FS asks the target and
// comes to the same: Windows does not follow a link of the wrong kind.
func TestExactLinkKinds(t *testing.T) {
	dir := t.TempDir()
	folder, file := filepath.Join(dir, "folder"), filepath.Join(dir, "file")
	os.Mkdir(folder, 0o755)
	os.WriteFile(file, nil, 0o644)
	links := filepath.Join(dir, "links")
	os.Mkdir(links, 0o755)
	want := map[string]bool{} // is it a folder?
	link := func(name, target string, dir bool) {
		mkSymlink(t, target, filepath.Join(links, name), dir)
		want[name] = dir
	}
	gone := filepath.Join(dir, "gone")
	const share = `\\duxnav.invalid\share\x`
	link("file", file, false)
	link("folder", folder, true)
	link("file gone", gone, false)
	link("folder gone", gone, true)
	link("file to folder", folder, false)
	link("folder to file", file, true)
	link("file on share", share, false)
	link("folder on share", share, true)
	for name, target := range map[string]string{"junction": folder, "junction gone": gone} {
		if err := (FS{}).Junction(target, filepath.Join(links, name)); err != nil {
			t.Fatal(err)
		}
		want[name] = true
	}

	asked := 0
	old := statTarget
	defer func() { statTarget = old }()
	statTarget = func(p string) (fs.FileInfo, error) {
		asked++
		if n := filepath.Base(p); n == "file on share" || n == "folder on share" {
			return nil, fs.ErrNotExist // nothing goes to the network
		}
		return old(p)
	}
	check := func(how string, e vfs.Entry, dir bool) {
		t.Helper()
		if !e.Has(vfs.AttrLink) || e.IsDir() != dir {
			t.Errorf("%s: %s: link %v, folder %v, want a link and %v", how, e.Name, e.Has(vfs.AttrLink), e.IsDir(), dir)
		}
	}
	for _, f := range []struct {
		name string
		fsys interface {
			vfs.Provider
			ListChecked(context.Context, string, func(string) error, func([]vfs.Entry)) error
		}
	}{
		{"Exact", Exact{}},
		{"FS", FS{}},
	} {
		asked = 0
		n := 0
		each := func(how string) func([]vfs.Entry) {
			return func(es []vfs.Entry) {
				for _, e := range es {
					n++
					check(f.name+" "+how, e, want[e.Name])
				}
			}
		}
		if err := f.fsys.List(t.Context(), links, each("List")); err != nil {
			t.Error(err)
		}
		if err := f.fsys.ListChecked(t.Context(), links, anywhere, each("ListChecked")); err != nil {
			t.Error(err)
		}
		if n != 2*len(want) {
			t.Errorf("%s: %d links listed, want %d", f.name, n, 2*len(want))
		}
		for name, dir := range want {
			e, err := f.fsys.Stat(links, name)
			if err != nil {
				t.Error(err)
			}
			check(f.name+" Stat", e, dir)
		}
		if (asked > 0) != (f.name == "FS") {
			t.Errorf("%s: %d targets were touched", f.name, asked)
		}
	}
}

// TestListChecked: check gets where the folder really lies, before anything is
// listed, and its error is that of the call; OpenWatch does the same.
func TestListChecked(t *testing.T) {
	dir := t.TempDir()
	real, j := filepath.Join(dir, "real"), filepath.Join(dir, "j")
	os.Mkdir(real, 0o755)
	os.WriteFile(filepath.Join(real, "f"), nil, 0o644)
	if err := (FS{}).Junction(real, j); err != nil {
		t.Fatal(err)
	}
	no := errors.New("no")
	var at string
	refuse := func(p string) error { at = p; return no }
	same := func() bool {
		a, err := os.Stat(at)
		b, _ := os.Stat(real)
		return err == nil && os.SameFile(a, b) && filepath.Base(at) == "real"
	}
	err := FS{}.ListChecked(t.Context(), j, refuse, func([]vfs.Entry) { t.Error("listed") })
	if err != no || !same() {
		t.Errorf("ListChecked = %v, checked %q", err, at)
	}
	at = ""
	if run, err := (FS{}).OpenWatch(j, refuse); run != nil || err != no || !same() {
		t.Errorf("OpenWatch = %v, checked %q", err, at)
	}
	// Opening it for nobody else fails while another handle is open.
	name, _ := windows.UTF16PtrFromString(real)
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatalf("the folder is still open: %v", err)
	}
	windows.CloseHandle(h)
}

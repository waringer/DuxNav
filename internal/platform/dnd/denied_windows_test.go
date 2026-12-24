//go:build windows

package dnd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func setDACL(t *testing.T, path, sddl string) {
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

// TestDragDenied: files and folders the user may not read can be dragged,
// also together with others; a target gets their paths. Nothing but the data
// object of a drag takes them.
func TestDragDenied(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer initOLE(t)()
	root := t.TempDir()
	secret, open := filepath.Join(root, "secret"), filepath.Join(root, "open.txt")
	file, dir := filepath.Join(secret, "ä file.txt"), filepath.Join(secret, "dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, open} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lock := []string{file, dir, secret} // from the inside out
	t.Cleanup(func() {
		for _, p := range slices.Backward(lock) {
			setDACL(t, p, "D:P(A;OICI;FA;;;WD)")
		}
	})
	for _, p := range lock {
		setDACL(t, p, "D:P")
	}
	if _, err := os.Lstat(file); !errors.Is(err, fs.ErrPermission) {
		t.Skipf("the file is not denied: %v", err) // the tests run elevated, say
	}

	for _, paths := range [][]string{{file}, {dir}, {file, dir}, {secret}, {open, file}, {file, open, dir}} {
		data, free, err := dataObject(0, paths)
		if err != nil {
			t.Errorf("%q: %v", paths, err)
			continue
		}
		got, linkOnly := (&dropTarget{io: new(callIO)}).readPaths(data)
		if !slices.Equal(got, paths) || linkOnly {
			t.Errorf("a target gets %q (links only %v), want %q", got, linkOnly, paths)
		}
		free()
	}

	if obj, err := com.UIObjectOf(0, []string{file}, &iidIDataObject); !errors.Is(err, fs.ErrPermission) {
		com.Release(obj)
		t.Errorf("not for a drag: %v, want ErrPermission", err)
	}
	refused := func(path string, want error) {
		t.Helper()
		if _, free, err := dataObject(0, []string{path}); !errors.Is(err, want) {
			if err == nil {
				free()
			}
			t.Errorf("%s: %v, want %v", path, err, want)
		}
	}
	refused(filepath.Join(root, "gone.txt"), fs.ErrNotExist)
	refused(filepath.Join(secret, "foo."), winpath.ErrInexact)
}

// TestDragging: a target can tell our own drag while it runs.
func TestDragging(t *testing.T) {
	if Dragging() {
		t.Fatal("dragging without a drag")
	}
	dragging.active.Store(true)
	defer dragging.active.Store(false)
	if !Dragging() {
		t.Fatal("our own drag is not known")
	}
}

package platform

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func put(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func junction(t *testing.T, link, target string) {
	t.Helper()
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, b)
	}
}

func there(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// bothWays runs f with the way of newer Windows and with the older one.
func bothWays(t *testing.T, f func(t *testing.T)) {
	for _, plain := range []bool{false, true} {
		name := "ex"
		if plain {
			name = "plain"
		}
		t.Run(name, func(t *testing.T) {
			plainDisposition = plain
			defer func() { plainDisposition = false }()
			f(t)
		})
	}
}

// TestRemoveHandlePath: Windows tells the place also for a handle that may only
// delete.
func TestRemoveHandlePath(t *testing.T) {
	p := put(t, filepath.Join(t.TempDir(), "f.txt"))
	h, err := openEntry(p, windows.DELETE, 7, windows.FILE_OPEN_REPARSE_POINT)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if real, err := HandlePath(h); err != nil || !samePlace(real, p) {
		t.Errorf("HandlePath = %q, %v", real, err)
	}
}

// TestRemoveExactNoPlace: where the system cannot tell the place, nothing goes,
// and the error never says that the entry is gone.
func TestRemoveExactNoPlace(t *testing.T) {
	p := put(t, filepath.Join(t.TempDir(), "f.txt"))
	defer func() { placeOf = HandlePath }()
	for _, cause := range []error{windows.ERROR_INVALID_FUNCTION, windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND, windows.ERROR_ACCESS_DENIED} {
		placeOf = func(windows.Handle) (string, error) { return "", cause }
		err := RemoveExact(p)
		if !errors.Is(err, ErrNoPlace) || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), cause.Error()) || !there(p) {
			t.Errorf("%v: %v, still there: %v", cause, err, there(p))
		}
		if denied := cause == windows.ERROR_ACCESS_DENIED; errors.Is(err, fs.ErrPermission) != denied {
			t.Errorf("%v: is ErrPermission: %v", cause, !denied)
		}
	}
}

func TestRemoveExact(t *testing.T) {
	bothWays(t, func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "out")
		put(t, filepath.Join(out, "keep"))
		for _, c := range []struct {
			name string
			make func(p string)
		}{
			{"file", func(p string) { put(t, p) }},
			{"folder", func(p string) { os.Mkdir(p, 0o755) }},
			{"read-only file", func(p string) { put(t, p); os.Chmod(p, 0o444) }},
			{"read-only folder", func(p string) {
				os.Mkdir(p, 0o755)
				windows.SetFileAttributes(windows.StringToUTF16Ptr(p), windows.FILE_ATTRIBUTE_READONLY)
			}},
			{"junction", func(p string) { junction(t, p, out) }},
			{"junction to nothing", func(p string) {
				gone := filepath.Join(dir, "gone")
				os.Mkdir(gone, 0o755)
				junction(t, p, gone)
				os.Remove(gone)
			}},
			{"dot.", func(p string) { os.WriteFile(`\\?\`+p, nil, 0o644) }},
			{"space ", func(p string) { os.WriteFile(`\\?\`+p, nil, 0o644) }},
		} {
			p := filepath.Join(dir, c.name)
			c.make(p)
			if !there(`\\?\` + p) {
				t.Fatalf("%s: not made", c.name)
			}
			if err := RemoveExact(p); err != nil || there(`\\?\`+p) {
				t.Errorf("%s: %v", c.name, err)
			}
		}
		link := filepath.Join(dir, "link")
		if err := os.Symlink(out, link); err != nil {
			t.Logf("no symbolic links here: %v", err)
		} else if err := RemoveExact(link); err != nil || there(link) {
			t.Errorf("symbolic link: %v", err)
		}
		if !there(filepath.Join(out, "keep")) {
			t.Error("a target was emptied")
		}
	})
}

// TestRemoveExactHardLink: the other name of a read-only file stays read-only.
func TestRemoveExactHardLink(t *testing.T) {
	dir := t.TempDir()
	a, b := put(t, filepath.Join(dir, "a")), filepath.Join(dir, "b")
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	os.Chmod(a, 0o444)
	defer os.Chmod(b, 0o644)
	if err := RemoveExact(a); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(b); err != nil || fi.Mode()&0o200 != 0 {
		t.Errorf("other name: %v, %v", fi, err)
	}
}

// TestRemoveExactErrors: the errors are those of DeleteFile and
// RemoveDirectory; jobs ask by them. A file that stays keeps its attributes.
func TestRemoveExactErrors(t *testing.T) {
	bothWays(t, func(t *testing.T) {
		dir := t.TempDir()
		is := func(name string, err, want error) {
			t.Helper()
			var pe *fs.PathError
			if !errors.Is(err, want) || !errors.As(err, &pe) {
				t.Errorf("%s: %v, want %v", name, err, want)
			}
		}
		is("missing", RemoveExact(filepath.Join(dir, "missing")), fs.ErrNotExist)
		is("missing folder", RemoveExact(filepath.Join(dir, "missing", "f")), fs.ErrNotExist)
		put(t, filepath.Join(dir, "full", "f"))
		is("full", RemoveExact(filepath.Join(dir, "full")), windows.ERROR_DIR_NOT_EMPTY)

		used := put(t, filepath.Join(dir, "used"))
		os.Chmod(used, 0o444)
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(used), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		is("used", RemoveExact(used), windows.ERROR_SHARING_VIOLATION)
		windows.CloseHandle(h)
		if fi, err := os.Stat(used); err != nil || fi.Mode()&0o200 != 0 {
			t.Errorf("used: %v, %v", fi, err)
		}
		os.Chmod(used, 0o644)

		full := filepath.Join(dir, "full")
		windows.SetFileAttributes(windows.StringToUTF16Ptr(full), windows.FILE_ATTRIBUTE_READONLY)
		is("full, read-only", RemoveExact(full), windows.ERROR_DIR_NOT_EMPTY)
		if a, err := windows.GetFileAttributes(windows.StringToUTF16Ptr(full)); err != nil || a&windows.FILE_ATTRIBUTE_READONLY == 0 {
			t.Errorf("full, read-only: attributes %#x, %v", a, err)
		}
		windows.SetFileAttributes(windows.StringToUTF16Ptr(full), windows.FILE_ATTRIBUTE_NORMAL)
	})
}

// TestRemoveExactDenied: a denied file goes if its folder allows it, else the
// error is a missing right.
func TestRemoveExactDenied(t *testing.T) {
	dir, me := rightsTree(t)
	sub := filepath.Join(dir, "sub")
	f := filepath.Join(sub, "f.txt")
	t.Cleanup(func() { setDACL(t, sub, "D:P(A;OICI;FA;;;"+me+")") })
	setDACL(t, f, "D:P(A;;FA;;;SY)")
	setDACL(t, sub, "D:P(A;;0x1200a9;;;"+me+")") // read only
	if err := RemoveExact(f); err == nil {
		t.Skip("this account deletes whatever the rights")
	} else if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("denied: %v", err)
	}
	setDACL(t, sub, "D:P(A;;FA;;;"+me+")")
	if err := RemoveExact(f); err != nil || there(f) {
		t.Errorf("allowed by the folder: %v", err)
	}
}

// TestRemoveExactNotThroughLink: behind a junction nothing goes, whether it was
// there before or comes while the entry is open.
func TestRemoveExactNotThroughLink(t *testing.T) {
	top := t.TempDir()
	dir, out := filepath.Join(top, "dir"), filepath.Join(top, "out")
	keep := put(t, filepath.Join(out, "sub", "f"))
	junction(t, dir, out)
	for _, p := range []string{filepath.Join(dir, "sub", "f"), filepath.Join(dir, "sub")} {
		if err := RemoveExact(p); !errors.Is(err, ErrNotThere) {
			t.Errorf("%s: %v, want ErrNotThere", p, err)
		}
	}
	os.Remove(dir)
	f := put(t, filepath.Join(dir, "sub", "f"))
	swapped := false
	removeOpened = func() {
		if err := os.Rename(dir, dir+"2"); err != nil {
			t.Logf("held: %v", err)
			return
		}
		swapped = true
		junction(t, dir, out)
	}
	defer func() { removeOpened = func() {} }()
	if err := RemoveExact(f); err != nil {
		t.Errorf("swapped %v: %v", swapped, err)
	}
	if there(filepath.Join(dir+"2", "sub", "f")) {
		t.Error("the entry checked was not deleted")
	}
	if !there(keep) {
		t.Error("deleted behind the junction")
	}
}

// TestRemoveExactNames: short names and a drive for a folder name the same
// place.
func TestRemoveExactNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a long folder name")
	f := put(t, filepath.Join(dir, "a long file name.text"))
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(windows.StringToUTF16Ptr(f), &buf[0], 1024)
	if err != nil {
		t.Fatal(err)
	}
	if short := syscall.UTF16ToString(buf[:n]); filepath.Base(short) == filepath.Base(f) {
		t.Log("no short names here")
	} else if err := RemoveExact(short); err != nil || there(f) {
		t.Errorf("%s: %v", short, err)
	}

	put(t, f)
	drive := ""
	for c := 'Z'; c > 'D' && drive == ""; c-- {
		if d := string(c) + ":"; windows.GetDriveType(windows.StringToUTF16Ptr(d+`\`)) == windows.DRIVE_NO_ROOT_DIR &&
			exec.Command("subst", d, dir).Run() == nil {
			drive = d
		}
	}
	if drive == "" {
		t.Skip("no free drive")
	}
	defer exec.Command("subst", drive, "/D").Run()
	if err := RemoveExact(drive + `\` + filepath.Base(f)); err != nil || there(f) {
		t.Errorf("subst: %v", err)
	}
}

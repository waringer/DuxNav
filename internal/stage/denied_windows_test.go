//go:build windows

package stage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/windows"
)

// lockPath takes all rights to path from everybody until the test ends.
func lockPath(t *testing.T, path string) {
	t.Helper()
	set := func(sddl string) {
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
	t.Cleanup(func() { set("D:P(A;OICI;FA;;;WD)") })
	set("D:P")
}

// TestStageDenied: a source the user may not read is told from every other
// error, a denied write to the staging folder included.
func TestStageDenied(t *testing.T) {
	tmp := fakeTemp(t)
	src := t.TempDir()
	file, dir := filepath.Join(src, "file.txt"), filepath.Join(src, "dir")
	inner := filepath.Join(src, "secret", "inner.txt")
	free := filepath.Join(src, "free.txt")
	for _, p := range []string{file, free, inner, filepath.Join(dir, "a.txt"), filepath.Join(dir, "sub", "b.txt")} {
		write(t, p, "x")
	}
	lockPath(t, file)
	lockPath(t, filepath.Join(dir, "sub"))
	lockPath(t, inner)
	lockPath(t, filepath.Dir(inner))
	if _, err := os.ReadFile(file); !errors.Is(err, fs.ErrPermission) {
		t.Skipf("the file is not denied: %v", err) // the tests run elevated, say
	}

	for _, p := range []string{file, dir, inner} {
		staged, marks, d, err := Stage([]string{free, p})
		if !errors.Is(err, ErrSourceDenied) || !errors.Is(err, fs.ErrPermission) || staged != nil || marks != nil || d != "" {
			t.Errorf("%s: %q, %q, %v; want ErrSourceDenied", p, staged, d, err)
		}
		if _, err := os.Stat(filepath.Join(tmp, prefix+strconv.Itoa(os.Getpid()))); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: something stays staged: %v", p, err)
		}
	}
	if _, _, _, err := Stage([]string{filepath.Join(src, "gone")}); err == nil || errors.Is(err, ErrSourceDenied) {
		t.Errorf("missing source: %v", err)
	}

	// Without hard links too, where the copy names no side.
	if err := copyFile(file, filepath.Join(tmp, "copy.txt")); !errors.Is(err, ErrSourceDenied) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("copy of a denied file: %v", err)
	}

	// Writing is denied, not reading.
	if err := os.Mkdir(filepath.Join(tmp, "locked"), 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath(t, filepath.Join(tmp, "locked"))
	if err := copyFile(free, filepath.Join(tmp, "locked", "free.txt")); !errors.Is(err, fs.ErrPermission) || errors.Is(err, ErrSourceDenied) {
		t.Errorf("denied target: %v", err)
	}
	lockPath(t, tmp)
	if _, _, _, err := Stage([]string{free}); !errors.Is(err, fs.ErrPermission) || errors.Is(err, ErrSourceDenied) {
		t.Errorf("denied staging folder: %v", err)
	}
}

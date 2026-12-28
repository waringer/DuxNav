package stage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// A staged link to "foo." still leads there, not to foo next to it.
func TestStageLinkInexact(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // TempDir cannot remove these names
	for _, n := range []string{"foo", "foo."} {
		if err := os.WriteFile(long+n, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	err := os.Symlink(long+"foo.", from)
	if errors.Is(err, fs.ErrPermission) {
		t.Skip("no right to create symbolic links:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := put(from, to, "", Marks{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{from, to} {
		if b, err := os.ReadFile(p); err != nil || string(b) != "foo." {
			t.Errorf("%s holds %q, %v", filepath.Base(p), b, err)
		}
	}
}

// The errors name the paths as people write them, without \\?\.
func TestStageErrorPaths(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	old := tempDir
	t.Cleanup(func() { tempDir = old })
	tempDir = func() string { return dir }

	check := func(what string, err error, path string) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), `\\?\`) || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", what, err)
		}
	}
	gone := filepath.Join(dir, "gone.")
	_, _, _, err := Stage([]string{gone})
	check("missing", err, gone)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v is not ErrNotExist", err)
	}

	// A folder inside that nobody else may open cannot be listed.
	if err := os.MkdirAll(long+`foo.\in`, 0o755); err != nil {
		t.Fatal(err)
	}
	p, _ := windows.UTF16PtrFromString(long + `foo.\in`)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	_, _, _, err = Stage([]string{filepath.Join(dir, "foo.")})
	check("inside", err, filepath.Join(dir, "foo.", "in"))

	link := winpath.Err(&os.LinkError{Op: "symlink", Old: `\\?\UNC\srv\sh\a.`, New: long + "b.", Err: fs.ErrPermission})
	check("link", link, `\\srv\sh\a. `+dir+`\b.`)
	if !errors.Is(link, fs.ErrPermission) {
		t.Errorf("link: %v is not ErrPermission", link)
	}
}

// Staged entries go with their names: a folder "foo." is staged beside foo,
// and Remove leaves nothing of it. Links keep their kind and target, also
// one to a folder by a relative path with "..".
func TestStageExactNames(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	old := tempDir
	t.Cleanup(func() { tempDir = old })
	tempDir = func() string { return dir }
	if err := os.MkdirAll(long+`src\foo.`, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(long+`src\foo.\in `, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := os.Symlink(`..\src`, long+`src\foo.\up`)
	staged, _, sdir, err := Stage([]string{filepath.Join(dir, "src", "foo.")})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(`\\?\` + staged[0] + `\in `); err != nil || string(b) != "x" {
		t.Errorf("staged file holds %q, %v", b, err)
	}
	if link == nil {
		if s, err := os.Readlink(`\\?\` + staged[0] + `\up`); err != nil || s != `..\src` {
			t.Errorf("staged link to %q, %v", s, err)
		}
	}
	if err := Remove(sdir); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(`\\?\` + sdir); err == nil {
		t.Error("the staging folder is still there")
	}
}

// A staged link to a folder by a relative target is a folder link.
func TestStageRelativeFolderLink(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	from, to := filepath.Join(dir, "a", "from"), filepath.Join(dir, "b", "to")
	err := os.Symlink(`..\a`, from)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		t.Skip("no right to create symbolic links:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := put(from, to, "", Marks{}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(to); err != nil || !fi.IsDir() {
		t.Errorf("staged link: %v", err)
	}
}

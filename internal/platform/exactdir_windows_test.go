package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func createExact(path string, folder bool) error {
	h, err := CreateExact(path, folder, windows.FILE_READ_ATTRIBUTES, shareAll, nil)
	if err == nil {
		windows.CloseHandle(h)
	}
	return err
}

func list(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

// intoLink makes the empty folder dir a junction in place, as another program
// can while it is open.
func intoLink(t *testing.T, dir, target string) {
	t.Helper()
	j := dir + "-model"
	junction(t, j, target)
	open := func(p string, access uint32) windows.Handle {
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(p), access, shareAll, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	jh, dh := open(j, windows.GENERIC_READ), open(dir, windows.FILE_WRITE_ATTRIBUTES)
	defer windows.CloseHandle(jh)
	defer windows.CloseHandle(dh)
	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(jh, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		t.Fatal(err)
	}
	if err := windows.DeviceIoControl(dh, windows.FSCTL_SET_REPARSE_POINT, &buf[0], n, nil, 0, &n, nil); err != nil {
		t.Fatal(err)
	}
}

// TestExactStaysInFolder: what is created or renamed in a folder that was
// opened lands there, never where its path leads to since: the folder was
// renamed and a junction took its place, or it became one itself.
func TestExactStaysInFolder(t *testing.T) {
	ops := map[string]func(from, to string) error{
		"file":    func(_, to string) error { return createExact(to, false) },
		"folder":  func(_, to string) error { return createExact(to, true) },
		"rename":  func(from, to string) error { return RenameExact(from, to, false) },
		"replace": func(from, to string) error { return RenameExact(from, to, true) },
		"replace older": func(from, to string) error {
			plainRename = true
			defer func() { plainRename = false }()
			return RenameExact(from, to, true)
		},
		"link": LinkExact,
	}
	for name, op := range ops {
		for _, how := range []string{"swapped", "in place"} {
			t.Run(name+" "+how, func(t *testing.T) {
				top := t.TempDir()
				dir, out := filepath.Join(top, "dir"), filepath.Join(top, "out")
				os.Mkdir(dir, 0o755)
				os.Mkdir(out, 0o755)
				from := put(t, filepath.Join(top, "from"))
				put(t, filepath.Join(out, "keep"))
				if strings.HasPrefix(name, "replace") {
					put(t, filepath.Join(out, "new"))
				}
				before, was := list(t, out), stampOf(t, filepath.Join(out, "new"))
				exactOpened = func() {
					exactOpened = func() {}
					if how == "in place" {
						intoLink(t, dir, out)
						return
					}
					if err := os.Rename(dir, dir+"2"); err != nil {
						t.Fatal(err)
					}
					junction(t, dir, out)
				}
				defer func() { exactOpened = func() {} }()
				err := op(from, filepath.Join(dir, "new"))
				if got := list(t, out); got != before || stampOf(t, filepath.Join(out, "new")) != was {
					t.Errorf("the target of the junction has %q, was %q", got, before)
				}
				if how == "in place" && err != ErrNotThere {
					t.Errorf("%v, want ErrNotThere", err)
				}
				if how == "swapped" && (err != nil || !there(filepath.Join(dir+"2", "new"))) {
					t.Errorf("%v, the folder has %q", err, list(t, dir+"2"))
				}
			})
		}
	}
}

// stampOf identifies the file path; "" if it is not there.
func stampOf(t *testing.T, path string) string {
	t.Helper()
	if !there(path) {
		return ""
	}
	vol, id, err := FileID(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(vol, id)
}

// TestRenameExactAsBefore: RenameExact succeeds and fails as MoveFileEx does,
// whose errors the jobs know.
func TestRenameExactAsBefore(t *testing.T) {
	move := func(from, to string, replace bool) error {
		f, _ := winpath.UTF16(from)
		g, _ := winpath.UTF16(to)
		flags := uint32(0)
		if replace {
			flags = windows.MOVEFILE_REPLACE_EXISTING
		}
		return windows.MoveFileEx(f, g, flags)
	}
	hold := func(t *testing.T, p string, share uint32) {
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(p), windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { windows.CloseHandle(h) })
	}
	mkdir := func(p string) { os.Mkdir(p, 0o755) }
	for _, c := range []struct {
		name string
		prep func(t *testing.T, a, b string)
		to   string // "": b
	}{
		{"file", func(t *testing.T, a, b string) { put(t, a) }, ""},
		{"folder", func(t *testing.T, a, b string) { mkdir(a); put(t, filepath.Join(a, "x")) }, ""},
		{"junction", func(t *testing.T, a, b string) { junction(t, a, filepath.Dir(a)) }, ""},
		{"case", func(t *testing.T, a, b string) { put(t, a) }, "A"},
		{"case of a folder", func(t *testing.T, a, b string) { mkdir(a) }, "A"},
		{"itself", func(t *testing.T, a, b string) { put(t, a) }, "a"},
		{"missing", func(t *testing.T, a, b string) {}, ""},
		{"no folder", func(t *testing.T, a, b string) { put(t, a) }, `no\b`},
		{"folder is a file", func(t *testing.T, a, b string) { put(t, a); put(t, b) }, `b\c`},
		{"bad name", func(t *testing.T, a, b string) { put(t, a) }, `b?`},
		{"into itself", func(t *testing.T, a, b string) { mkdir(a) }, `a\b`},
		{"there", func(t *testing.T, a, b string) { put(t, a); put(t, b) }, ""},
		{"there, read-only", func(t *testing.T, a, b string) { put(t, a); os.Chmod(put(t, b), 0o444) }, ""},
		{"there, open", func(t *testing.T, a, b string) { put(t, a); hold(t, put(t, b), windows.FILE_SHARE_READ) }, ""},
		{"there, open for all", func(t *testing.T, a, b string) { put(t, a); hold(t, put(t, b), shareAll) }, ""},
		{"file on folder", func(t *testing.T, a, b string) { put(t, a); mkdir(b) }, ""},
		{"folder on folder", func(t *testing.T, a, b string) { mkdir(a); mkdir(b) }, ""},
		{"folder on file", func(t *testing.T, a, b string) { mkdir(a); put(t, b) }, ""},
		{"file on junction", func(t *testing.T, a, b string) { put(t, a); junction(t, b, filepath.Dir(a)) }, ""},
		{"open", func(t *testing.T, a, b string) { hold(t, put(t, a), windows.FILE_SHARE_READ) }, ""},
		{"folder with open file", func(t *testing.T, a, b string) { mkdir(a); hold(t, put(t, filepath.Join(a, "x")), shareAll) }, ""},
	} {
		for _, replace := range []bool{false, true} {
			var errs [3]error
			var left [3]string
			for i := range errs {
				t.Run("", func(t *testing.T) {
					dir := t.TempDir()
					a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
					c.prep(t, a, b)
					to := b
					if c.to != "" {
						to = filepath.Join(dir, c.to)
					}
					switch i {
					case 0:
						if replace { // as local.FS does it
							if fi, err := os.Lstat(to); err == nil && fi.Mode().Perm()&0o200 == 0 {
								os.Chmod(to, 0o644)
							}
						}
						errs[i] = move(a, to, replace)
						if c.name == "folder is a file" && errs[i] == windows.ERROR_INVALID_PARAMETER {
							errs[i] = windows.ERROR_PATH_NOT_FOUND // some systems say it that way (GitHub runners)
						}
					default:
						plainRename = i == 2
						errs[i] = RenameExact(a, to, replace)
						plainRename = false
					}
					left[i] = list(t, dir)
				})
			}
			for i, way := range []string{"", "new way", "older way"} {
				same := errs[i] == errs[0] || errs[i] != nil && errs[0] != nil && kind(errs[i]) == kind(errs[0]) && kind(errs[0]) != ""
				if !same || left[i] != left[0] {
					t.Errorf("%s, replace %v, %s: %v, left %q; MoveFileEx: %v, left %q", c.name, replace, way, errs[i], left[i], errs[0], left[0])
				}
			}
		}
	}
}

// kind is what the jobs tell errors apart by.
func kind(err error) string {
	switch {
	case errors.Is(err, fs.ErrExist):
		return "exists"
	case errors.Is(err, fs.ErrNotExist):
		return "missing"
	case errors.Is(err, fs.ErrPermission):
		return "denied"
	}
	return ""
}

func TestRenameExactOtherVolume(t *testing.T) {
	a := put(t, filepath.Join(t.TempDir(), "a"))
	wd, err := os.Getwd()
	if err != nil || strings.EqualFold(filepath.VolumeName(wd), filepath.VolumeName(a)) {
		t.Skip("one volume only")
	}
	to := filepath.Join(wd, "zz-other-volume")
	for _, replace := range []bool{false, true} {
		if err := RenameExact(a, to, replace); err != windows.ERROR_NOT_SAME_DEVICE || there(to) {
			t.Errorf("replace %v: %v", replace, err)
		}
	}
}

// TestRenameExactKeepsReadOnly: a read-only file that cannot be replaced stays
// read-only.
func TestRenameExactKeepsReadOnly(t *testing.T) {
	dir := t.TempDir()
	a, b := put(t, filepath.Join(dir, "a")), put(t, filepath.Join(dir, "b"))
	os.Chmod(b, 0o444)
	defer os.Chmod(b, 0o644)
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(b), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	for _, plainRename = range []bool{false, true} {
		if err := RenameExact(a, b, true); err == nil {
			t.Fatal("replaced an open file")
		}
		if fi, err := os.Lstat(b); err != nil || fi.Mode().Perm()&0o200 != 0 {
			t.Errorf("older way %v: no longer read-only: %v", plainRename, err)
		}
	}
	plainRename = false
}

// TestExactPaths: other ways to write the same place are no links; the names
// are taken as they are.
func TestExactPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a long folder name")
	os.Mkdir(dir, 0o755)
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // the names with a dot
	ways := map[string]string{"plain": dir, "long": `\\?\` + dir, "slashes": filepath.ToSlash(dir), "case": strings.ToUpper(dir)}
	buf := make([]uint16, 1024)
	if n, err := windows.GetShortPathName(windows.StringToUTF16Ptr(dir), &buf[0], 1024); err == nil {
		ways["short"] = windows.UTF16ToString(buf[:n])
	}
	for c := 'Z'; c > 'D' && ways["subst"] == ""; c-- {
		if d := string(c) + ":"; windows.GetDriveType(windows.StringToUTF16Ptr(d+`\`)) == windows.DRIVE_NO_ROOT_DIR &&
			exec.Command("subst", d, dir).Run() == nil {
			ways["subst"] = d
			defer exec.Command("subst", d, "/D").Run()
		}
	}
	for name, at := range ways {
		a, b := at+`\a.`, at+`\b `
		if err := createExact(a, false); err != nil {
			t.Errorf("%s: create: %v", name, err)
			continue
		}
		if err := RenameExact(a, b, false); err != nil {
			t.Errorf("%s: rename: %v", name, err)
		}
		if got := list(t, dir); got != "b " {
			t.Errorf("%s: the folder has %q", name, got)
		}
		os.Remove(`\\?\` + dir + `\b `)
	}
	for _, p := range []string{`C:\`, `\\srv\share`, "rel", ""} {
		if err := createExact(p, true); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", p, err)
		}
	}
}

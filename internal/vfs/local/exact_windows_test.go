package local

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

func init() { exact = Exact{} }

// tree describes everything below dir, to see whether something changed.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if p != dir {
			b.WriteString(strings.Join([]string{p[len(dir):], fi.Mode().String(), fi.ModTime().String()}, " "))
		}
		if d.Type().IsRegular() {
			c, _ := os.ReadFile(p)
			b.Write(c)
		}
		b.WriteString(daclOf(t, p) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestExactNotThroughLink: no call of Exact works in or takes something from a
// folder behind a junction; those of FS do, so the test can tell.
func TestExactNotThroughLink(t *testing.T) {
	calls := map[string]func(f fullFS, dir, j string) error{
		"Create":      func(f fullFS, _, j string) error { return f.Create(filepath.Join(j, "new"), []byte("x")) },
		"Mkdir":       func(f fullFS, _, j string) error { return f.Mkdir(filepath.Join(j, "new")) },
		"Rename to":   func(f fullFS, d, j string) error { return f.Rename(filepath.Join(d, "a"), filepath.Join(j, "new")) },
		"Rename from": func(f fullFS, d, j string) error { return f.Rename(filepath.Join(j, "f"), filepath.Join(d, "new")) },
		"Replace to": func(f fullFS, d, j string) error {
			return f.RenameReplace(filepath.Join(d, "a"), filepath.Join(j, "f"))
		},
		"Replace from": func(f fullFS, d, j string) error {
			return f.RenameReplace(filepath.Join(j, "f"), filepath.Join(d, "a"))
		},
		"HardLink to":   func(f fullFS, d, j string) error { return f.HardLink(filepath.Join(d, "a"), filepath.Join(j, "new")) },
		"HardLink from": func(f fullFS, d, j string) error { return f.HardLink(filepath.Join(j, "f"), filepath.Join(d, "new")) },
		"Symlink":       func(f fullFS, _, j string) error { return f.Symlink("x", filepath.Join(j, "new"), false) },
		"Junction":      func(f fullFS, d, j string) error { return f.Junction(d, filepath.Join(j, "new")) },
		"DirLink to": func(f fullFS, d, j string) error {
			return f.CopyDirLink(filepath.Join(d, "l"), filepath.Join(j, "new"))
		},
		"DirLink from": func(f fullFS, d, j string) error {
			return f.CopyDirLink(filepath.Join(j, "l"), filepath.Join(d, "new"))
		},
		"CopyFile to": func(f fullFS, d, j string) error {
			return f.CopyFile(context.Background(), filepath.Join(d, "a"), filepath.Join(j, "new"), false, nil)
		},
		"CopyFile over": func(f fullFS, d, j string) error {
			return f.CopyFile(context.Background(), filepath.Join(d, "a"), filepath.Join(j, "f"), true, nil)
		},
		"CopyFile from": func(f fullFS, d, j string) error {
			return f.CopyFile(context.Background(), filepath.Join(j, "f"), filepath.Join(d, "new"), false, nil)
		},
		"CopyMeta to":   func(f fullFS, d, j string) error { return f.CopyMeta(filepath.Join(d, "old"), filepath.Join(j, "f")) },
		"CopyMeta from": func(f fullFS, d, j string) error { return f.CopyMeta(filepath.Join(j, "old"), filepath.Join(d, "a")) },
		"Flush":         func(f fullFS, _, j string) error { return f.Flush(filepath.Join(j, "f")) },
		"InheritACL":    func(f fullFS, _, j string) error { return f.InheritACL(filepath.Join(j, "f")) },
		"CreateACL to": func(f fullFS, d, j string) error {
			return second(f.CreateWithACL(filepath.Join(j, "new"), filepath.Join(d, "own")))
		},
		"CreateACL from": func(f fullFS, d, j string) error {
			return second(f.CreateWithACL(filepath.Join(d, "new"), filepath.Join(j, "own")))
		},
	}
	user := me(t)
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			for _, f := range []fullFS{FS{}, Exact{}} {
				top := t.TempDir()
				dir, out, j := filepath.Join(top, "dir"), filepath.Join(top, "out"), filepath.Join(top, "j")
				for _, d := range []string{dir, out} {
					os.Mkdir(d, 0o755)
					for _, n := range []string{"a", "f", "own", "old"} {
						os.WriteFile(filepath.Join(d, n), []byte(n), 0o644)
					}
					setDACL(t, filepath.Join(d, "own"), "D:P(A;;FA;;;"+user+")")
					age(t, filepath.Join(d, "old"))
					if err := (FS{}).Junction(top, filepath.Join(d, "l")); err != nil {
						t.Fatal(err)
					}
				}
				if err := (FS{}).Junction(out, j); err != nil {
					t.Fatal(err)
				}
				before := tree(t, dir) + tree(t, out)
				err := call(f, dir, j)
				if f == (fullFS)(FS{}) {
					if err != nil && !errors.Is(err, fs.ErrPermission) { // no right to create symbolic links
						t.Errorf("FS does not follow: %v", err)
					}
					continue
				}
				if !errors.Is(err, platform.ErrNotThere) {
					t.Errorf("%v, want ErrNotThere", err)
				}
				if after := tree(t, dir) + tree(t, out); after != before {
					t.Errorf("changed:\n%s\nwas\n%s", after, before)
				}
			}
		})
	}
}

func second[T any](_ T, err error) error { return err }

// TestExactLinkItself: a link at the path itself is not followed.
func TestExactLinkItself(t *testing.T) {
	top := t.TempDir()
	out, j := filepath.Join(top, "out"), filepath.Join(top, "j")
	os.Mkdir(out, 0o755)
	setDACL(t, out, "D:P(A;OICI;FA;;;"+me(t)+")")
	if err := (FS{}).Junction(out, j); err != nil {
		t.Fatal(err)
	}
	before := tree(t, out)
	if err := (Exact{}).InheritACL(j); err != nil {
		t.Error(err)
	}
	if err := (Exact{}).CopyMeta(top, j); err != nil {
		t.Error(err)
	}
	if err := (Exact{}).Rename(j, j+"2"); err != nil {
		t.Error(err)
	}
	if after := tree(t, out); after != before {
		t.Errorf("the target changed: %s, was %s", after, before)
	}
}

// TestExactFlushReadOnly: a read-only file is flushed and stays read-only, also
// one without other attributes.
func TestExactFlushReadOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("x"), 0o644)
	q := windows.StringToUTF16Ptr(p)
	t.Cleanup(func() { windows.SetFileAttributes(q, windows.FILE_ATTRIBUTE_NORMAL) })
	for _, a := range []uint32{windows.FILE_ATTRIBUTE_READONLY, windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN} {
		windows.SetFileAttributes(q, a)
		if err := (Exact{}).Flush(p); err != nil {
			t.Errorf("%#x: %v", a, err)
		}
		if got, _ := windows.GetFileAttributes(q); got != a {
			t.Errorf("attributes %#x, want %#x", got, a)
		}
	}
}

// TestSymlinkAsWindows: the links of Exact hold what CreateSymbolicLink writes.
func TestSymlinkAsWindows(t *testing.T) {
	dir := t.TempDir()
	for i, target := range []string{`C:\a\b`, `C:\`, `C:/a//b/../c`, `C:\a.`, `\\?\C:\a.`, `\\?\C:\a`, `\\srv\share\x`, `\\?\UNC\srv\share\x`,
		`a`, `..\a`, `a/b`, `a.`, `\a`, `.`} {
		p := filepath.Join(dir, string(rune('a'+i)))
		mkSymlink(t, target, p, i%2 == 0)
		if err := (Exact{}).Symlink(target, p+"x", i%2 == 0); err != nil {
			t.Errorf("%s: %v", target, err)
			continue
		}
		want, err := readReparse(p)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := readReparse(p + "x"); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: %v\n%q, want\n%q", target, err, got, want)
		}
	}
	if err := (Exact{}).Symlink(`C:a`, filepath.Join(dir, "zz"), false); err == nil {
		t.Error("a drive without a folder was accepted")
	}
}

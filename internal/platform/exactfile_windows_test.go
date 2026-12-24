package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// TestContentStaysInFolder: what a copy opens lies in the folder that was
// checked, also when a junction takes its place right after that.
func TestContentStaysInFolder(t *testing.T) {
	for name, op := range map[string]func(p string) (windows.Handle, error){
		"create":  func(p string) (windows.Handle, error) { return CreateContent(p, windows.FILE_ATTRIBUTE_NORMAL) },
		"replace": func(p string) (windows.Handle, error) { return ReplaceContent(p, windows.FILE_ATTRIBUTE_NORMAL) },
	} {
		for _, how := range []string{"swapped", "in place"} {
			if name == "replace" && how == "in place" {
				continue // the folder holds the file, so it cannot become one
			}
			t.Run(name+" "+how, func(t *testing.T) {
				top := t.TempDir()
				dir, out := filepath.Join(top, "dir"), filepath.Join(top, "out")
				os.Mkdir(dir, 0o755)
				os.Mkdir(out, 0o755)
				if name == "replace" {
					os.WriteFile(filepath.Join(dir, "f"), []byte("old"), 0o644)
					os.WriteFile(filepath.Join(out, "f"), []byte("keep"), 0o644)
				}
				before := list(t, out)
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
				h, err := op(filepath.Join(dir, "f"))
				if err == nil {
					var n uint32
					windows.WriteFile(h, []byte("new"), &n, nil)
					windows.CloseHandle(h)
				}
				b, _ := os.ReadFile(filepath.Join(out, "f"))
				if got := list(t, out); got != before || name == "replace" && string(b) != "keep" {
					t.Errorf("the target of the junction has %q with %q", got, b)
				}
				if how == "in place" && err != ErrNotThere {
					t.Errorf("%v, want ErrNotThere", err)
				}
				if how == "swapped" {
					if b, _ := os.ReadFile(filepath.Join(dir+"2", "f")); err != nil || string(b) != "new" {
						t.Errorf("%v, the file has %q", err, b)
					}
				}
			})
		}
	}
}

// TestReplaceContentInUse: a file that cannot be emptied stays as it is.
func TestReplaceContentInUse(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("keep"), 0o644)
	q := windows.StringToUTF16Ptr(p)
	const want = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN
	windows.SetFileAttributes(q, want)
	t.Cleanup(func() { windows.SetFileAttributes(q, windows.FILE_ATTRIBUTE_NORMAL) })
	h, err := windows.CreateFile(q, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if _, err := ReplaceContent(p, windows.FILE_ATTRIBUTE_NORMAL); err != windows.ERROR_SHARING_VIOLATION {
		t.Errorf("%v, want a sharing violation", err)
	}
	if a, _ := windows.GetFileAttributes(q); a != want {
		t.Errorf("attributes %#x, want %#x", a, want)
	}
	if b, _ := os.ReadFile(p); string(b) != "keep" {
		t.Errorf("content %q", b)
	}
}

// TestOpenContentNotThroughLink: a source is not read behind a junction.
func TestOpenContentNotThroughLink(t *testing.T) {
	top := t.TempDir()
	out, j := filepath.Join(top, "out"), filepath.Join(top, "j")
	os.Mkdir(out, 0o755)
	os.WriteFile(filepath.Join(out, "f"), []byte("secret"), 0o644)
	junction(t, j, out)
	if h, err := OpenContent(filepath.Join(j, "f")); err != ErrNotThere {
		t.Errorf("%v, want ErrNotThere", err)
		windows.CloseHandle(h)
	}
	h, err := OpenContent(filepath.Join(out, "f"))
	if err != nil {
		t.Fatal(err)
	}
	windows.CloseHandle(h)
}

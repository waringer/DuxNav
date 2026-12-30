package winpath_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guarded are the functions that take the path of an entry as it is, by
// package. On the entries of the user winpath has to be used instead.
var guarded = map[string][]string{
	"os": {"Chdir", "Chmod", "Chtimes", "CopyFS", "Create", "CreateTemp", "DirFS", "Lchown", "Link", "Lstat",
		"Mkdir", "MkdirAll", "MkdirTemp", "Open", "OpenFile", "OpenRoot", "ReadDir", "ReadFile", "Readlink",
		"Remove", "RemoveAll", "Rename", "Stat", "Symlink", "Truncate", "WriteFile"},
	"filepath": {"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"windows": {"StringToUTF16", "StringToUTF16Ptr", "UTF16FromString", "UTF16PtrFromString",
		"GetNamedSecurityInfo", "SetNamedSecurityInfo"},
	"syscall": {"StringToUTF16", "StringToUTF16Ptr", "UTF16FromString", "UTF16PtrFromString", "CreateFile", "Open"},
}

// pathArgs are the arguments that are paths of guarded functions where it is
// not the first alone. The first one of Symlink is a text (winpath.LinkTarget).
var pathArgs = map[string][]int{"os.Link": {0, 1}, "os.Rename": {0, 1}, "os.Symlink": {1}}

// allowed are the files (or folders, with a slash at the end) that may call
// guarded functions, by package name, and why. A new entry needs a reason
// of this kind: never "an ordinary path will do".
var allowed = []struct{ path, pkgs, why string }{
	{"cmd/duxnav/args.go", "filepath", `"C:foo", which only Windows can resolve`},
	{"cmd/genicon/", "os", "build tool"},
	{"cmd/genpo/", "os", "build tool"},
	{"internal/config/", "os", "DuxNav's own files"},
	{"internal/diag/dump/", "os", "DuxNav's own files"},
	{"internal/fontlist/", "os", "fonts of the system"},
	{"internal/i18n/files.go", "os", "DuxNav's own files"},
	{"internal/platform/backup_windows.go", "windows", "name of a privilege"},
	{"internal/platform/clip/", "syscall", "names of formats and classes"},
	{"internal/platform/direct_windows.go", "windows", "extensions and command lines, exact already"},
	{"internal/platform/dnd/", "syscall", "names of formats, the shell"},
	{"internal/platform/elevation/", "windows", "names of pipes, the shell"},
	{"internal/platform/errtext_windows.go", "windows", "name of a language"},
	{"internal/platform/exactdir_windows.go", "windows", "a name in an open folder, for the NT calls, which take it exactly"},

	{"internal/platform/hdrop/", "windows", "the list of files for other programs, as Explorer writes it"},
	{"internal/platform/icon_windows.go", "syscall", "the shell"},
	{"internal/platform/instance/", "os windows", "names of pipes and mutexes"},
	{"internal/platform/link_windows.go", "syscall", "texts with variables"},
	{"internal/platform/netdrive_windows.go", "windows", "drive letters and servers"},
	{"internal/platform/platform_windows.go", "windows", "drive roots and servers, the shell"},
	{"internal/platform/recyclebin_windows.go", "syscall", "the shell"},
	{"internal/platform/shell/", "syscall", "the shell"},
	{"internal/platform/shellexec_windows.go", "windows", "the shell"},
	{"internal/platform/volume_windows.go", "windows", "volume roots, whose separator at the end must stay"},
	{"internal/platform/win/", "syscall", "texts of windows"},
	{"internal/platform/winpath/", "os windows", "the way to the file system itself"},
	{"internal/stage/stage_windows.go", "windows", "short names of the temp folder"},
	{"internal/testtemp/", "os windows", "tests"},
	{"internal/thumbs/cache.go", "os", "DuxNav's own files"},
	{"internal/ui/explorer.go", "filepath", "DuxNav's own exe"},
	{"internal/ui/langfiles.go", "os", "DuxNav's own files"},
	{"internal/ui/setpanel_diag.go", "os", "DuxNav's own files"},
	{"internal/ui/themes.go", "os", "DuxNav's own files"},
	{"internal/update/", "os", "DuxNav's own files"},
	{"internal/vfs/local/exact_windows.go", "windows", "the target written into a link"},
	{"internal/vfs/local/write_windows.go", "windows", "the target written into a link"},
}

// TestGuard keeps the way to the file system in one place: outside the
// files above nothing calls the functions that Win32 lets reach another
// entry ("foo" for "foo.") or that fail for long paths. Files for other
// systems are not checked; paths have one form there.
func TestGuard(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	used := make([]bool, len(allowed))
	files := 0
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") ||
				strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_other.go") {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files++
			calls, err := guardedCalls(rel, src)
			if err != nil {
				return err
			}
		next:
			for _, c := range calls {
				for i, a := range allowed {
					if (rel == a.path || strings.HasSuffix(a.path, "/") && strings.HasPrefix(rel, a.path)) &&
						slices.Contains(strings.Fields(a.pkgs), c.pkg) {
						used[i] = true
						continue next
					}
				}
				t.Errorf("%s:%d: %s.%s: use winpath, which names exactly the entry", rel, c.line, c.pkg, c.fn)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 100 {
		t.Errorf("only %d files checked", files)
	}
	for i, a := range allowed {
		if !used[i] {
			t.Errorf("%s: no such calls any more, remove it from the list", a.path)
		}
	}
}

type guardedCall struct {
	pkg, fn string
	line    int
}

// guardedCalls returns the uses of guarded functions in a source file,
// also as values (f = os.Stat). A call is right if all its paths are passed
// as winpath.Long(…).
func guardedCalls(name string, src []byte) ([]guardedCall, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	pkgs := map[string]string{} // name in this file -> guarded package
	for _, im := range f.Imports {
		p := strings.Trim(im.Path.Value, `"`)
		base := p[strings.LastIndex(p, "/")+1:]
		if guarded[base] == nil {
			continue
		}
		if im.Name != nil {
			pkgs[im.Name.Name] = base
		} else {
			pkgs[base] = base
		}
	}
	var out []guardedCall
	exact := map[ast.Expr]bool{} // functions called with winpath.Long
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			args := []int{0}
			if s, ok := n.Fun.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok {
					if a := pathArgs[pkgs[x.Name]+"."+s.Sel.Name]; a != nil {
						args = a
					}
				}
			}
			exact[n.Fun] = !slices.ContainsFunc(args, func(i int) bool { return i >= len(n.Args) || !isLong(n.Args[i]) })
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			if ok && !exact[n] && slices.Contains(guarded[pkgs[x.Name]], n.Sel.Name) {
				out = append(out, guardedCall{pkgs[x.Name], n.Sel.Name, fset.Position(n.Pos()).Line})
			}
		}
		return true
	})
	return out, nil
}

// isLong reports whether e is a call of winpath.Long.
func isLong(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	return ok && x.Name == "winpath" && s.Sel.Name == "Long"
}

// The guard itself: what it finds and what it lets pass.
func TestGuardedCalls(t *testing.T) {
	src := `package x
import (
	"os"
	fp "path/filepath"
	"golang.org/x/sys/windows"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)
var stat = os.Stat
func f(p string) {
	os.Open(p)
	fp.Glob(p)
	fp.Join(p)
	os.Getenv(p)
	windows.GetNamedSecurityInfo(winpath.Long(p), 1, 4)
	windows.GetNamedSecurityInfo(p, 1, 4)
	winpath.Stat(p)
	os.Rename(winpath.Long(p), winpath.Long(p))
	os.Rename(winpath.Long(p), p)
	os.Link(p, winpath.Long(p))
	os.Symlink(p, winpath.Long(p))
	os.Symlink(winpath.Long(p), p)
}`
	calls, err := guardedCalls("x.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range calls {
		got = append(got, fmt.Sprintf("%s.%s:%d", c.pkg, c.fn, c.line))
	}
	want := []string{"os.Stat:8", "os.Open:10", "filepath.Glob:11", "windows.GetNamedSecurityInfo:15",
		"os.Rename:18", "os.Link:19", "os.Symlink:21"}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

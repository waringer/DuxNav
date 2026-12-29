package testtemp

import (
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

// guardedDirs are the packages whose tests have listers, trees, watches or
// jobs at work in the background, which open folders for a moment.
var guardedDirs = []string{"app", "job", "ui"}

// direct are the files that may call those of os, and why. A new entry
// needs a test that expects the failure.
var direct = map[string]string{
	"../ui/inuse_windows_test.go": "checks the error itself",
}

// TestGuard: the tests of these packages rename and remove with Rename,
// Remove and RemoveAll of this package. With those of os they fail now and
// then, mostly on the slower runners of the CI. Cleanups may use os: they
// ignore errors.
func TestGuard(t *testing.T) {
	files := 0
	for _, dir := range guardedDirs {
		err := filepath.WalkDir(filepath.Join("..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files++
			calls, err := directCalls(path, src)
			path = filepath.ToSlash(path)
			if direct[path] != "" {
				if len(calls) == 0 {
					t.Errorf("%s: no such calls any more, remove it from the list", path)
				}
				return err
			}
			for _, c := range calls {
				t.Errorf("%s:%d: os.%s: use testtemp.%[3]s, something may have it open", path, c.line, c.fn)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 100 {
		t.Errorf("only %d files checked", files)
	}
}

type directCall struct {
	fn   string
	line int
}

// directCalls returns the uses of os.Rename, os.Remove and os.RemoveAll in a
// source file, also as values, except in the argument of a Cleanup.
func directCalls(name string, src []byte) ([]directCall, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var calls []directCall
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if s, ok := n.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Cleanup" {
				return false
			}
		case *ast.SelectorExpr:
			if x, ok := n.X.(*ast.Ident); ok && x.Name == "os" && slices.Contains([]string{"Rename", "Remove", "RemoveAll"}, n.Sel.Name) {
				calls = append(calls, directCall{n.Sel.Name, fset.Position(n.Pos()).Line})
			}
		}
		return true
	})
	return calls, nil
}

func TestDirectCalls(t *testing.T) {
	const src = `package p

func f(t *testing.T) {
	os.Rename("a", "b")
	t.Cleanup(func() { os.RemoveAll("a") })
	do(os.RemoveAll)
	testtemp.Rename("a", "b")
	os.Remove("a")
}
`
	calls, err := directCalls("x_test.go", []byte(src))
	if want := []directCall{{"Rename", 4}, {"RemoveAll", 6}, {"Remove", 8}}; err != nil || !slices.Equal(calls, want) {
		t.Errorf("%v, %v; want %v", calls, err, want)
	}
}

//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestResolveLink: shortcuts to a folder, a program, a document and to
// nothing that exists.
func TestResolveLink(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	prog := filepath.Join(dir, "app.EXE")
	doc := filepath.Join(dir, "doc.txt")
	os.Mkdir(sub, 0o755)
	os.WriteFile(prog, nil, 0o644) // never started
	os.WriteFile(doc, nil, 0o644)
	link := func(name, target string) string {
		t.Helper()
		lnk := filepath.Join(dir, name+".lnk")
		if err := platform.CreateLink(t.Context(), lnk, target); err != nil {
			t.Fatal(err)
		}
		return lnk
	}
	if got := ResolveLink(link("sub", sub)); !strings.EqualFold(got.Dir, sub) || got.Program != nil {
		t.Errorf("folder: %+v", got)
	}
	if got := ResolveLink(link("app", prog)); got.Dir != "" || got.Program == nil || !strings.EqualFold(got.Program.Target, prog) {
		t.Errorf("program: %+v", got)
	}
	if got := ResolveLink(link("doc", doc)); got.Dir != "" || got.Program != nil {
		t.Errorf("document: %+v", got)
	}
	gone := link("gone", filepath.Join(dir, "gone.exe"))
	if got := ResolveLink(gone); got.Dir != "" || got.Program != nil {
		t.Errorf("missing target: %+v", got)
	}
	if got := ResolveLink(filepath.Join(dir, "none.lnk")); got.Dir != "" || got.Program != nil {
		t.Errorf("missing link: %+v", got)
	}
}

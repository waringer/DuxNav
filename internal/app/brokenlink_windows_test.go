package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// A junction whose target is gone is not handed to the shell (which opens
// it in the system's file manager); the lister shows it as Missing with
// its target.
func TestActivateBrokenJunction(t *testing.T) {
	root := makeTree(t, 0)
	gone := filepath.Join(root, "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(root, "j")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, gone).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	if err := testtemp.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32
	old := openFile
	t.Cleanup(func() { openFile = old })
	openFile = func(string) error { opened.Add(1); return nil }

	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	// It stays a folder (Ri3): sorted with the folders, before a.txt.
	k := l.IndexOf("j")
	if k < 0 || !l.Entry(k).IsDir() || k > l.IndexOf("a.txt") {
		t.Fatalf("j not among the folders: %v", viewNames(l))
	}
	l.Activate(k)
	h.waitFor(t, "missing", func() bool { return l.Missing })
	if !strings.Contains(l.BrokenLink, gone) || l.Path != j || l.Message != "" {
		t.Fatalf("broken link %q, path %q, message %q", l.BrokenLink, l.Path, l.Message)
	}
	if opened.Load() != 0 {
		t.Fatal("the broken junction went to the shell")
	}
}

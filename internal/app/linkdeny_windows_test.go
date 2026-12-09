package app

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A real junction that may not be listed (like "Application Data" in a
// profile: Everyone is denied listing) opens its target.
func TestListerFollowsDeniedJunction(t *testing.T) {
	root := makeTree(t, 0)
	target := filepath.Join(root, "beta")
	if err := os.WriteFile(filepath.Join(target, "x.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(root, "j")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	// *S-1-1-0 is Everyone; (RD) is "list folder".
	if out, err := exec.Command("icacls", j, "/deny", "*S-1-1-0:(RD)").CombinedOutput(); err != nil {
		t.Skipf("icacls: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("icacls", j, "/remove:d", "*S-1-1-0").Run() })
	if _, err := os.ReadDir(j); !errors.Is(err, fs.ErrPermission) {
		t.Skipf("listing the junction is not denied: %v", err)
	}

	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	l.Navigate(j)
	h.settle(t)
	if l.Path != target || l.Message != "" || l.IndexOf("x.txt") < 0 {
		t.Fatalf("path %q message %q names %v", l.Path, l.Message, viewNames(l))
	}
}

package thumbs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A junction named like a folder of the cache is not followed and not
// removed.
func TestCacheForeignJunction(t *testing.T) {
	dir, target := t.TempDir(), t.TempDir()
	v := filepath.Join(dir, version)
	name := "ab" + strings.Repeat("0", 62) + ".jpg"
	put(t, 5000, 1000*time.Hour, target, name)
	if err := os.MkdirAll(v, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(v, "ab")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}

	c := Open(dir, 1000)
	finish(c)
	if c.Usage() != 0 {
		t.Errorf("counted %d bytes behind the junction", c.Usage())
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(link, name)); err != nil {
		t.Errorf("the junction or its target is gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, name)); err != nil {
		t.Errorf("the file in the target is gone: %v", err)
	}
}

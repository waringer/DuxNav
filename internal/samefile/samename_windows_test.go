package samefile

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSameOtherLetter: without file IDs the names decide, as Windows compares
// them: "ſ" is not "s".
func TestSameOtherLetter(t *testing.T) {
	dir := t.TempDir()
	s, long := filepath.Join(dir, "s"), filepath.Join(dir, "\u017f")
	for _, p := range []string{s, long} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := fake{noID: true}.checker(false)
	if same, err := c.OneFile(s, long); same || err != nil {
		t.Errorf("s and ſ: %v, %v", same, err)
	}
	if same, err := c.OneFile(s, filepath.Join(dir, "S")); !same || err != nil {
		t.Errorf("s and S: %v, %v", same, err)
	}
}

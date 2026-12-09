package ui

import (
	"path/filepath"
	"testing"
)

func TestCutSet(t *testing.T) {
	fc := testClip(t)
	seq := uint32(7)
	fc.setSeq(seq)

	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")

	var c cutSet
	if c.has(a) {
		t.Fatal("empty set has a path")
	}
	c.set([]string{a}, seq)
	if !c.has(a) || c.has(b) {
		t.Fatalf("after cut: has(a)=%v has(b)=%v, want true false", c.has(a), c.has(b))
	}
	if !c.has(filepath.Join(dir, ".", "a.txt")) {
		t.Fatal("unclean spelling of a cut path is not found")
	}

	// The clipboard changed (pasted, or another program copied).
	seq++
	fc.setSeq(seq)
	if c.has(a) {
		t.Fatal("path still cut after the clipboard changed")
	}
	// Even if the sequence number comes back, the set is gone.
	seq--
	fc.setSeq(seq)
	if c.has(a) {
		t.Fatal("dropped set came back")
	}

	c.set([]string{a, b}, seq)
	c.clear() // a copy replaces the cut
	if c.has(a) || c.has(b) {
		t.Fatal("paths still cut after clear")
	}
}

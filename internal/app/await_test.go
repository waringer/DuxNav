package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSelectWhenAppears(t *testing.T) {
	root := makeTree(t, 3)
	h := newHarness(t)
	h.l.Navigate(root)
	h.settle(t)
	h.waitWatching(t)
	h.l.SelectWhenAppears([]string{"new1.txt", "new2.txt"})
	if !h.l.Awaiting() {
		t.Fatal("not waiting")
	}
	for _, n := range []string{"new1.txt", "new2.txt"} {
		os.WriteFile(filepath.Join(root, n), []byte("x"), 0o644)
	}
	deadline := time.After(5 * time.Second)
	for h.l.Awaiting() {
		select {
		case <-h.dirty:
			h.l.Update()
		case <-deadline:
			t.Fatal("never selected")
		}
	}
	got := h.l.SelectedNames()
	slices.Sort(got)
	if !slices.Equal(got, []string{"new1.txt", "new2.txt"}) {
		t.Fatalf("selected %v", got)
	}
	if e, _ := h.l.CursorEntry(); e.Name != "new1.txt" {
		t.Fatalf("cursor on %q", e.Name)
	}
	if (h.l.IndexOf("NEW2.TXT") >= 0) != foldsCase {
		t.Fatalf("NEW2.TXT found: %v, names ignore case: %v", !foldsCase, foldsCase)
	}
}

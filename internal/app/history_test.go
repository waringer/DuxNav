package app

import (
	"path/filepath"
	"slices"
	"testing"
)

// entries makes history entries of paths, each with a name and a top.
func entries(ps ...string) []HistEntry {
	out := make([]HistEntry, len(ps))
	for i, p := range ps {
		out[i] = HistEntry{Path: p, Name: "n", Top: i, HasTop: true}
	}
	return out
}

// stack returns the paths of s in its order; it fails if a move changed
// more than the path.
func stack(t *testing.T, s []HistEntry) []string {
	t.Helper()
	out := make([]string, len(s))
	for i, e := range s {
		if e.Name != "n" || e.Top != i || !e.HasTop {
			t.Fatalf("entry %d changed: %+v", i, e)
		}
		out[i] = e.Path
	}
	return out
}

// TestMovedAllNested: a folder and entries in it renamed at once; the
// deepest move decides, whatever the order.
func TestMovedAllNested(t *testing.T) {
	p := func(s string) string { return filepath.Join(filepath.FromSlash("/r"), filepath.FromSlash(s)) }
	moves := []Move{{p("a"), p("x")}, {p("a/b"), p("x/y")}, {p("a/b/c"), p("x/y/z")}}
	for range 2 {
		h := History{back: entries(p("a"), p("a/b"), p("a/b/c/d"), p("a/q"), p("a/bb"))}
		h.follow(newPathIndex(moves).atOnce)
		if want := []string{p("x"), p("x/y"), p("x/y/z/d"), p("x/q"), p("x/bb")}; !slices.Equal(stack(t, h.back), want) {
			t.Fatalf("%v: back %v, want %v", moves, stack(t, h.back), want)
		}
		slices.Reverse(moves)
	}
}

// TestMovedAll: renames done at once move each path once (a bulk rename of
// a→b and b→c leaves what was in a in b, not in c).
func TestMovedAll(t *testing.T) {
	p := func(s string) string { return filepath.Join(filepath.FromSlash("/r"), filepath.FromSlash(s)) }
	h := History{back: entries(p("a"), p("b/x"), p("c")), fwd: entries(p("d"))}
	h.follow(newPathIndex([]Move{{p("a"), p("b")}, {p("b"), p("c")}, {p("c"), p("a")}}).atOnce)
	if want := []string{p("b"), p("c/x"), p("a")}; !slices.Equal(stack(t, h.back), want) {
		t.Fatalf("back %v, want %v", stack(t, h.back), want)
	}
	if want := []string{p("d")}; !slices.Equal(stack(t, h.fwd), want) {
		t.Fatalf("fwd %v, want %v", stack(t, h.fwd), want)
	}
}

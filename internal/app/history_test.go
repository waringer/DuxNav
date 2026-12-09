package app

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestMovedAllNested: a folder and entries in it renamed at once; the
// deepest move decides, whatever the order.
func TestMovedAllNested(t *testing.T) {
	p := func(s string) string { return filepath.Join(filepath.FromSlash("/r"), filepath.FromSlash(s)) }
	moves := []Move{{p("a"), p("x")}, {p("a/b"), p("x/y")}, {p("a/b/c"), p("x/y/z")}}
	for range 2 {
		h := History{back: []string{p("a"), p("a/b"), p("a/b/c/d"), p("a/q"), p("a/bb")}}
		h.MovedAll(moves)
		if want := []string{p("x"), p("x/y"), p("x/y/z/d"), p("x/q"), p("x/bb")}; !slices.Equal(h.back, want) {
			t.Fatalf("%v: back %v, want %v", moves, h.back, want)
		}
		slices.Reverse(moves)
	}
}

// TestMovedAll: renames done at once move each path once (a bulk rename of
// a→b and b→c leaves what was in a in b, not in c).
func TestMovedAll(t *testing.T) {
	p := func(s string) string { return filepath.Join(filepath.FromSlash("/r"), filepath.FromSlash(s)) }
	h := History{back: []string{p("a"), p("b/x"), p("c")}, fwd: []string{p("d")}}
	h.MovedAll([]Move{{p("a"), p("b")}, {p("b"), p("c")}, {p("c"), p("a")}})
	if want := []string{p("b"), p("c/x"), p("a")}; !slices.Equal(h.back, want) {
		t.Fatalf("back %v, want %v", h.back, want)
	}
	if want := []string{p("d")}; !slices.Equal(h.fwd, want) {
		t.Fatalf("fwd %v, want %v", h.fwd, want)
	}
}

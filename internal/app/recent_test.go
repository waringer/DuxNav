package app

import (
	"slices"
	"testing"
)

func TestAddRecent(t *testing.T) {
	var l []string
	for _, p := range []string{"a", "b", "c", "b", "d"} {
		l = AddRecent(l, p, 3)
	}
	if want := []string{"d", "b", "c"}; !slices.Equal(l, want) {
		t.Fatalf("got %v, want %v", l, want)
	}
	if l = AddRecent(l, "c", 3); !slices.Equal(l, []string{"c", "d", "b"}) {
		t.Fatalf("move to front: %v", l)
	}
}

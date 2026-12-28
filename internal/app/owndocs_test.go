package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/config"
)

// TestOwnDocs: a document saved is recognized when it is read back; those
// saved before it are forgotten then.
func TestOwnDocs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved []string
		read  string
		idle  bool
		own   bool
		left  []string
	}{
		{"none", nil, "a", true, false, nil},
		{"outside", []string{"a", "b"}, "x", true, false, []string{"a", "b"}},
		{"last", []string{"a", "b"}, "b", true, true, []string{"b"}},
		{"older, the newer still comes", []string{"a", "b", "c"}, "b", true, true, []string{"b", "c"}},
		{"twice, all saved", []string{"a", "b", "a"}, "a", true, true, []string{"a"}},
		{"twice, still saving", []string{"a", "b", "a"}, "a", false, true, []string{"a", "b", "a"}},
		{"twice, not the last", []string{"a", "b", "a", "c"}, "a", true, true, []string{"a", "b", "a", "c"}},
		{"no key", []string{""}, "", true, false, []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var o OwnDocs
			for _, k := range tc.saved {
				o.Note(k)
			}
			if own := o.Read(tc.read, tc.idle); own != tc.own || !slices.Equal(o, tc.left) {
				t.Fatalf("own %v, left %q", own, o)
			}
		})
	}
	var o OwnDocs
	for i := range ownDocsKeep + 2 {
		o.Note(fmt.Sprint(i))
	}
	if len(o) != ownDocsKeep || o[0] != "2" {
		t.Fatalf("kept %q", o)
	}
}

// TestFavoritesSaveNeverWaits: changes return while a save hangs; the
// latest state is written after it.
func TestFavoritesSaveNeverWaits(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	f, err := LoadFavorites()
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}, 8), make(chan struct{})
	favoritesSave = func(name string, v any) error {
		started <- struct{}{}
		<-release
		return config.Save(name, v)
	}
	root := t.TempDir()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.Add(filepath.Join(root, "a"))
		<-started // it hangs now
		f.Add(filepath.Join(root, "b"))
		f.Add(filepath.Join(root, "c"))
	}()
	waited := false
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		waited = true
	}
	close(release)
	<-done
	f.Wait()
	favoritesSave = config.Save
	if waited {
		t.Fatal("a change waited for the disk")
	}
	if !f.idle() {
		t.Fatal("not idle")
	}
	if r := ReadFavorites(); r.Err != nil || len(r.items) != 3 || !f.Own(r) {
		t.Fatalf("saved %v, %v", r.items, r.Err)
	}
	if n := len(started); n != 1 { // b and c together
		t.Fatalf("%d more saves", n)
	}
}

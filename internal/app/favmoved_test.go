package app

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestFavoritesMoved: favorites follow moved folders and those above them;
// a default name follows, a chosen one and the icon stay; a folder never
// becomes a favorite twice.
func TestFavoritesMoved(t *testing.T) {
	root := t.TempDir()
	p := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	for _, tc := range []struct {
		name   string
		favs   []Favorite // Path relative to root
		moves  []string   // pairs from, to
		atOnce bool
		want   []Favorite
	}{
		{"itself", []Favorite{{"a", "a", "tabler:star"}, {"Mine", "b", ""}}, []string{"a", "x/a2", "b", "c"}, false,
			[]Favorite{{"a2", "x/a2", "tabler:star"}, {"Mine", "c", ""}}},
		{"below", []Favorite{{"deep", "a/s/deep", ""}, {"ab", "ab", ""}}, []string{"a", "n"}, false,
			[]Favorite{{"deep", "n/s/deep", ""}, {"ab", "ab", ""}}},
		{"chain", []Favorite{{"a", "a", ""}}, []string{"a", "b", "b", "c"}, false, []Favorite{{"c", "c", ""}}},
		{"swap", []Favorite{{"a", "a", ""}, {"b", "b", ""}}, []string{"a", "b", "b", "a"}, true,
			[]Favorite{{"b", "b", ""}, {"a", "a", ""}}},
		{"onto a favorite", []Favorite{{"a", "a", ""}, {"b", "b", ""}}, []string{"a", "b"}, false,
			[]Favorite{{"a", "a", ""}, {"b", "b", ""}}},
		{"two into one", []Favorite{{"a", "a", ""}, {"b", "b", ""}}, []string{"a", "c", "b", "c"}, false,
			[]Favorite{{"c", "c", ""}, {"b", "b", ""}}},
		// b stays, as c is one; so a cannot take its place.
		{"no room", []Favorite{{"a", "a", ""}, {"b", "b", ""}, {"c", "c", ""}}, []string{"a", "b", "b", "c"}, true,
			[]Favorite{{"a", "a", ""}, {"b", "b", ""}, {"c", "c", ""}}},
		{"other", []Favorite{{"a", "a", ""}}, []string{"z", "y"}, false, []Favorite{{"a", "a", ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			abs := func(fs []Favorite) []Favorite {
				out := slices.Clone(fs)
				for i := range out {
					out[i].Path = p(out[i].Path)
				}
				return out
			}
			f := &Favorites{Items: abs(tc.favs)}
			changes, hooks := 0, 0
			f.OnChange = func() { changes++ }
			f.OnMove = func(i int, from, to string) {
				hooks++
				if changes != 0 || from != p(tc.favs[i].Path) || to != p(tc.want[i].Path) {
					t.Errorf("OnMove(%d, %s, %s) after %d changes", i, from, to, changes)
				}
			}
			var ms []Move
			for i := 0; i < len(tc.moves); i += 2 {
				ms = append(ms, Move{p(tc.moves[i]), p(tc.moves[i+1])})
			}
			if tc.atOnce {
				f.MovedAll(ms)
			} else {
				f.MovedInOrder(ms)
			}
			if !slices.Equal(f.Items, abs(tc.want)) {
				t.Fatalf("got %v, want %v", f.Items, abs(tc.want))
			}
			moved := 0
			for i := range tc.favs {
				if tc.favs[i].Path != tc.want[i].Path {
					moved++
				}
			}
			if hooks != moved || changes != min(moved, 1) {
				t.Errorf("%d hooks for %d favorites, %d changes", hooks, moved, changes)
			}
		})
	}
}

// TestFavoritesMovedSaved: following is saved; not while favorites.json
// cannot be read.
func TestFavoritesMovedSaved(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	f, err := LoadFavorites()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Wait)
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	f.Add(a)
	f.Err = errors.New("broken")
	f.MovedInOrder([]Move{{a, b}})
	if f.Items[0].Path != a {
		t.Fatal("moved while locked")
	}
	f.Err = nil
	f.MovedInOrder([]Move{{a, b}})
	f.Wait()
	if r := ReadFavorites(); r.Err != nil || !slices.Equal(r.items, []Favorite{{Name: "b", Path: b}}) || !f.Own(r) {
		t.Fatalf("saved %v, %v", r.items, r.Err)
	}
}

// TestTreeMoveFavorite: the node of a moved favorite keeps the cursor and
// the folders open below; answers about the old place are dropped.
func TestTreeMoveFavorite(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/s/deep", "other")
	from, to := filepath.Join(root, "a"), filepath.Join(root, "b")
	tr, wait := newTestTree(t, []string{GroupFavorites}, nil)
	tr.SetFavorites([]Favorite{{Name: "other", Path: filepath.Join(root, "other")}, {Name: "a", Path: from}})
	g := tr.Group(GroupFavorites)
	top := g.Children[1]
	tr.Expand(top)
	wait("a", func() bool { return top.Loaded })
	sub := top.Children[0]
	tr.Expand(sub)
	wait("s", func() bool { return sub.Loaded })
	tr.Len()
	tr.SetCursor(slices.Index(tr.visible, sub))
	// The probes of a and of deep may still run: they hold up the rename.
	if err := testtemp.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	gen := top.gen
	tr.MoveFavorite(1, to)
	tr.SetFavorites([]Favorite{{Name: "other", Path: filepath.Join(root, "other")}, {Name: "b", Path: to}})
	if g.Children[1] != top || top.Label != "b" || top.Path != to || top.Index != 1 {
		t.Fatalf("node not kept: %+v", g.Children[1])
	}
	if !top.Expanded || !sub.Expanded || sub.Path != filepath.Join(to, "s") || sub.Children[0].Path != filepath.Join(to, "s", "deep") {
		t.Fatalf("below: %q %v", sub.Path, sub.Expanded)
	}
	if tr.CursorNode() != sub {
		t.Fatal("cursor lost")
	}
	tr.post(treeResult{node: top, gen: gen, list: true}) // listed before the move
	tr.Update()
	if len(top.Children) != 1 {
		t.Fatal("an old answer was applied")
	}
	tr.load(top) // the node below is still the same afterwards
	wait("again", func() bool { return !top.Loading })
	if len(top.Children) != 1 || top.Children[0] != sub {
		t.Fatal("the open folder was lost by the reload")
	}
}

// TestTreeMoveFavoritePending: a favorite moved while it is listed or
// probed gets its answer from the new place.
func TestTreeMoveFavoritePending(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "b/s")
	from, to := filepath.Join(root, "a"), filepath.Join(root, "b") // from is gone already
	tr, wait := newTestTree(t, []string{GroupFavorites}, nil)
	tr.SetFavorites([]Favorite{{Name: "a", Path: from}})
	n := tr.Group(GroupFavorites).Children[0]
	wait("missing", func() bool { return n.Err != "" })
	tr.MoveFavorite(0, to)
	wait("found", func() bool { return n.Err == "" && n.Sub == SubYes })

	tr.SetFavorites(nil)
	tr.SetFavorites([]Favorite{{Name: "a", Path: from}})
	n = tr.Group(GroupFavorites).Children[0]
	tr.load(n)
	tr.MoveFavorite(0, to)
	wait("listed", func() bool { return n.Loaded && !n.Loading })
	if n.Err != "" || len(n.Children) != 1 || n.Children[0].Path != filepath.Join(to, "s") {
		t.Fatalf("err %q, children %v", n.Err, labels(n.Children))
	}
}

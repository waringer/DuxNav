package app

import (
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// setAttr gives the file at path the attributes a.
func setAttr(t *testing.T, path string, a uint32) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err == nil {
		err = windows.SetFileAttributes(p, a)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// groupsOf returns settings that show the groups ids in their order.
func groupsOf(ids ...string) []GroupSetting {
	var gs []GroupSetting
	for _, id := range ids {
		gs = append(gs, GroupSetting{ID: id, Show: true})
	}
	for _, id := range groupIDs {
		if !slices.Contains(ids, id) {
			gs = append(gs, GroupSetting{ID: id})
		}
	}
	return gs
}

// groupList returns the ids of the groups shown.
func groupList(tr *Tree) []string {
	var ids []string
	for _, g := range tr.Groups {
		ids = append(ids, g.Group)
	}
	return ids
}

// TestTreeSetGroups: groups change order and visibility at once; nodes
// shown before stay as they were, groups shown again are built anew, and
// following the lister reveals its folder in This PC shown again.
func TestTreeSetGroups(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/x")
	tr, wait := newTestTree(t, []string{GroupFavorites, GroupKnown, GroupNetwork}, []platform.KnownFolder{{Name: "Root", Path: root}})
	tr.SetFavorites([]Favorite{{Name: "F", Path: root}})
	tr.SetRecentServers([]string{`\\s`})
	known := tr.Group(GroupKnown)
	rootNode := known.Children[0]
	tr.Expand(rootNode)
	wait("children", func() bool { return rootNode.Loaded && !rootNode.Loading })

	// Order.
	if !tr.SetGroups(groupsOf(GroupNetwork, GroupKnown, GroupFavorites)) {
		t.Fatal("order: no change reported")
	}
	if got := groupList(tr); !slices.Equal(got, []string{GroupNetwork, GroupKnown, GroupFavorites}) {
		t.Fatalf("order: %v", got)
	}
	if tr.Group(GroupKnown) != known || known.Children[0] != rootNode || !rootNode.Expanded {
		t.Fatal("order: node not kept")
	}
	if tr.Node(0).Group != GroupNetwork {
		t.Fatalf("order: first row %q", tr.Node(0).Label)
	}
	if tr.SetGroups(groupsOf(GroupNetwork, GroupKnown, GroupFavorites)) {
		t.Fatal("same groups: change reported")
	}

	// Hiding the group of the cursor moves the cursor out of it.
	fav := tr.Group(GroupFavorites)
	tr.setCursorNode(fav.Children[0])
	tr.SetGroups(groupsOf(GroupNetwork, GroupKnown))
	if tr.Group(GroupFavorites) != nil {
		t.Fatal("favorites still shown")
	}
	c := tr.CursorNode()
	for c != nil && c.Parent != nil {
		c = c.Parent
	}
	if c == nil || c == fav {
		t.Fatal("cursor left in the hidden group")
	}

	// Shown again: built with the favorites, servers and known folders.
	tr.SetGroups(groupsOf(GroupKnown))
	tr.SetGroups(groupsOf(GroupFavorites, GroupKnown, GroupNetwork))
	if got := labels(tr.Group(GroupFavorites).Children); !slices.Equal(got, []string{"F"}) {
		t.Fatalf("favorites again: %v", got)
	}
	if got := labels(tr.Group(GroupNetwork).Children); !slices.Equal(got, []string{`\\s`}) {
		t.Fatalf("network again: %v", got)
	}
	tr.SetGroups(groupsOf(GroupFavorites, GroupKnown))
	tr.SetGroups(groupsOf(GroupFavorites, GroupKnown, GroupNetwork)) // network alone
	if got := labels(tr.Group(GroupNetwork).Children); !slices.Equal(got, []string{`\\s`}) {
		t.Fatalf("network alone again: %v", got)
	}
	tr.SetGroups(groupsOf(GroupFavorites))
	tr.SetGroups(groupsOf(GroupFavorites, GroupKnown))
	k2 := tr.Group(GroupKnown)
	if k2 == known || !k2.Expanded || !slices.Equal(labels(k2.Children), []string{"Root"}) {
		t.Fatal("known folders again: not built anew")
	}
	wait("probe of the known folder", func() bool { return k2.Children[0].Sub == SubYes })

	// Following the lister: This PC shown again leads to its folder.
	a := filepath.Join(root, "a")
	tr.Current = a
	tr.SetGroups(groupsOf(GroupFavorites, GroupKnown, GroupThisPC))
	wait("reveal in This PC", func() bool { c := tr.CursorNode(); return c != nil && samePath(c.Path, a) })
}

// TestTreeSetVisibility: switching hidden and system folders lists the
// loaded folders again; expanded children stay, the cursor on a folder
// that goes moves to its parent.
func TestTreeSetVisibility(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/x", "hid/y", "sys")
	setAttr(t, filepath.Join(root, "hid"), windows.FILE_ATTRIBUTE_HIDDEN)
	setAttr(t, filepath.Join(root, "sys"), windows.FILE_ATTRIBUTE_SYSTEM)
	tr, wait := newTestTree(t, []string{GroupKnown}, []platform.KnownFolder{{Name: "Root", Path: root}})
	tr.SetVisibility(false, false)
	rootNode := tr.Node(1)
	tr.Expand(rootNode)
	wait("children", func() bool { return rootNode.Loaded && !rootNode.Loading })
	if got := labels(rootNode.Children); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("hidden off: %v", got)
	}
	a := rootNode.Children[0]
	tr.Expand(a)
	wait("a", func() bool { return a.Loaded && !a.Loading })

	tr.SetVisibility(true, false)
	wait("hidden on", func() bool { return !rootNode.Loading && len(rootNode.Children) == 2 })
	if got := labels(rootNode.Children); !slices.Equal(got, []string{"a", "hid"}) {
		t.Fatalf("hidden on: %v", got)
	}
	if rootNode.Children[0] != a || !a.Expanded {
		t.Fatal("expanded child lost")
	}
	tr.SetVisibility(true, true)
	wait("system on", func() bool { return !rootNode.Loading && len(rootNode.Children) == 3 })

	// The cursor on the hidden folder moves to the parent when it goes.
	tr.setCursorNode(rootNode.Children[1])
	tr.SetVisibility(false, true)
	wait("hidden off", func() bool { return !rootNode.Loading && len(rootNode.Children) == 2 })
	tr.Update()
	if c := tr.CursorNode(); c != rootNode {
		t.Fatalf("cursor on %v", c.Label)
	}

	// Following a lister in hid/y: the reveal stops at root; shown, the
	// tree goes on to y.
	tr, wait = newTestTree(t, []string{GroupThisPC}, nil)
	tr.SetVisibility(false, false)
	y := filepath.Join(root, "hid", "y")
	tr.Reveal(y)
	wait("reveal up to root", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || !samePath(c.Path, root) {
		t.Fatalf("hidden: cursor on %v", c)
	}
	tr.SetVisibility(true, false)
	wait("reveal of y", func() bool { c := tr.CursorNode(); return c != nil && samePath(c.Path, y) })
}

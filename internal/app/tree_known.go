package app

import (
	"slices"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

// setKnown takes the standard folders of NewTree: the recycle bin apart,
// the user folders in known.
func (t *Tree) setKnown(known []platform.KnownFolder) {
	t.known = nil
	for _, k := range known {
		if k.Path == RecycleBin {
			b := k
			t.bin = &b
			continue
		}
		t.known = append(t.known, k)
	}
}

// shownKnown returns the user folders the group GroupKnown shows, in
// their order: those of the settings first as these say, then those
// without an id of UserFolderIDs, last the recycle bin if it is shown
// there.
func (t *Tree) shownKnown() []platform.KnownFolder {
	var out []platform.KnownFolder
	for _, g := range normalizeUserFolders(t.userFolders) {
		if !g.Show {
			continue
		}
		if i := slices.IndexFunc(t.known, func(k platform.KnownFolder) bool { return k.ID == g.ID }); i >= 0 {
			out = append(out, t.known[i])
		}
	}
	for _, k := range t.known {
		if !slices.Contains(userFolderIDs, k.ID) {
			out = append(out, k)
		}
	}
	if t.bin != nil && t.binPlace == BinUserFolders {
		out = append(out, *t.bin)
	}
	return out
}

// setKnownChildren makes the children of n, the group GroupKnown, the
// folders of shownKnown. Children shown before keep their node with its
// expanded and loaded folders; new ones are probed in the background.
func (t *Tree) setKnownChildren(n *Node) {
	old := make(map[string]*Node, len(n.Children))
	for _, c := range n.Children {
		old[samePathKey(c.Path)] = c
	}
	n.Children = nil
	var fresh []*Node
	for _, k := range t.shownKnown() {
		c := old[samePathKey(k.Path)]
		if c == nil {
			c = &Node{Path: k.Path, Kind: NodeKnown, Parent: n, Depth: 1}
			if IsVirtual(k.Path) { // the recycle bin: no folders below
				c.Loaded, c.Sub = true, SubNo
			}
			fresh = append(fresh, c)
		}
		c.Label = i18n.T(k.Name)
		n.Children = append(n.Children, c)
	}
	t.probe(fresh)
	t.dirty = true
}

// binGroup returns the group the recycle bin is shown in, "" if none.
func (t *Tree) binGroup() string {
	switch {
	case t.bin == nil || t.binPlace == BinNone:
		return ""
	case t.binPlace == BinThisPC:
		return GroupThisPC
	}
	return GroupKnown
}

// binItem returns the recycle bin as a child of group, nil if it is not
// shown there.
func (t *Tree) binItem(group string) *treeItem {
	if t.binGroup() != group {
		return nil
	}
	return &treeItem{label: i18n.T(t.bin.Name), path: t.bin.Path, kind: NodeKnown, sub: SubNo}
}

// SetUserFolders shows the user folders as gs says (normalized as in
// settings.json): order and visibility. Folders shown before keep their
// node; a cursor on one that goes moves to the group; following the
// lister, the tree reveals its folder again. It reports whether the
// folders changed.
func (t *Tree) SetUserFolders(gs []GroupSetting) bool {
	if slices.Equal(normalizeUserFolders(gs), normalizeUserFolders(t.userFolders)) {
		return false
	}
	t.userFolders = slices.Clone(gs)
	if n := t.Group(GroupKnown); n != nil {
		t.setKnownChildren(n)
	}
	t.refollow()
	return true
}

// SetRecycleBin shows the recycle bin at place (TreeSettings.RecycleBin):
// last in the group GroupKnown, after the drives of This PC or not at
// all. A cursor on it moves to a row nearby; following the lister, the
// tree reveals it again where it is now. It reports whether the place
// changed.
func (t *Tree) SetRecycleBin(place string) bool {
	place = TreeSettings{RecycleBin: place}.BinPlace()
	if place == t.binPlace {
		return false
	}
	t.binPlace = place
	if t.bin == nil {
		return true
	}
	if n := t.Group(GroupKnown); n != nil {
		t.setKnownChildren(n)
	}
	if n := t.Group(GroupThisPC); n != nil {
		switch {
		case n.Loading:
			t.load(n) // the listing under way has the old place
		case n.Loaded:
			n.Children = slices.DeleteFunc(n.Children, func(c *Node) bool { return c.Path == RecycleBin })
			if it := t.binItem(GroupThisPC); it != nil {
				n.Children = append(n.Children, &Node{Label: it.label, Path: it.path, Kind: it.kind, Parent: n, Depth: n.Depth + 1, Sub: SubNo, Loaded: true})
				n.Sub = SubYes
			}
			t.dirty = true
		}
	}
	t.refollow()
	return true
}

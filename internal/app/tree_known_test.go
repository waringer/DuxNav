package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestUserFolderSettings: tree.userFolders is normalized like the groups
// (unknown and doubled ids dropped, missing ones shown at the end);
// tree.recycleBin is userFolders unless thisPC or none.
func TestUserFolderSettings(t *testing.T) {
	got := normalizeUserFolders([]GroupSetting{{ID: UserMusic, Show: false}, {ID: "bogus", Show: true}, {ID: UserMusic, Show: true}, {ID: UserDesktop, Show: true}})
	want := []GroupSetting{{ID: UserMusic}, {ID: UserDesktop, Show: true}}
	for _, id := range UserFolderIDs() {
		if id != UserMusic && id != UserDesktop {
			want = append(want, GroupSetting{ID: id, Show: true})
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("normalize: %v, want %v", got, want)
	}
	def := DefaultSettings().Tree
	if len(def.UserFolders) != len(UserFolderIDs()) || def.UserFolders[0] != (GroupSetting{ID: UserDesktop, Show: true}) || def.BinPlace() != BinUserFolders {
		t.Fatalf("defaults: %v %q", def.UserFolders, def.BinPlace())
	}
	for in, out := range map[string]string{"": BinUserFolders, "bogus": BinUserFolders, BinThisPC: BinThisPC, BinNone: BinNone, BinUserFolders: BinUserFolders} {
		if got := (TreeSettings{RecycleBin: in}).BinPlace(); got != out {
			t.Fatalf("BinPlace(%q) = %q, want %q", in, got, out)
		}
	}
	if UserFolderLabel(UserDownloads) != "Downloads" {
		t.Fatalf("label %q", UserFolderLabel(UserDownloads))
	}
}

// knownTestTree returns a tree with the groups User Folders and This PC,
// This PC with the volume of root as its drive, and the user folders
// Desktop, Documents and Downloads in root, one without an id and the
// recycle bin, all as s says.
func knownTestTree(t *testing.T, s TreeSettings) (*Tree, func(string, func() bool), string) {
	t.Helper()
	root := t.TempDir()
	mkdirs(t, root, "desk/sub", "docs/sub", "down", "other")
	known := []platform.KnownFolder{
		{ID: UserDesktop, Name: "Desktop", Path: filepath.Join(root, "desk")},
		{ID: UserDocuments, Name: "Documents", Path: filepath.Join(root, "docs")},
		{ID: UserDownloads, Name: "Downloads", Path: filepath.Join(root, "down")},
		{Name: "Other", Path: filepath.Join(root, "other")},
		{Name: RecycleBinLabel, Path: RecycleBin},
	}
	tr, wait := newTestTree(t, []string{GroupKnown, GroupThisPC}, nil)
	vol := filepath.VolumeName(root) + string(filepath.Separator)
	tr.drivesFor = func() []platform.Drive { return []platform.Drive{{Root: vol, Label: "Disk", Ready: true}} }
	tr.userFolders, tr.binPlace = s.UserFolders, s.BinPlace()
	tr.setKnown(known)
	tr.setKnownChildren(tr.Group(GroupKnown))
	if pc := tr.Group(GroupThisPC); pc.Loaded || pc.Loading { // listed with the real drives
		tr.load(pc)
		wait("this pc", func() bool { return !pc.Loading })
	}
	return tr, wait, root
}

// TestTreeUserFolders: the group User Folders shows the user folders in
// the order of the settings, without the hidden ones; those without an id
// and the recycle bin come last. A change keeps the nodes with their
// folders, probes new ones and moves a cursor on a hidden one; following
// the lister, the tree reveals its folder again.
func TestTreeUserFolders(t *testing.T) {
	tr, wait, root := knownTestTree(t, TreeSettings{UserFolders: []GroupSetting{{ID: UserDownloads, Show: true}, {ID: UserDesktop}}})
	g := tr.Group(GroupKnown)
	if got := labels(g.Children); !slices.Equal(got, []string{"Downloads", "Documents", "Other", RecycleBinLabel}) {
		t.Fatalf("start: %v", got)
	}
	// The cursor on Downloads, the lister there.
	down := filepath.Join(root, "down")
	tr.Len() // rebuild the rows
	tr.SetCursor(slices.Index(tr.visible, g.Children[0]))
	tr.Reveal(down)
	wait("reveal", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c != g.Children[0] {
		t.Fatalf("cursor on %v", c.Path)
	}
	// Documents expanded after the reveal (which collapses the others).
	docs := g.Children[1]
	tr.Expand(docs)
	wait("documents", func() bool { return docs.Loaded && !docs.Loading })

	if !tr.SetUserFolders([]GroupSetting{{ID: UserDocuments, Show: true}, {ID: UserDesktop, Show: true}, {ID: UserDownloads}}) {
		t.Fatal("no change")
	}
	if got := labels(g.Children); !slices.Equal(got, []string{"Documents", "Desktop", "Other", RecycleBinLabel}) {
		t.Fatalf("changed: %v", got)
	}
	if g.Children[0] != docs || !docs.Expanded || len(docs.Children) != 1 {
		t.Fatal("documents lost their node")
	}
	desk := g.Children[1]
	wait("desktop probed", func() bool { return desk.Sub == SubYes })
	// Downloads went: the tree reveals the folder in This PC.
	wait("refollow", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || !samePath(c.Path, down) || c.Kind != NodeDir {
		t.Fatalf("cursor on %v", c)
	}
	if tr.SetUserFolders([]GroupSetting{{ID: UserDocuments, Show: true}, {ID: UserDesktop, Show: true}, {ID: UserDownloads}, {ID: UserPictures, Show: true}}) {
		t.Fatal("the same folders changed")
	}
}

// TestTreeRecycleBinPlace: the recycle bin stands last under User
// Folders, after the drives of This PC (also after a reload of the
// drives, also when This PC is loaded later or is loading) or nowhere;
// following the lister, the tree reveals it where it is now and leaves the
// cursor if it is nowhere.
func TestTreeRecycleBinPlace(t *testing.T) {
	tr, wait, _ := knownTestTree(t, TreeSettings{})
	known, pc := tr.Group(GroupKnown), tr.Group(GroupThisPC)
	tr.Expand(pc)
	wait("this pc", func() bool { return pc.Loaded && !pc.Loading })
	bins := func() (inKnown, inPC bool) {
		inKnown = len(known.Children) > 0 && known.Children[len(known.Children)-1].Path == RecycleBin
		inPC = len(pc.Children) == 2 && pc.Children[0].Kind == NodeDrive && pc.Children[1].Path == RecycleBin
		return
	}
	if k, p := bins(); !k || p || len(pc.Children) != 1 {
		t.Fatalf("start: known %v, this pc %v", labels(known.Children), labels(pc.Children))
	}
	tr.Reveal(RecycleBin)
	wait("reveal", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || c.Parent != known || c.Path != RecycleBin {
		t.Fatalf("cursor on %v", c)
	}
	// Search results are not in the tree: cursor and open branches stay.
	docs := known.Children[slices.Index(labels(known.Children), "Documents")]
	tr.Expand(docs)
	wait("documents", func() bool { return docs.Loaded && !docs.Loading })
	search := FormatSearchPath(SearchQuery{From: `C:\x`})
	tr.Reveal(search)
	wait("reveal search", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || c.Path != RecycleBin || !pc.Expanded || !docs.Expanded || tr.Current != search {
		t.Fatalf("search: cursor on %v, this pc open %v, documents open %v", c, pc.Expanded, docs.Expanded)
	}
	tr.Reveal(RecycleBin) // the location again, for the moves below
	wait("reveal", func() bool { return !tr.revealing })

	if !tr.SetRecycleBin(BinThisPC) || tr.SetRecycleBin(BinThisPC) {
		t.Fatal("changed twice")
	}
	if k, p := bins(); k || !p {
		t.Fatalf("this pc: known %v, this pc %v", labels(known.Children), labels(pc.Children))
	}
	wait("refollow", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || c.Parent != pc || c.Path != RecycleBin {
		t.Fatalf("cursor on %v", c)
	}
	tr.RefreshDrives()
	wait("drives", func() bool { return !pc.Loading })
	if _, p := bins(); !p {
		t.Fatalf("after the drives: %v", labels(pc.Children))
	}

	tr.SetRecycleBin(BinNone)
	if k, p := bins(); k || p || len(pc.Children) != 1 {
		t.Fatalf("none: known %v, this pc %v", labels(known.Children), labels(pc.Children))
	}
	c := tr.CursorNode()
	tr.Reveal(RecycleBin)
	wait("reveal none", func() bool { return !tr.revealing })
	if tr.CursorNode() != c {
		t.Fatalf("cursor moved to %v", tr.CursorNode())
	}

	// This PC reloading: the listing under way had no recycle bin. Not
	// following: revealing the bin would read This PC once more anyway.
	tr.Follow = false
	tr.RefreshDrives()
	tr.SetRecycleBin(BinThisPC)
	wait("reload", func() bool { return !pc.Loading })
	if _, p := bins(); !p {
		t.Fatalf("while loading: %v", labels(pc.Children))
	}
}

// TestTreeRecycleBinThisPCUnloaded: with This PC not loaded yet, the
// first listing has the recycle bin where it is then.
func TestTreeRecycleBinThisPCUnloaded(t *testing.T) {
	tr, wait, _ := knownTestTree(t, TreeSettings{RecycleBin: BinUserFolders})
	pc := tr.Group(GroupThisPC)
	tr.SetRecycleBin(BinThisPC)
	tr.Expand(pc)
	wait("this pc", func() bool { return pc.Loaded && !pc.Loading })
	if got := labels(pc.Children); len(got) != 2 || got[1] != RecycleBinLabel {
		t.Fatalf("this pc: %v", got)
	}
	if got := labels(tr.Group(GroupKnown).Children); slices.Contains(got, RecycleBinLabel) {
		t.Fatalf("known: %v", got)
	}
}

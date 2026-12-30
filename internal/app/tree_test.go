package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// newTestTree returns a tree with the given groups and a function that
// runs Update until cond holds.
func newTestTree(t *testing.T, groups []string, known []platform.KnownFolder) (*Tree, func(what string, cond func() bool)) {
	t.Helper()
	dirty := make(chan struct{}, 1)
	s := TreeSettings{Follow: true}
	for _, g := range groupIDs {
		s.Groups = append(s.Groups, GroupSetting{ID: g, Show: slices.Contains(groups, g)})
	}
	tr := NewTree(local.FS{}, func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	}, s, known)
	t.Cleanup(tr.Close)
	wait := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.After(20 * time.Second)
		for {
			tr.Update()
			if cond() {
				return
			}
			select {
			case <-dirty:
			case <-time.After(20 * time.Millisecond):
			case <-deadline:
				t.Fatalf("timeout waiting for %s", what)
			}
		}
	}
	return tr, wait
}

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func labels(ns []*Node) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Label)
	}
	return out
}

func TestTreeExpandAndProbe(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "b", "a10/x", "a2", "A1")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tr, wait := newTestTree(t, []string{GroupKnown}, []platform.KnownFolder{{Name: "Root", Path: root}})
	if tr.Len() != 2 || tr.Node(1).Label != "Root" {
		t.Fatalf("rows: %d", tr.Len())
	}
	rootNode := tr.Node(1)
	wait("probe of root", func() bool { return rootNode.Sub == SubYes })
	tr.Expand(rootNode)
	wait("children", func() bool { return rootNode.Loaded })
	if got := labels(rootNode.Children); !slices.Equal(got, []string{"A1", "a2", "a10", "b"}) {
		t.Fatalf("children %v", got)
	}
	wait("probes", func() bool {
		for _, c := range rootNode.Children {
			if c.Sub == SubUnknown {
				return false
			}
		}
		return true
	})
	for _, c := range rootNode.Children {
		if want := c.Label == "a10"; (c.Sub == SubYes) != want || c.Expandable() != want {
			t.Errorf("%s: sub %v", c.Label, c.Sub)
		}
	}
	if tr.Len() != 6 {
		t.Fatalf("rows after expand: %d", tr.Len())
	}

	// Cursor inside a collapsed node moves to the node.
	tr.SetCursor(3) // a2
	tr.Collapse(rootNode)
	if tr.CursorNode() != rootNode || tr.Len() != 2 {
		t.Fatalf("cursor %v rows %d", tr.CursorNode(), tr.Len())
	}
	tr.Right() // expands again and reloads
	wait("reload", func() bool { return !rootNode.Loading })
	tr.Right()
	if tr.CursorNode().Label != "A1" {
		t.Fatalf("Right: %v", tr.CursorNode().Label)
	}
	tr.Left()
	if tr.CursorNode() != rootNode {
		t.Fatal("Left: not on parent")
	}

	// A new folder appears after ReloadPath; expanded children stay.
	a10 := rootNode.Children[2]
	tr.Expand(a10)
	wait("a10", func() bool { return a10.Loaded })
	mkdirs(t, root, "c")
	tr.ReloadPath(root)
	wait("reloaded", func() bool { return len(rootNode.Children) == 5 })
	if rootNode.Children[2] != a10 || !a10.Expanded {
		t.Fatal("expanded child lost")
	}
}

// TestTreeTouched: folders a job changed are updated although no lister
// shows them: a loaded node is listed again, an unloaded one probed again.
func TestTreeTouched(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "dst", "empty", "src/x")
	tr, wait := newTestTree(t, []string{GroupKnown}, []platform.KnownFolder{{Name: "Root", Path: root}})
	rootNode := tr.Node(1)
	tr.Expand(rootNode)
	wait("children", func() bool { return rootNode.Loaded })
	child := func(name string) *Node {
		for _, c := range rootNode.Children {
			if c.Label == name {
				return c
			}
		}
		return nil
	}
	wait("probes", func() bool {
		return child("dst").Sub == SubNo && child("empty").Sub == SubNo && child("src").Sub == SubYes
	})
	dst, empty := child("dst"), child("empty")

	// A new folder in an unloaded node probed as empty: only that node is
	// reported.
	mkdirs(t, root, filepath.Join("empty", "new"))
	tr.Touched([]string{filepath.Join(root, "empty")})
	wait("probe of empty", func() bool { return empty.Sub == SubYes })
	if rootNode.Loading || empty.Loaded {
		t.Fatal("more than the reported node reloaded")
	}

	// A cut and paste of src into dst: the job reports both folders.
	if err := testtemp.Rename(filepath.Join(root, "src"), filepath.Join(root, "dst", "src")); err != nil {
		t.Fatal(err)
	}
	tr.Touched(nil) // nothing to do
	if rootNode.Loading || len(rootNode.Children) != 3 {
		t.Fatal("Touched(nil) reloaded")
	}
	tr.Touched([]string{spelled(root, strings.ToUpper(root)), filepath.Join(root, "dst")})
	wait("reload", func() bool { return !rootNode.Loading && len(rootNode.Children) == 2 })
	if child("dst") != dst || !dst.Expandable() || dst.Loaded {
		t.Fatalf("dst: same %v sub %v loaded %v", child("dst") == dst, dst.Sub, dst.Loaded)
	}
}

func TestTreeReveal(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/deep/er", "b")
	target := filepath.Join(root, "a", "deep", "er")
	tr, wait := newTestTree(t, []string{GroupThisPC}, nil)
	tr.Reveal(target)
	wait("reveal", func() bool { return !tr.revealing })
	n := tr.CursorNode()
	if n == nil || !samePath(n.Path, target) || tr.ScrollTo != tr.Cursor {
		t.Fatalf("cursor on %v", n)
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if !p.Expanded {
			t.Fatalf("%s not expanded", p.Path)
		}
	}
	// A folder created after its parent was listed is found by a reload.
	mkdirs(t, root, "a/new")
	tr.Reveal(filepath.Join(root, "a", "new"))
	wait("reveal new", func() bool { return !tr.revealing })
	if n := tr.CursorNode(); !samePath(n.Path, filepath.Join(root, "a", "new")) {
		t.Fatalf("cursor on %v", n.Path)
	}
	// A missing folder stops at the deepest existing one.
	tr.Reveal(filepath.Join(root, "b", "missing"))
	wait("reveal missing", func() bool { return !tr.revealing })
	if n := tr.CursorNode(); !samePath(n.Path, filepath.Join(root, "b")) {
		t.Fatalf("cursor on %v", n.Path)
	}
	// Only the way to the current folder stays open.
	a := tr.CursorNode().Parent.Children[0] // cursor is on b
	tr.Expand(a)
	wait("a", func() bool { return a.Loaded && !a.Loading })
	tr.Reveal(filepath.Join(root, "b"))
	wait("reveal b", func() bool { return !tr.revealing })
	if a.Expanded || a.Label != "a" {
		t.Fatal("other branch still open")
	}
	tr.Reveal(target)
	wait("reveal again", func() bool { return !tr.revealing })
	if !tr.CursorNode().Parent.Expanded {
		t.Fatal("other branch still open")
	}
	// A clicked node with the path keeps the cursor and its branch.
	deep := tr.CursorNode().Parent
	tr.SetCursor(slices.Index(tr.visible, deep))
	tr.Expand(deep)
	tr.Reveal(deep.Path)
	if tr.CursorNode() != deep || !deep.Expanded || tr.revealing {
		t.Fatal("clicked node lost")
	}
	tr.Reveal(ThisPC)
	if tr.CursorNode() != tr.Group(GroupThisPC) {
		t.Fatal("This PC not revealed")
	}
}

func TestRevealChain(t *testing.T) {
	// Folders in a share: UNC paths are Windows only.
	if g, c := revealChain(`\\srv\share\a`); runtime.GOOS == "windows" && (g != GroupNetwork || !slices.Equal(c, []string{`\\srv`, `\\srv\share`, `\\srv\share\a`})) {
		t.Fatalf("unc: %s %v", g, c)
	}
	root := t.TempDir()
	g, c := revealChain(root)
	if g != GroupThisPC || len(c) < 2 || c[len(c)-1] != root || filepath.Dir(c[0]) != c[0] {
		t.Fatalf("local: %s %v", g, c)
	}
}

func TestTreeServersAndFavorites(t *testing.T) {
	tr, _ := newTestTree(t, []string{GroupFavorites, GroupNetwork}, nil)
	tr.SetRecentServers([]string{`\\a`, `\\b`})
	again := spelled(`\\b`, `\\B`)
	tr.AddRecentServer(again)
	if !slices.Equal(tr.RecentServers, []string{again, `\\a`}) {
		t.Fatalf("recent %v", tr.RecentServers)
	}
	missing := filepath.Join(t.TempDir(), "gone")
	tr.SetFavorites([]Favorite{{Name: "Gone", Path: missing}, {Name: "Share", Path: `\\c\share`}})
	net := tr.Group(GroupNetwork)
	if got := labels(net.Children); !slices.Equal(got, []string{again, `\\a`, `\\c`}) {
		t.Fatalf("servers %v", got)
	}
	fav := tr.Group(GroupFavorites)
	if got := labels(fav.Children); !slices.Equal(got, []string{"Gone", "Share"}) || fav.Children[1].Index != 1 {
		t.Fatalf("favorites %v", got)
	}
	gone := fav.Children[0]
	deadline := time.Now().Add(10 * time.Second)
	for gone.Err == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tr.Update()
	}
	if gone.Err == "" || gone.Expandable() {
		t.Fatalf("missing favorite: err %q sub %v", gone.Err, gone.Sub)
	}
	// Reordering keeps the nodes.
	share := fav.Children[1]
	tr.SetFavorites([]Favorite{{Name: "S", Path: `\\c\share`, Icon: IconTabler + "server"}, {Name: "Gone", Path: missing}})
	if fav.Children[0] != share || share.Label != "S" || share.Index != 0 || share.Icon != IconTabler+"server" {
		t.Fatal("favorite node not kept")
	}
}

// Visited servers can be forgotten one by one or all; a server with a
// favorite on it stays in the network group.
func TestTreeForgetServers(t *testing.T) {
	tr, _ := newTestTree(t, []string{GroupNetwork}, nil)
	tr.SetRecentServers([]string{`\\a`, `\\b`, `\\c`})
	tr.SetFavorites([]Favorite{{Name: "Share", Path: `\\c\share`}})
	net := tr.Group(GroupNetwork)
	if !tr.RemoveRecentServer(spelled(`\\a`, `\\A`)) || tr.RemoveRecentServer(`\\x`) {
		t.Fatal("remove")
	}
	if got := labels(net.Children); !slices.Equal(got, []string{`\\b`, `\\c`}) {
		t.Fatalf("after remove %v", got)
	}
	if !tr.FavoriteServer(spelled(`\\c`, `\\C`)) || tr.FavoriteServer(`\\b`) || !tr.IsRecentServer(spelled(`\\b`, `\\B`)) {
		t.Fatal("favorite or recent server")
	}
	tr.RemoveRecentServer(`\\c`) // the favorite keeps it
	if got := labels(net.Children); !slices.Equal(got, []string{`\\b`, `\\c`}) {
		t.Fatalf("favorite server %v", got)
	}
	tr.ClearRecentServers()
	if got := labels(net.Children); len(tr.RecentServers) != 0 || !slices.Equal(got, []string{`\\c`}) {
		t.Fatalf("after clear %v, recent %v", got, tr.RecentServers)
	}
}

func TestFavorites(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	f, err := LoadFavorites()
	if err != nil || len(f.Items) != 0 {
		t.Fatalf("load: %v %v", f.Items, err)
	}
	t.Cleanup(f.Wait) // before SetDir(""), also after a Fatal
	changes := 0
	f.OnChange = func() { changes++ }
	root := t.TempDir()
	a, b := filepath.Join(root, "Alpha"), filepath.Join(root, "Beta")
	if !f.Add(a) || f.Add(a+string(filepath.Separator)) || !f.Add(b) || !f.Add(`\\srv\share`) {
		t.Fatal("add")
	}
	f.Rename(0, "First")
	f.SetIcon(0, IconTabler+"home")
	f.SetIcon(0, IconTabler+"home") // unchanged: no change event
	f.SetIcon(1, IconTabler+"code")
	f.SetIcon(1, "")
	f.Move(2, 0)
	f.Rename(1, "Erste") // the icon stays with the item
	f.Remove(2)
	f.Wait()
	if changes != 10 {
		t.Fatalf("changes %d", changes)
	}
	g, err := LoadFavorites()
	if err != nil {
		t.Fatal(err)
	}
	want := []Favorite{{Name: "share", Path: `\\srv\share`}, {Name: "Erste", Path: a, Icon: IconTabler + "home"}}
	if !slices.Equal(g.Items, want) {
		t.Fatalf("roundtrip %v", g.Items)
	}
	dir, _ := config.Dir()
	data, err := os.ReadFile(filepath.Join(dir, FavoritesFile))
	if err != nil || strings.Count(string(data), `"icon"`) != 1 {
		t.Fatalf("an empty icon is saved: %s %v", data, err)
	}
	inShare := `\\srv\share\x`
	if runtime.GOOS != "windows" {
		inShare = "/share/x" // UNC paths are Windows only
	}
	for p, want := range map[string]string{`\\srv`: "srv", inShare: "x", ThisPC: "This PC"} {
		if got := FavoriteName(p); got != want {
			t.Errorf("FavoriteName(%q) = %q", p, got)
		}
	}
}

// TestFavoriteSetPath: a full path only, no other favorite; a default name
// follows the folder, a chosen one stays.
func TestFavoriteSetPath(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	f, err := LoadFavorites()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Wait) // before SetDir(""), also after a Fatal
	changes := 0
	f.OnChange = func() { changes++ }
	root := t.TempDir()
	a, b, c := filepath.Join(root, "Alpha"), filepath.Join(root, "Beta"), filepath.Join(root, "Gamma")
	f.Add(a)
	f.Add(b)
	f.Rename(1, "Mine")
	changes = 0
	for _, bad := range []struct {
		path string
		want error
	}{
		{"  ", ErrFavoriteNoPath},
		{`sub\dir`, ErrFavoriteRelative},
		{b + string(filepath.Separator), errFavoriteTwice("Mine")},
	} {
		if err := f.SetPath(0, bad.path); err != bad.want {
			t.Errorf("SetPath(%q) = %v, want %v", bad.path, err, bad.want)
		}
	}
	if changes != 0 || f.Items[0].Path != a {
		t.Fatalf("refused paths changed %v (%d changes)", f.Items[0], changes)
	}
	if err := f.SetPath(0, `"`+c+string(filepath.Separator)+`"`); err != nil {
		t.Fatal(err)
	}
	if err := f.SetPath(1, "this pc"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetPath(1, "This PC"); err != nil { // unchanged
		t.Fatal(err)
	}
	want := []Favorite{{Name: "Gamma", Path: c}, {Name: "Mine", Path: ThisPC}}
	if !slices.Equal(f.Items, want) || changes != 2 {
		t.Fatalf("items %v, %d changes", f.Items, changes)
	}
	f.Wait()
}

// TestFavoriteInsert: a new favorite goes where asked, with the folder's
// name if it has none; a blank, relative or known folder is refused.
func TestFavoriteInsert(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	f, err := LoadFavorites()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Wait) // before SetDir(""), also after a Fatal
	changes := 0
	f.OnChange = func() { changes++ }
	root := t.TempDir()
	a, b, c := filepath.Join(root, "Alpha"), filepath.Join(root, "Beta"), filepath.Join(root, "Gamma")
	f.Add(a)
	f.Add(c)
	changes = 0
	for _, bad := range []struct {
		path string
		want error
	}{
		{"", ErrFavoriteNoPath},
		{`sub\dir`, ErrFavoriteRelative},
		{a + string(filepath.Separator), errFavoriteTwice("Alpha")},
	} {
		if err := f.Insert(1, Favorite{Path: bad.path}); err != bad.want {
			t.Errorf("Insert(%q) = %v, want %v", bad.path, err, bad.want)
		}
	}
	if changes != 0 || len(f.Items) != 2 {
		t.Fatalf("refused paths changed %v (%d changes)", f.Items, changes)
	}
	if err := f.Insert(1, Favorite{Name: "  ", Path: `"` + b + string(filepath.Separator) + `"`}); err != nil {
		t.Fatal(err)
	}
	if err := f.Insert(9, Favorite{Name: "Home", Path: "this pc", Icon: "tabler:home"}); err != nil {
		t.Fatal(err)
	}
	want := []Favorite{{Name: "Alpha", Path: a}, {Name: "Beta", Path: b}, {Name: "Gamma", Path: c}, {Name: "Home", Path: ThisPC, Icon: "tabler:home"}}
	if !slices.Equal(f.Items, want) || changes != 2 {
		t.Fatalf("items %v, %d changes", f.Items, changes)
	}
	f.Wait()
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	s, err := LoadSettings()
	if err != nil || !s.Tree.Follow || len(s.Tree.Groups) != 4 {
		t.Fatalf("defaults: %+v %v", s, err)
	}
	if _, err := os.Stat(filepath.Join(dir, SettingsFile)); err != nil {
		t.Fatal("settings file not created")
	}
	data := `{
		// user edited
		"version": 1,
		"tree": {"groups": [{"id": "thispc", "show": true}, {"id": "bogus"}, {"id": "favorites", "show": false},]},
	}`
	if err := os.WriteFile(filepath.Join(dir, SettingsFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := []GroupSetting{{GroupThisPC, true}, {GroupFavorites, false}, {GroupKnown, true}, {GroupNetwork, true}}
	if !slices.Equal(s.Tree.Groups, want) || !s.Tree.Follow {
		t.Fatalf("groups %+v follow %v", s.Tree.Groups, s.Tree.Follow)
	}
}

func TestTreeRevealFavorite(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/deep", "b")
	target := filepath.Join(root, "a", "deep")
	tr, wait := newTestTree(t, []string{GroupFavorites, GroupThisPC}, nil)
	tr.SetFavorites([]Favorite{{Name: "Deep", Path: target}})
	fav := tr.Group(GroupFavorites).Children[0]
	tr.Expand(tr.Group(GroupFavorites))
	tr.Len() // rebuild the rows
	tr.SetCursor(slices.Index(tr.visible, fav))
	// Clicking the favorite navigates; the tree reveals the folder in This PC
	// but the cursor stays on the favorite.
	tr.Reveal(target)
	wait("reveal favorite", func() bool { return !tr.revealing })
	if tr.CursorNode() != fav {
		t.Fatalf("cursor moved to %v", tr.CursorNode().Path)
	}
	var found *Node
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n != fav && n.Kind == NodeDir && samePath(n.Path, target) {
				found = n
			}
			walk(n.Children)
		}
	}
	walk(tr.Group(GroupThisPC).Children)
	if found == nil {
		t.Fatal("folder not revealed in This PC")
	}
	for p := found.Parent; p != nil; p = p.Parent {
		if !p.Expanded {
			t.Fatalf("%s not expanded", p.Label)
		}
	}
}

// TestSlowClickWindow: no value is no limit (0), 0 is off (negative),
// else the own value; null in the file is no value.
func TestSlowClickWindow(t *testing.T) {
	v := func(n int) *int { return &n }
	for _, s := range []struct {
		v    *int
		want time.Duration
	}{{nil, 0}, {v(0), -1}, {v(-5), -1}, {v(800), 800 * time.Millisecond}} {
		if got := (ListerSettings{SlowClick: s.v}).SlowClickWindow(); got != s.want {
			t.Fatalf("%v: %v, want %v", s.v, got, s.want)
		}
	}
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	for data, want := range map[string]time.Duration{
		`{"version": 1, "lister": {"slowClick": null}}`: 0,
		`{"version": 1, "lister": {"slowClick": 1500}}`: 1500 * time.Millisecond,
		`{"version": 1, "lister": {"slowClick": 0}}`:    -1,
	} {
		if err := os.WriteFile(filepath.Join(dir, SettingsFile), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := LoadSettings()
		if err != nil || s.Lister.SlowClickWindow() != want {
			t.Fatalf("%s: %v %v", data, s.Lister.SlowClickWindow(), err)
		}
	}
}

// A disconnected network drive can be expanded: that connects it. So can a
// drive that does not respond: it may by then.
func TestTreeDisconnectedDrive(t *testing.T) {
	tr, wait := newTestTree(t, []string{GroupThisPC}, nil)
	tr.drivesFor = func() []platform.Drive {
		return []platform.Drive{
			{Root: `C:\`, Type: platform.DriveFixed, Ready: true},
			{Root: `M:\`, Type: platform.DriveNetwork, Remote: `\srv\share`, Disconnected: true},
			{Root: `R:\`, Type: platform.DriveFixed, Pending: true},
			{Root: `Z:\`, Type: platform.DriveOptical}, // no disc
		}
	}
	g := tr.Group(GroupThisPC)
	tr.Expand(g)
	wait("drives", func() bool { return g.Loaded && !g.Loading })
	tr.RefreshDrives()
	wait("fake drives", func() bool { return !g.Loading && len(g.Children) == 4 })
	want := map[string]bool{`C:\`: true, `M:\`: true, `R:\`: true, `Z:\`: false}
	for _, n := range g.Children {
		if n.Expandable() != want[n.Path] {
			t.Errorf("%s expandable %v, want %v", n.Path, n.Expandable(), want[n.Path])
		}
	}
}

// A drive that failed to load while its server was off, connected again by
// an access outside the tree, loads again after RefreshFailed: no error,
// expandable, and the tree reveals the lister's folder on it.
func TestTreeRefreshFailedDrive(t *testing.T) {
	drive, dir := `Q:\`, `Q:\cache`
	if runtime.GOOS != "windows" {
		drive, dir = "/", "/cache"
	}
	f := reconnectFS{denyFS{dirs: map[string][]vfs.Entry{
		drive: {{Name: "cache", Attr: vfs.AttrDir}},
		dir:   {},
	}}, map[string]error{drive: errors.New("network path not found")}, nil}
	tr, wait := newTestTree(t, []string{GroupThisPC}, nil)
	tr.fs = f
	tr.drivesFor = func() []platform.Drive {
		return []platform.Drive{{Root: drive, Type: platform.DriveNetwork, Ready: true}}
	}
	g := tr.Group(GroupThisPC)
	tr.Expand(g)
	wait("drives", func() bool { return g.Loaded && !g.Loading })
	tr.RefreshDrives()
	wait("fake drive", func() bool { return !g.Loading && len(g.Children) == 1 })
	tr.Reveal(dir)
	wait("reveal ends", func() bool { return !tr.revealing })
	n := g.Children[0]
	if n.Err == "" || n.Expandable() {
		t.Fatalf("failed drive: err %q, expandable %v", n.Err, n.Expandable())
	}
	delete(f.fail, drive)
	tr.RefreshDrives()
	tr.RefreshFailed()
	wait("folder revealed", func() bool { c := tr.CursorNode(); return c != nil && c.Path == dir })
	if n.Err != "" || !n.Expandable() {
		t.Errorf("after refresh: err %q, expandable %v", n.Err, n.Expandable())
	}
}

// A server that failed to list while it was off lists its shares again
// after RefreshFailed; servers that listed fine are not read again.
func TestTreeRefreshFailed(t *testing.T) {
	// empty listed no shares, without an error, while starting up.
	const off, on, empty = `\\off`, `\\on`, `\\empty`
	f := reconnectFS{denyFS{dirs: map[string][]vfs.Entry{
		off:   {{Name: "config", Attr: vfs.AttrDir}},
		on:    {{Name: "pub", Attr: vfs.AttrDir}},
		empty: {},
		// An empty folder is no failure: it is not read again.
		on + `\pub`:                     {{Name: "sub", Attr: vfs.AttrDir}},
		filepath.Join(on+`\pub`, "sub"): {},
	}}, map[string]error{off: errors.New("network path not found")}, nil}
	tr, wait := newTestTree(t, []string{GroupNetwork}, nil)
	tr.fs = f
	tr.SetRecentServers([]string{off, on, empty})
	g := tr.Group(GroupNetwork)
	tr.Expand(g)
	srv := map[string]*Node{}
	for _, n := range g.Children {
		srv[n.Path] = n
		tr.Expand(n)
	}
	wait("servers", func() bool {
		for _, n := range srv {
			if !n.Loaded || n.Loading {
				return false
			}
		}
		return true
	})
	if srv[off].Expandable() || srv[off].Err == "" || srv[empty].Expandable() {
		t.Fatalf("failed server: expandable %v, err %q; empty expandable %v", srv[off].Expandable(), srv[off].Err, srv[empty].Expandable())
	}
	pub := srv[on].Children[0]
	tr.Expand(pub)
	wait("share", func() bool { return pub.Loaded && !pub.Loading && len(pub.Children) == 1 })
	sub := pub.Children[0]
	tr.Expand(sub)
	wait("empty folder", func() bool { return sub.Loaded && !sub.Loading })
	gen, subGen := srv[on].gen, sub.gen
	delete(f.fail, off)
	f.dirs[empty] = []vfs.Entry{{Name: "pub", Attr: vfs.AttrDir}}
	tr.RefreshFailed()
	wait("servers again", func() bool {
		return !srv[off].Loading && len(srv[off].Children) == 1 && !srv[empty].Loading && len(srv[empty].Children) == 1
	})
	if !srv[off].Expandable() || srv[off].Err != "" || srv[on].gen != gen {
		t.Errorf("after refresh: expandable %v, err %q, listed server read again %v", srv[off].Expandable(), srv[off].Err, srv[on].gen != gen)
	}
	if sub.gen != subGen {
		t.Error("empty folder read again")
	}
}

// Following a lister on a share of a server that was off, the tree reveals
// the share once RefreshFailed read the server again.
func TestTreeRefreshFailedReveals(t *testing.T) {
	const server, share = `\\off`, `\\off\config`
	f := reconnectFS{denyFS{dirs: map[string][]vfs.Entry{
		server: {{Name: "config", Attr: vfs.AttrDir}},
		share:  {},
	}}, map[string]error{server: errors.New("network path not found")}, nil}
	tr, wait := newTestTree(t, []string{GroupNetwork}, nil)
	tr.fs = f
	tr.Expand(tr.Group(GroupNetwork))
	tr.Reveal(share)
	wait("reveal ends", func() bool { return !tr.revealing })
	if c := tr.CursorNode(); c == nil || c.Path != server {
		t.Fatalf("cursor on %v; want the server", c)
	}
	delete(f.fail, server)
	tr.RefreshFailed()
	wait("share revealed", func() bool { c := tr.CursorNode(); return c != nil && c.Path == share })
}

// TestTreePseudoFavorites: This PC and the recycle bin as favorites are no
// folders on disk: they are never looked for there, so never missing, and have
// nothing to expand. A favorite whose folder is gone still says so.
func TestTreePseudoFavorites(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	tr, wait := newTestTree(t, []string{GroupFavorites}, nil)
	tr.SetFavorites([]Favorite{{Name: "PC", Path: ThisPC}, {Name: "Bin", Path: RecycleBin}, {Name: "Gone", Path: gone}})
	fav := tr.Group(GroupFavorites).Children
	check := func(when string) {
		t.Helper()
		// All that was asked for in the background has answered.
		wait("the answers "+when, func() bool {
			return !slices.ContainsFunc(fav, func(n *Node) bool { return n.Loading || n.probing != nil })
		})
		for _, n := range fav[:2] {
			if n.Err != "" || n.Expandable() || !n.Navigable() {
				t.Errorf("%s, %s: error %q, expandable %v, navigable %v", when, n.Label, n.Err, n.Expandable(), n.Navigable())
			}
		}
	}
	check("at first")
	if fav[2].Err == "" {
		t.Error("the missing folder has no error")
	}
	for _, n := range fav[:2] {
		tr.Reload(n)
	}
	check("after Reload")
	tr.SetVisibility(true, true)
	check("after SetVisibility")
	tr.RefreshFailed()
	check("after RefreshFailed")
	tr.Touched([]string{ThisPC})
	check("after Touched")
}

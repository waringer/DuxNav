package app

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"sync"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// NodeKind tells what a tree node stands for.
type NodeKind uint8

const (
	NodeGroup NodeKind = iota
	NodeFavorite
	NodeKnown
	NodeDrive
	NodeServer
	NodeShare
	NodeDir
)

// Sub tells whether a node has subfolders, as far as known.
type Sub uint8

const (
	SubUnknown Sub = iota // not probed (yet): the expander is shown
	SubYes
	SubNo
)

// maxRecentServers is the number of visited servers the network group keeps.
const maxRecentServers = 10

// probeWorkers limits the concurrent subfolder probes.
const probeWorkers = 4

// Node is one entry of the folder tree. Nodes belong to the UI goroutine.
type Node struct {
	Label string
	Path  string // location; ThisPC for the This PC group, unused for other groups
	Kind  NodeKind
	Group string // group id, for group nodes
	Index int    // favorites: position in Favorites.Items
	Icon  string // favorites: Favorite.Icon
	Depth int

	Parent   *Node
	Children []*Node
	Expanded bool
	Loaded   bool // Children are known (static groups are always loaded)
	Loading  bool
	Sub      Sub
	Err      string   // last load or probe error (missing favorite)
	Attr     vfs.Attr // listed folders: attributes (for the icon)
	Mod      int64    // listed folders: modification time

	gen uint64 // load generation; older results are dropped
}

// Expandable reports whether the node shows an expander.
func (n *Node) Expandable() bool {
	if n.Loaded {
		return len(n.Children) > 0
	}
	return n.Sub != SubNo
}

// Navigable reports whether a click on the node opens a location.
func (n *Node) Navigable() bool {
	return n.Kind != NodeGroup || n.Group == GroupThisPC
}

// static nodes get their children from the program, not from a listing.
func (n *Node) static() bool {
	return n.Kind == NodeGroup && n.Group != GroupThisPC
}

// Tree is the folder tree: groups (favorites, known folders, This PC,
// network) with lazily loaded subfolders. Like Lister it belongs to the UI
// goroutine; listings and probes run in the background and are applied by
// Update.
type Tree struct {
	Groups   []*Node
	Cursor   int    // position in the visible rows
	ScrollTo int    // row to bring into view, -1 if none; consumed by the UI
	Current  string // location of the active lister; matching rows are marked

	ShowHidden bool
	ShowSystem bool
	Follow     bool

	// RecentServers are the visited servers, most recent first.
	RecentServers []string

	fs          vfs.Provider
	drivesFor   func() []platform.Drive
	invalidate  func()
	favorites   []Favorite
	known       []platform.KnownFolder // the user folders, without the recycle bin
	userFolders []GroupSetting         // their order and visibility (TreeSettings.UserFolders)
	bin         *platform.KnownFolder  // the recycle bin of known, nil if none
	binPlace    string                 // where it is shown (TreeSettings.BinPlace)

	visible    []*Node
	dirty      bool
	cursorNode *Node

	keep        *Node // cursor node to return to when the reveal ends
	reveal      string
	revealing   bool
	revealRetry *Node

	ctx    context.Context
	cancel context.CancelFunc
	probes chan struct{}

	mu    sync.Mutex
	inbox []treeResult
}

type treeItem struct {
	label string
	path  string
	kind  NodeKind
	sub   Sub
	attr  vfs.Attr
	mod   int64
}

type treeResult struct {
	node   *Node
	gen    uint64
	list   bool // a listing (items, err); else a probe (sub, err)
	items  []treeItem
	sub    Sub
	err    error
	errMsg string // describeError of a listing's err, made in the background
}

// NewTree builds the groups of s in their order. known lists the standard
// folders (platform.KnownFolders), shown in the group GroupKnown as
// s.UserFolders says; an entry for RecycleBin is the recycle bin, shown
// where s.RecycleBin says. invalidate is called from any goroutine
// when results are waiting for Update.
func NewTree(p vfs.Provider, invalidate func(), s TreeSettings, known []platform.KnownFolder) *Tree {
	ctx, cancel := context.WithCancel(context.Background())
	t := &Tree{
		ScrollTo:    -1,
		ShowHidden:  s.ShowHidden,
		ShowSystem:  s.SystemShown(),
		Follow:      s.Follow,
		fs:          p,
		drivesFor:   platform.Drives,
		invalidate:  invalidate,
		ctx:         ctx,
		cancel:      cancel,
		probes:      make(chan struct{}, probeWorkers),
		dirty:       true,
		userFolders: s.UserFolders,
		binPlace:    s.BinPlace(),
	}
	t.setKnown(known)
	t.setGroups(s.Groups)
	return t
}

// GroupLabel returns the name of the tree group id as shown.
func GroupLabel(id string) string {
	switch id {
	case GroupFavorites:
		return "Favorites"
	case GroupKnown:
		return "User Folders"
	case GroupThisPC:
		return "This PC"
	case GroupNetwork:
		return "Network"
	}
	return id
}

// newGroup builds the node of group id with its children; folders are
// loaded and probed in the background.
func (t *Tree) newGroup(id string) *Node {
	n := &Node{Label: GroupLabel(id), Kind: NodeGroup, Group: id, Expanded: true, Loaded: true}
	switch id {
	case GroupKnown:
		t.setKnownChildren(n)
	case GroupThisPC:
		n.Path, n.Loaded = ThisPC, false
		t.load(n)
	}
	return n
}

// SetGroups shows the groups of gs in their order (normalized as in
// settings.json). Groups shown before keep their node with its expanded
// and loaded children; a group shown again is built anew (expanded). A
// cursor in a group that goes moves to a row nearby; following the
// lister, the tree reveals its folder again, which may lie in a group
// shown only now. It reports whether the groups changed.
func (t *Tree) SetGroups(gs []GroupSetting) bool {
	if !t.setGroups(gs) {
		return false
	}
	t.refollow()
	return true
}

func (t *Tree) setGroups(gs []GroupSetting) bool {
	var groups []*Node
	var fresh []string
	for _, g := range normalizeGroups(gs) {
		if !g.Show {
			continue
		}
		n := t.Group(g.ID)
		if n == nil {
			n = t.newGroup(g.ID)
			fresh = append(fresh, g.ID)
		}
		groups = append(groups, n)
	}
	if slices.Equal(groups, t.Groups) {
		return false
	}
	t.Groups = groups
	t.dirty = true
	for _, id := range fresh {
		switch id {
		case GroupFavorites:
			t.SetFavorites(t.favorites)
		case GroupNetwork:
			t.rebuildServers()
		}
	}
	return true
}

// refollow reveals the location of the active lister again, following
// it, unless the cursor is there already.
func (t *Tree) refollow() {
	if !t.Follow || t.Current == "" {
		return
	}
	if c := t.CursorNode(); c == nil || !samePath(c.Path, t.Current) {
		t.reveal, t.revealing, t.revealRetry = t.Current, true, nil
		t.advanceReveal()
	}
}

// Close stops all background work.
func (t *Tree) Close() { t.cancel() }

// Group returns the group node with id, or nil if it is hidden.
func (t *Tree) Group(id string) *Node {
	for _, n := range t.Groups {
		if n.Group == id {
			return n
		}
	}
	return nil
}

// SetFavorites rebuilds the favorites group (and the servers of the
// network group). Expanded favorites stay expanded.
func (t *Tree) SetFavorites(items []Favorite) {
	t.dirty = true
	t.favorites = slices.Clone(items)
	if g := t.Group(GroupFavorites); g != nil {
		old := g.Children
		g.Children = nil
		var fresh []*Node
		for i, it := range items {
			var n *Node
			for _, o := range old {
				if o != nil && samePath(o.Path, it.Path) {
					n = o
					break
				}
			}
			if n == nil {
				n = &Node{Path: it.Path, Kind: NodeFavorite, Parent: g, Depth: 1}
				fresh = append(fresh, n)
			}
			n.Label, n.Index, n.Icon = it.Name, i, it.Icon
			if i := slices.Index(old, n); i >= 0 {
				old[i] = nil // used once
			}
			g.Children = append(g.Children, n)
		}
		t.probe(fresh)
	}
	t.rebuildServers()
}

// AddRecentServer records a visited server (`\\server`).
func (t *Tree) AddRecentServer(server string) {
	if i := slices.IndexFunc(t.RecentServers, func(s string) bool { return samePath(s, server) }); i == 0 {
		return
	} else if i > 0 {
		t.RecentServers = slices.Delete(t.RecentServers, i, i+1)
	}
	t.RecentServers = slices.Insert(t.RecentServers, 0, server)
	if len(t.RecentServers) > maxRecentServers {
		t.RecentServers = t.RecentServers[:maxRecentServers]
	}
	t.rebuildServers()
}

// RemoveRecentServer forgets the visited server; false if it is none. A
// server of a favorite stays in the network group.
func (t *Tree) RemoveRecentServer(server string) bool {
	i := slices.IndexFunc(t.RecentServers, func(s string) bool { return samePath(s, server) })
	if i < 0 {
		return false
	}
	t.RecentServers = slices.Delete(t.RecentServers, i, i+1)
	t.rebuildServers()
	return true
}

// ClearRecentServers forgets all visited servers; the servers of
// favorites stay.
func (t *Tree) ClearRecentServers() {
	t.RecentServers = nil
	t.rebuildServers()
}

// IsRecentServer reports whether server is a visited one.
func (t *Tree) IsRecentServer(server string) bool {
	return slices.ContainsFunc(t.RecentServers, func(s string) bool { return samePath(s, server) })
}

// FavoriteServer reports whether a favorite lies on server (`\\server`).
func (t *Tree) FavoriteServer(server string) bool {
	return slices.ContainsFunc(t.favorites, func(f Favorite) bool {
		s, _, ok := vfs.SplitUNC(f.Path)
		return ok && samePath(`\\`+s, server)
	})
}

// SetRecentServers restores the visited servers (session).
func (t *Tree) SetRecentServers(servers []string) {
	t.RecentServers = nil
	for i := len(servers) - 1; i >= 0; i-- {
		if server, share, ok := vfs.SplitUNC(servers[i]); ok && share == "" {
			t.AddRecentServer(`\\` + server)
		}
	}
	t.rebuildServers()
}

// rebuildServers sets the children of the network group: the recent
// servers, then servers of favorites. Server nodes are kept by path.
func (t *Tree) rebuildServers() {
	g := t.Group(GroupNetwork)
	if g == nil {
		return
	}
	servers := slices.Clone(t.RecentServers)
	for _, f := range t.favorites {
		if s, _, ok := vfs.SplitUNC(f.Path); ok {
			s = `\\` + s
			if !slices.ContainsFunc(servers, func(x string) bool { return samePath(x, s) }) {
				servers = append(servers, s)
			}
		}
	}
	old := g.Children
	g.Children = nil
	for _, s := range servers {
		i := slices.IndexFunc(old, func(o *Node) bool { return samePath(o.Path, s) })
		n := &Node{Label: s, Path: s, Kind: NodeServer, Parent: g, Depth: 1, Sub: SubYes}
		if i >= 0 {
			n = old[i]
			n.Label, n.Path = s, s
		}
		g.Children = append(g.Children, n)
	}
	t.dirty = true
}

// RefreshDrives reloads the drives (a drive was added or removed).
func (t *Tree) RefreshDrives() {
	if g := t.Group(GroupThisPC); g != nil {
		t.load(g)
	}
}

// RefreshFailed reloads the nodes that were loaded with an error, and the
// servers and shares loaded with nothing below, for when a drive or
// server was found connected again: they failed while it was off, maybe
// with the access made elsewhere (a lister, Explorer). Following the
// lister, the tree then reveals its folder again, which may lie below them.
func (t *Tree) RefreshFailed() {
	reloaded := false
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			remote := n.Kind == NodeServer || n.Kind == NodeShare
			if n.Kind != NodeGroup && n.Loaded && !n.Loading && (n.Err != "" || remote && len(n.Children) == 0) {
				t.load(n)
				reloaded = true
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
	if reloaded {
		t.refollow()
	}
}

// Len is the number of visible rows.
func (t *Tree) Len() int {
	t.rebuild()
	return len(t.visible)
}

// Node returns the node in row i.
func (t *Tree) Node(i int) *Node {
	t.rebuild()
	return t.visible[i]
}

// CursorNode returns the node under the cursor, or nil.
func (t *Tree) CursorNode() *Node {
	t.rebuild()
	if t.Cursor < 0 || t.Cursor >= len(t.visible) {
		return nil
	}
	return t.visible[t.Cursor]
}

// SetCursor moves the cursor to row i.
func (t *Tree) SetCursor(i int) {
	t.rebuild()
	if len(t.visible) == 0 {
		return
	}
	i = min(max(i, 0), len(t.visible)-1)
	t.Cursor, t.cursorNode = i, t.visible[i]
	t.ScrollTo = i
}

// setCursorNode moves the cursor to n once the rows are rebuilt.
func (t *Tree) setCursorNode(n *Node) {
	t.cursorNode = n
	t.dirty = true
	t.rebuild()
	t.ScrollTo = t.Cursor
}

func (t *Tree) rebuild() {
	if !t.dirty {
		return
	}
	t.dirty = false
	t.visible = t.visible[:0]
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			t.visible = append(t.visible, n)
			if n.Expanded {
				walk(n.Children)
			}
		}
	}
	walk(t.Groups)
	// The cursor stays on its node, or moves to the nearest visible
	// ancestor when it was collapsed away or removed.
	for n := t.cursorNode; n != nil; n = n.Parent {
		if i := slices.Index(t.visible, n); i >= 0 {
			t.Cursor, t.cursorNode = i, n
			return
		}
	}
	t.Cursor = min(max(t.Cursor, 0), max(len(t.visible)-1, 0))
	t.cursorNode = nil
	if len(t.visible) > 0 {
		t.cursorNode = t.visible[t.Cursor]
	}
}

// Expand shows the children of n, loading them if needed. A dynamic node
// that was loaded before is read again, so that it is up to date.
func (t *Tree) Expand(n *Node) {
	if !n.Expandable() {
		return
	}
	n.Expanded = true
	t.dirty = true
	if !n.static() && !n.Loading {
		t.load(n)
	}
}

// Collapse hides the children of n.
func (t *Tree) Collapse(n *Node) {
	n.Expanded = false
	t.dirty = true
}

// Toggle expands or collapses n.
func (t *Tree) Toggle(n *Node) {
	if n.Expanded {
		t.Collapse(n)
	} else {
		t.Expand(n)
	}
}

// Left collapses the cursor node or moves to its parent (← key).
func (t *Tree) Left() {
	n := t.CursorNode()
	switch {
	case n == nil:
	case n.Expanded && n.Expandable():
		t.Collapse(n)
	case n.Parent != nil:
		t.setCursorNode(n.Parent)
	}
}

// Right expands the cursor node or moves to its first child (→ key).
func (t *Tree) Right() {
	n := t.CursorNode()
	switch {
	case n == nil:
	case !n.Expanded:
		t.Expand(n)
	case len(n.Children) > 0:
		t.setCursorNode(n.Children[0])
	}
}

// Reload reads the children of n again (F5).
func (t *Tree) Reload(n *Node) {
	switch {
	case n.static():
		t.probe(n.Children)
	case n.Loaded || n.Loading || n.Expanded:
		t.load(n)
	}
}

// ReloadPath reloads every loaded node showing path, for changes the
// listers' watchers saw.
func (t *Tree) ReloadPath(path string) {
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Kind != NodeGroup && n.Loaded && samePath(n.Path, path) {
				t.load(n)
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
}

// Touched updates the nodes showing one of dirs, the folders a finished job
// changed: loaded ones are listed again, the others probed again for
// subfolders (the expander). Folders not open in any lister have no watcher
// that would notice.
func (t *Tree) Touched(dirs []string) {
	if len(dirs) == 0 {
		return
	}
	keys := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		keys[samePathKey(d)] = true
	}
	var again []*Node
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Kind != NodeGroup && keys[samePathKey(n.Path)] {
				if n.Loaded || n.Loading {
					t.load(n)
				} else {
					again = append(again, n)
				}
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
	t.reprobe(again)
}

// Reveal marks path as the current location and, with Follow, expands the
// tree down to it and moves the cursor there. Folders on the way are loaded
// in the background; Update continues.
func (t *Tree) Reveal(path string) {
	t.Current = path
	if server, _, ok := vfs.SplitUNC(path); ok {
		t.AddRecentServer(`\\` + server)
	}
	if !t.Follow || VirtualKind(path) == KindSearch || VirtualKind(path) == KindOther {
		return // search results are not in the tree: it stays as it is
	}
	// Only the way to the current location stays open. A node the user
	// clicked (favorite, known folder) keeps the cursor and its branch.
	t.keep = nil
	if c := t.cursorNode; c != nil && c.Kind != NodeGroup && samePath(c.Path, path) {
		// The cursor stays on the clicked node, but the folder is also
		// revealed in its place of the tree (This PC, Network).
		t.collapseExcept(c)
		t.keep = c
		t.setCursorNode(c)
		t.reveal, t.revealing, t.revealRetry = path, true, nil
		t.advanceReveal()
		return
	}
	t.collapseExcept(nil)
	t.reveal, t.revealing, t.revealRetry = path, true, nil
	t.advanceReveal()
}

// CollapseAll collapses all folders; groups keep their state and the way
// to the cursor stays open, so the cursor row stays (Rk).
func (t *Tree) CollapseAll() {
	var way *Node // the cursor node itself closes too
	if c := t.cursorNode; c != nil {
		way = c.Parent
	}
	t.collapseExcept(way)
	if c := t.cursorNode; c != nil {
		t.setCursorNode(c) // its row moved up
	} else {
		t.rebuild()
	}
}

// SetFollow switches following the active lister; switched on, the tree
// reveals the current location at once.
func (t *Tree) SetFollow(on bool) {
	if t.Follow == on {
		return
	}
	t.Follow = on
	if on {
		t.Reveal(t.Current)
	}
}

// SetVisibility switches listing folders with the hidden and the system
// attribute: loaded folders are listed again in the background, keeping
// their expanded children; following the lister, the tree reveals its
// folder again, which may lie in a folder shown only now. Probes for
// subfolders do not depend on it.
func (t *Tree) SetVisibility(hidden, system bool) {
	if t.ShowHidden == hidden && t.ShowSystem == system {
		return
	}
	t.ShowHidden, t.ShowSystem = hidden, system
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Kind != NodeGroup && n.Loaded { // groups list no folders
				t.load(n)
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
	t.refollow()
}

// Resort orders the listed folders of all loaded nodes again by
// CompareNames, after the sort language changed. Drives, favorites and
// the other groups keep their order.
func (t *Tree) Resort() {
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if len(n.Children) > 0 && (n.Children[0].Kind == NodeDir || n.Children[0].Kind == NodeShare) {
				slices.SortStableFunc(n.Children, func(a, b *Node) int { return CompareNames(a.Label, b.Label) })
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
	t.dirty = true
}

// collapseExcept collapses all nodes except groups and the ancestors of
// keep. Groups keep the state the user gave them.
func (t *Tree) collapseExcept(keep *Node) {
	open := map[*Node]bool{}
	for n := keep; n != nil; n = n.Parent {
		open[n] = true
	}
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Kind != NodeGroup && n.Expanded && !open[n] {
				n.Expanded = false
				t.dirty = true
			}
			walk(n.Children)
		}
	}
	walk(t.Groups)
}

// revealChain returns the group and the node paths from the group down to
// path.
func revealChain(path string) (group string, chain []string) {
	if path == ThisPC {
		return GroupThisPC, nil
	}
	if IsVirtual(path) {
		return GroupKnown, []string{path}
	}
	for p := path; p != ThisPC; {
		chain = append(chain, p)
		parent, _ := parentOf(p)
		if parent == p {
			break
		}
		p = parent
	}
	slices.Reverse(chain)
	if _, _, ok := vfs.SplitUNC(path); ok {
		return GroupNetwork, chain
	}
	return GroupThisPC, chain
}

func (t *Tree) advanceReveal() {
	group, chain := revealChain(t.reveal)
	switch {
	case t.reveal == RecycleBin:
		group = t.binGroup() // "" if not in the tree
	case IsVirtual(t.reveal):
		group = "" // search results are not in the tree: the cursor stays
	}
	n := t.Group(group)
	if n == nil {
		t.revealing = false
		t.keep = nil
		return
	}
	for _, p := range chain {
		if !n.Loaded || n.Loading { // wait for a (re)load in progress
			if !n.Loading {
				t.load(n)
			}
			n.Expanded = true
			t.dirty = true
			return // continued when the listing arrives
		}
		i := slices.IndexFunc(n.Children, func(c *Node) bool { return samePath(c.Path, p) })
		if i < 0 {
			if t.revealRetry != n && !n.static() {
				// Maybe created after the listing: read once more.
				t.revealRetry = n
				t.load(n)
				return
			}
			break
		}
		n.Expanded = true
		n = n.Children[i]
	}
	t.revealing = false
	if t.keep != nil {
		n, t.keep = t.keep, nil
	}
	t.setCursorNode(n)
}

// load lists the children of n in the background.
func (t *Tree) load(n *Node) {
	if IsVirtual(n.Path) {
		return // no folders below (the recycle bin)
	}
	n.gen++
	n.Loading = true
	gen, path, kind := n.gen, n.Path, n.Kind
	vis := Visibility{Hidden: t.ShowHidden, System: t.ShowSystem}
	p, drivesFor := t.fs, t.drivesFor
	var bin *treeItem // of This PC, after the drives
	if kind == NodeGroup {
		bin = t.binItem(GroupThisPC)
	}
	ctx := t.ctx
	go func() {
		r := treeResult{node: n, gen: gen, list: true}
		switch {
		case kind == NodeGroup: // This PC
			for _, d := range drivesFor() {
				sub := SubNo
				// Expanding connects it, or waits until it answers.
				if d.Ready || d.Disconnected || d.Pending {
					sub = SubYes
				}
				r.items = append(r.items, treeItem{label: d.DisplayName(), path: d.Root, kind: NodeDrive, sub: sub})
			}
			if bin != nil {
				r.items = append(r.items, *bin)
			}
		default:
			child := NodeDir
			if kind == NodeServer {
				child = NodeShare
			}
			sub := SubUnknown
			if isNetworkPath(path) {
				sub = SubYes // probing over the network is too slow
			}
			var fs []Folder
			fs, r.err = ListFolders(ctx, p, path, vis)
			if r.err != nil && !errors.Is(r.err, context.Canceled) {
				r.errMsg = describeError(path, r.err) // reads the disk: here, not in applyList
			}
			for _, f := range fs {
				r.items = append(r.items, treeItem{label: f.Name, path: f.Path, kind: child, sub: sub, attr: f.Attr, mod: f.Mod})
			}
		}
		if ctx.Err() != nil {
			return
		}
		t.post(r)
	}()
}

// probe finds out in the background whether nodes have subfolders. For
// favorites it also notices missing targets.
func (t *Tree) probe(ns []*Node) { t.probeNodes(ns, false) }

// reprobe probes nodes again whose folders may have changed; until the
// answer they keep what was known (no flickering expander).
func (t *Tree) reprobe(ns []*Node) { t.probeNodes(ns, true) }

// isNetworkPath is platform.IsNetworkPath (a variable for tests). It can
// wait for a drive: never call it on the UI goroutine.
var isNetworkPath = platform.IsNetworkPath

// nodeProbe is a node to probe, as it was when asked for.
type nodeProbe struct {
	node *Node
	gen  uint64
	path string
}

func (t *Tree) probeNodes(ns []*Node, again bool) {
	pr, ok := t.fs.(vfs.SubdirProber)
	if !ok {
		return
	}
	byVolume := map[string][]nodeProbe{}
	for _, n := range ns {
		if n.Loaded || (!again && n.Sub != SubUnknown) || IsVirtual(n.Path) {
			continue
		}
		if again {
			n.gen++ // drops an answer still on its way
		}
		v := volumeKey(n.Path)
		byVolume[v] = append(byVolume[v], nodeProbe{n, n.gen, n.Path})
	}
	// The type of a drive is asked once for all its nodes, and before they
	// take a place in t.probes: a drive that hangs holds up only its own.
	ctx := t.ctx
	for _, ps := range byVolume {
		go func() {
			if isNetworkPath(ps[0].path) {
				return // probing over the network is too slow
			}
			for _, p := range ps {
				go t.probeNode(ctx, pr, p)
			}
		}()
	}
}

// probeNode finds out whether the folder of p has subfolders.
func (t *Tree) probeNode(ctx context.Context, pr vfs.SubdirProber, p nodeProbe) {
	select {
	case t.probes <- struct{}{}:
	case <-ctx.Done():
		return
	}
	has, err := pr.HasSubdirs(ctx, p.path)
	<-t.probes
	if ctx.Err() != nil {
		return
	}
	r := treeResult{node: p.node, gen: p.gen, sub: SubNo, err: err}
	if has {
		r.sub = SubYes
	}
	t.post(r)
}

func (t *Tree) post(r treeResult) {
	t.mu.Lock()
	t.inbox = append(t.inbox, r)
	t.mu.Unlock()
	t.invalidate()
}

// Update applies background results. Call once per frame before layout.
func (t *Tree) Update() {
	t.mu.Lock()
	in := t.inbox
	t.inbox = nil
	t.mu.Unlock()
	if len(in) == 0 {
		return
	}
	for _, r := range in {
		if r.gen != r.node.gen {
			continue
		}
		if r.list {
			t.applyList(r)
		} else if !r.node.Loaded {
			r.node.Sub = r.sub
			r.node.Err = ""
			if errors.Is(r.err, fs.ErrNotExist) {
				r.node.Err = "Not found: " + r.node.Path
			}
		}
		t.dirty = true
	}
	if t.revealing {
		t.advanceReveal()
	}
}

func (t *Tree) applyList(r treeResult) {
	n := r.node
	n.Loading = false
	n.Loaded = true
	n.Err = ""
	if r.err != nil && !errors.Is(r.err, context.Canceled) {
		n.Err = r.errMsg
	}
	// By path, not a search per child: folders with tens of thousands of
	// subfolders are reloaded on every change the watcher reports.
	old := make(map[string]*Node, len(n.Children))
	for _, o := range n.Children {
		if k := samePathKey(o.Path); old[k] == nil {
			old[k] = o
		}
	}
	n.Children = make([]*Node, 0, len(r.items))
	var fresh []*Node
	for _, it := range r.items {
		c := old[samePathKey(it.path)]
		if c != nil {
			c.Label = it.label
			c.Attr, c.Mod = it.attr, it.mod
			if !c.Loaded {
				c.Sub = it.sub
			}
		} else {
			c = &Node{Label: it.label, Path: it.path, Kind: it.kind, Parent: n, Depth: n.Depth + 1, Sub: it.sub, Attr: it.attr, Mod: it.mod}
			c.Loaded = IsVirtual(it.path) // the recycle bin: no folders below
			fresh = append(fresh, c)
		}
		n.Children = append(n.Children, c)
	}
	if len(n.Children) == 0 {
		n.Sub = SubNo
		n.Expanded = false
	} else {
		n.Sub = SubYes
	}
	t.probe(fresh)
}

// CollapsedGroups returns the ids of the groups the user collapsed.
func (t *Tree) CollapsedGroups() []string {
	var ids []string
	for _, g := range t.Groups {
		if !g.Expanded {
			ids = append(ids, g.Group)
		}
	}
	return ids
}

// SetCollapsedGroups collapses the groups with the given ids and expands
// the others (restoring a session).
func (t *Tree) SetCollapsedGroups(ids []string) {
	for _, g := range t.Groups {
		g.Expanded = !slices.Contains(ids, g.Group)
	}
	t.dirty = true
}

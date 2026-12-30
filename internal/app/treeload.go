package app

import (
	"context"
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// treeList is a running listing of a node.
type treeList struct {
	path   string
	cancel context.CancelFunc
}

// noFolders reports whether nothing is listed below n: a virtual location
// (the recycle bin), or This PC as a favorite, which only leads there; its
// drives are in the group This PC.
func (n *Node) noFolders() bool {
	return IsVirtual(n.Path) || n.Kind == NodeFavorite && n.Path == ThisPC
}

// load lists the children of n in the background. One listing of a place
// runs at a time: a drive that does not answer cannot be interrupted, so
// each further one would hang as well. The running one ends as soon as it
// can, and Update lists again.
func (t *Tree) load(n *Node) {
	if n.noFolders() {
		return
	}
	n.gen++
	n.Loading = true
	if l := n.listing; l != nil {
		l.cancel()
		if l.path == n.Path {
			return
		}
	}
	t.startLoad(n)
}

// startLoad starts the listing of n for its current generation.
func (t *Tree) startLoad(n *Node) {
	gen, path, kind := n.gen, n.Path, n.Kind
	vis := Visibility{Hidden: t.ShowHidden, System: t.ShowSystem}
	p, drivesFor := t.fs, t.drivesFor
	var bin *treeItem // of This PC, after the drives
	if kind == NodeGroup {
		bin = t.binItem(GroupThisPC)
	}
	ctx, cancel := context.WithCancel(t.ctx)
	run := &treeList{path: path, cancel: cancel}
	n.listing = run
	go func() {
		defer cancel()
		r := treeResult{node: n, gen: gen, list: true, from: run}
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
			if r.err != nil && ctx.Err() == nil {
				r.errMsg = describeError(path, r.err).Error() // reads the disk: here, not in applyList
			}
			for _, f := range fs {
				r.items = append(r.items, treeItem{label: f.Name, path: f.Path, kind: child, sub: sub, attr: f.Attr, mod: f.Mod})
			}
		}
		if t.ctx.Err() != nil {
			return
		}
		t.post(r) // also if cancelled: Update waits for its end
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

// treeProbe is a node to probe, as it was when asked for.
type treeProbe struct {
	node *Node
	gen  uint64
	path string
}

// probeNodes probes ns, those that know their answer only with again. A
// place is probed once at a time, as load lists it: Update probes again when
// a probe ends that was overtaken.
func (t *Tree) probeNodes(ns []*Node, again bool) {
	pr, ok := t.fs.(vfs.SubdirProber)
	if !ok {
		return
	}
	byVolume := map[string][]*treeProbe{}
	for _, n := range ns {
		if n.Loaded || (!again && n.Sub != SubUnknown) || n.noFolders() {
			continue
		}
		if again {
			n.gen++ // drops an answer still on its way
		}
		if n.probing != nil && n.probing.path == n.Path {
			continue
		}
		n.probing = &treeProbe{n, n.gen, n.Path}
		v := winpath.VolumeKey(n.Path)
		byVolume[v] = append(byVolume[v], n.probing)
	}
	// The type of a drive is asked once for all its nodes. A drive that
	// hangs holds up only its own, there and in its places.
	ctx := t.ctx
	for v, ps := range byVolume {
		places := t.probes[v]
		if places == nil {
			places = make(chan struct{}, probeWorkers)
			t.probes[v] = places
		}
		go func() {
			if isNetworkPath(ps[0].path) { // probing over the network is too slow
				rs := make([]treeResult, len(ps))
				for i, p := range ps {
					rs[i] = treeResult{node: p.node, gen: p.gen, probe: p, skip: true}
				}
				t.post(rs...)
				return
			}
			for _, p := range ps {
				go t.probeNode(ctx, pr, p, places)
			}
		}()
	}
}

// probeNode finds out whether the folder of p has subfolders, once it has
// one of places.
func (t *Tree) probeNode(ctx context.Context, pr vfs.SubdirProber, p *treeProbe, places chan struct{}) {
	select {
	case places <- struct{}{}:
	case <-ctx.Done():
		return
	}
	has, err := pr.HasSubdirs(ctx, p.path)
	<-places
	if ctx.Err() != nil {
		return
	}
	r := treeResult{node: p.node, gen: p.gen, probe: p, sub: SubNo, err: err}
	if has {
		r.sub = SubYes
	}
	t.post(r)
}

func (t *Tree) post(rs ...treeResult) {
	t.mu.Lock()
	t.inbox = append(t.inbox, rs...)
	t.mu.Unlock()
	t.invalidate()
}

// ended notes that the listing or probe of r is over and starts it again if
// it was overtaken.
func (t *Tree) ended(r treeResult) {
	n := r.node
	switch {
	case r.from != nil && n.listing == r.from:
		n.listing = nil
		if n.Loading && r.gen != n.gen {
			t.startLoad(n)
		}
	case r.probe != nil && n.probing == r.probe:
		n.probing = nil
		if !n.Loading && r.gen != n.gen {
			t.reprobe([]*Node{n})
		}
	}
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
		stale := r.gen != r.node.gen
		t.ended(r)
		if stale || r.skip {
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

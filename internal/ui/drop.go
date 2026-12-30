package ui

import (
	"errors"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// dropZone is a place files can be dropped on, in window pixels.
type dropZone struct {
	r   image.Rectangle
	dir string
	l   *app.Lister // the lister showing dir, if any (gets the selection)
	via string      // the shortcut the zone lies on, if dir is its target
	// accept, if set, takes the dropped paths instead of a copy, move or
	// link into dir (the icon panel, the toolbars); called on the UI
	// goroutine with the point of the drop.
	accept func(paths []string, pt image.Point)
	label  string // the drag image's text over an accept zone
	single bool   // an accept zone that takes one path only
	// altHint, if set, makes an accept zone take a drop with Alt held only
	// (the toolbars: nothing lands there by chance); without Alt the drag
	// image shows it.
	altHint string
	// program, if set, is the program the zone starts (dropprogram.go): a
	// plain drop starts it with the paths; Ctrl or Shift drop into dir ("":
	// nowhere, in a search). On a shortcut to a program via is the shortcut.
	program *dropProgram
}

// takes reports whether the accept zone z takes paths dropped with keys k;
// if not, hint is for the drag image (may be empty).
func (z dropZone) takes(paths []string, k dnd.Keys) (hint string, ok bool) {
	switch {
	case len(paths) == 0 || z.single && len(paths) > 1:
		return "", false
	case z.altHint != "" && k&dnd.Alt == 0:
		return z.altHint, false
	}
	return "", true
}

// dropMap lists the drop zones of the last frame; later zones lie on top
// of earlier ones.
type dropMap struct{ zones []dropZone }

// at returns the topmost zone at p.
func (m *dropMap) at(p image.Point) (dropZone, bool) {
	if m == nil {
		return dropZone{}, false
	}
	for i := len(m.zones) - 1; i >= 0; i-- {
		if p.In(m.zones[i].r) {
			return m.zones[i], true
		}
	}
	return dropZone{}, false
}

// dropState connects the window to drag & drop.
type dropState struct {
	zones atomic.Pointer[dropMap] // published each frame, read by the target
	hover image.Rectangle         // zone under a drag (UI goroutine)
	// drag starts dragging paths out of the window; allowed are the effects
	// targets may choose, right tells the right button. nil without a
	// native window (tests set their own).
	drag func(paths []string, allowed dnd.Effect, right bool)
	// dragOwn drags paths with the left button so that only this window
	// may take them (items of the recycle bin); nil like drag.
	dragOwn func(paths []string, allowed dnd.Effect)
	// bin is the drag of recycle bin items running, nil if none: dropped
	// here, they are restored (drop thread and UI goroutine).
	bin atomic.Pointer[binDrag]
}

// binDrag are recycle bin items being dragged: their $R paths and what
// restoring them moves (restoreInto with the names alone).
type binDrag struct {
	paths []string
	items []job.Item
}

// is reports whether a drag of paths is this one.
func (b *binDrag) is(paths []string) bool {
	if b == nil || len(paths) != len(b.paths) {
		return false
	}
	for _, p := range paths {
		if !slices.ContainsFunc(b.paths, func(q string) bool { return app.SamePath(p, q) }) {
			return false
		}
	}
	return true
}

// restoreZone reports whether dropping bin items on zone z restores them
// there: into a folder, not onto an accept zone. Pseudo places such as the
// bin itself get no zones (buildDropMap); restoreTo refuses them anyway.
func restoreZone(z dropZone) bool {
	return z.accept == nil && z.dir != ""
}

// dragBin drags the selected entries of the recycle bin shown by l (row i
// selected alone first if it is not): dropped on a folder of this window
// they are restored there, elsewhere the drag does nothing.
func (u *Window) dragBin(l *app.Lister, i int, right bool) {
	if right || u.drop.dragOwn == nil {
		return // no menu to restore from
	}
	if !l.IsSelected(i) {
		l.Click(i, false, false)
	}
	var paths []string
	for _, n := range l.SelectedNames() {
		paths = append(paths, l.Join(n))
	}
	items := restoreInto(l, paths, "")
	if len(items) == 0 {
		return
	}
	paths = paths[:0]
	for _, it := range items {
		paths = append(paths, it.Src)
	}
	u.drop.bin.Store(&binDrag{paths: paths, items: items})
	u.drop.dragOwn(paths, dnd.Move)
}

// dragPath drags one folder out of the window (tree node, path bar
// segment), with the effects dragEffects allows.
func (u *Window) dragPath(path string, right bool) {
	e := dragEffects(path)
	if e == dnd.None || u.drop.drag == nil {
		return
	}
	u.drop.drag([]string{path}, e, right)
}

// dragEffects is what a drag of path may do: a drive, server or share
// (a root) only links, as in Explorer; This PC and virtual locations (the
// recycle bin) are not draggable.
func dragEffects(path string) dnd.Effect {
	switch {
	case app.IsPseudo(path):
		return dnd.None
	case isRoot(path):
		return dnd.Link
	}
	return dnd.Copy | dnd.Move | dnd.Link
}

// isRoot reports whether path is a drive (C:, C:\), a server (\\srv) or a
// share (\\srv\share).
func isRoot(path string) bool {
	if rest, ok := strings.CutPrefix(path, `\\`); ok {
		n := 0
		for _, s := range strings.Split(rest, `\`) {
			if s != "" {
				n++
			}
		}
		return n <= 2
	}
	v := filepath.VolumeName(path)
	return v != "" && strings.TrimRight(path[len(v):], `\/`) == ""
}

// dragRow drags row i of lister l and the other selected entries: an
// unselected row is selected alone first, as in Explorer. A busy row
// (app.Lister.Busy) does not drag.
func (u *Window) dragRow(l *app.Lister, i int, right bool) {
	if i < 0 || i >= l.Len() || l.Busy(i) {
		return
	}
	if l.Path == app.RecycleBin {
		u.dragBin(l, i, right)
		return
	}
	if app.IsPseudo(l.Path) && !app.IsSearch(l.Path) { // hits are real files
		return
	}
	if !l.IsSelected(i) {
		l.Click(i, false, false)
	}
	paths := targets(l)
	if len(paths) == 0 || u.drop.drag == nil {
		return
	}
	u.drop.drag(paths, dnd.Copy|dnd.Move|dnd.Link, right)
}

// buildDropMap records the drop zones of this frame: the lists of the
// visible panes with their folder rows (during a drag also the shortcuts to
// folders), the path bars, the tabs and the tree.
func (u *Window) buildDropMap(gtx layout.Context) {
	m := &dropMap{}
	add := func(r image.Rectangle, dir string, l *app.Lister) {
		if app.IsPseudo(dir) || r.Empty() {
			return
		}
		m.zones = append(m.zones, dropZone{r: r, dir: dir, l: l})
	}
	if u.treeVisible() {
		w := u.tree.split.BarPos()
		area := image.Rect(0, u.treeRowsTop(), w, gtx.Constraints.Max.Y-u.barBottom)
		tm := u.tree.model
		first, n := u.tree.view.VisibleRows()
		rowH := gtx.Dp(u.th.RowHeight)
		for i := first; i < first+n && i < tm.Len(); i++ {
			nd := tm.Node(i)
			top, ok := u.treeRowTop(i)
			if !ok || !nd.Navigable() {
				continue
			}
			add(image.Rect(0, top, w, top+rowH).Intersect(area), nd.Path, u.listerAt(nd.Path))
		}
	}
	for i := range u.ws.Panes {
		if !u.ws.Visible(i) || u.panelShown() { // a panel hides the panes
			continue
		}
		p := u.pane(i)
		org := u.paneOrigin[i]
		tabs := p.pv.tabsRect.Add(org)
		addTabs := func() {
			for k, l := range u.ws.Panes[i].Tabs {
				if !u.tabAsking(l) { // a tab with a question takes nothing (U3b)
					add(p.pv.tabs.TabRect(k).Add(tabs.Min).Intersect(tabs), l.Path, l)
				}
			}
		}
		if u.tabAsking(p.l) {
			addTabs() // the question covers the list and the path bar
			continue
		}
		list := p.pv.listRect.Add(org)
		add(list, p.l.Path, p.l)
		if !app.IsPseudo(p.l.Path) || app.IsSearch(p.l.Path) { // folder hits are real folders
			first, n := p.tv.list.VisibleRows()
			for k := first; k < first+n && k < p.l.Len(); k++ {
				e := p.l.Entry(k)
				dir, via := "", ""
				var prog *dropProgram
				switch {
				case p.l.Busy(k): // in use by a job: the list itself
				case e.IsDir():
					dir = p.l.Join(e.Name)
				case app.IsProgram(e.Name):
					prog = programAt(p.l.Join(e.Name))
				case u.hover.active && isShortcut(e.Name):
					// A shortcut to a folder: that folder; to a program: that
					// program; once it is known.
					via = p.l.Join(e.Name)
					to, _ := u.links.resolve(via, u.post)
					if dir = to.Dir; to.Program != nil {
						prog = programOfLink(via, *to.Program)
					}
				}
				if dir == "" && prog == nil {
					continue // a file: its folder, the list itself
				}
				ir, ok := p.tv.list.ItemRect(k, u.th, gtx)
				if !ok {
					continue
				}
				if p.tv.list.Mode == widget.ModeDetails && !p.tv.list.NameOnly {
					ir.Max.X = list.Dx() // the whole row (NameOnly: icon and name)
				}
				r := ir.Add(list.Min).Intersect(list)
				if prog != nil {
					if !r.Empty() {
						z := programZone(r, prog, p.l)
						z.via = via
						m.zones = append(m.zones, z)
					}
					continue
				}
				n := len(m.zones)
				add(r, dir, u.listerAt(dir))
				if len(m.zones) > n {
					m.zones[n].via = via
				}
			}
		}
		crumb := p.pv.crumbRect.Add(org)
		for _, s := range p.tv.crumb.Segments() {
			if server, share, ok := vfs.SplitUNC(s.Path); ok && (server == "" || share == "") {
				continue // a server alone is no folder
			}
			add(s.Rect.Add(crumb.Min).Intersect(crumb), s.Path, u.listerAt(s.Path))
		}
		addTabs()
	}
	if p := &u.iconPanel; p.show && p.drawn && !p.size.Eq(image.Point{}) {
		// Last: on top of the tree and panes (or the panel "Toolbars") it
		// lies beside. A panel hidden by another panel has no zone.
		m.zones = append(m.zones, dropZone{
			r:      image.Rectangle{Min: p.origin, Max: p.origin.Add(p.size)},
			accept: func(paths []string, _ image.Point) { u.useIconPath(paths[0]) },
			label:  i18n.T("Use icons"),
		})
	}
	u.toolbarDropZones(m)
	u.drop.zones.Store(m)
}

// listerAt returns the visible lister showing dir, or nil.
func (u *Window) listerAt(dir string) *app.Lister {
	for i, p := range u.ws.Panes {
		if l := p.Lister(); u.ws.Visible(i) && app.SamePath(l.Path, dir) {
			return l
		}
	}
	return nil
}

// layoutDropHover frames the zone under a drag.
func (u *Window) layoutDropHover(gtx layout.Context) {
	r := u.drop.hover
	if r.Empty() {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	theme.Frame(gtx, u.th.Accent, r.Size(), gtx.Dp(2))
}

// dropEffect is what dropping paths into dir does: as in Explorer, a move
// on the same volume and a copy to another one; Shift moves, Ctrl copies,
// Ctrl+Shift or Alt links. A folder into itself does nothing. Into their own
// folder (see inOwnFolder) only a copy (Ctrl, named "a - Copy.txt") or a
// shortcut makes sense; a plain or Shift drop does nothing.
func dropEffect(paths []string, k dnd.Keys, dir string, sameVolume func(a, b string) bool) dnd.Effect {
	if len(paths) == 0 || app.IsPseudo(dir) {
		return dnd.None
	}
	own := inOwnFolder(paths, dir)
	for _, p := range paths {
		if job.Within(dir, p) {
			return dnd.None
		}
	}
	switch {
	case k&dnd.Alt != 0, k&(dnd.Ctrl|dnd.Shift) == dnd.Ctrl|dnd.Shift:
		return dnd.Link
	case own:
		// A right drag shows the menu (Copy here, Create links here).
		if k&dnd.Right != 0 || k&dnd.Ctrl != 0 && k&dnd.Shift == 0 {
			return dnd.Copy
		}
		return dnd.None
	case k&dnd.Shift != 0:
		return dnd.Move
	case k&dnd.Ctrl != 0:
		return dnd.Copy
	case sameVolume(paths[0], dir):
		return dnd.Move
	}
	return dnd.Copy
}

// onItself reports whether the zone lies on a shortcut that is dragged
// itself: dropping it there does nothing, as with a folder onto itself.
func (z dropZone) onItself(paths []string) bool {
	if z.via == "" {
		return false
	}
	for _, p := range paths {
		if app.SamePath(p, z.via) {
			return true
		}
	}
	return false
}

// inOwnFolder reports whether any of paths already lies directly in dir.
func inOwnFolder(paths []string, dir string) bool {
	for _, p := range paths {
		if app.SamePath(filepath.Dir(p), dir) {
			return true
		}
	}
	return false
}

// dropTarget receives drags over the window. Its methods run on the drop
// thread (see dnd.Target): they read the published zones and post
// everything else. They never wait for the file system: while they run,
// the drag of the source stands still (a share that is offline would hold
// it until its timeout); see lookups.
type dropTarget struct {
	u     *Window
	vol   func(path string) (platform.Volume, error)
	final func(path string) (string, error)
	isDir func(path string) (bool, error)
	isNet func(path string) bool
	own   func() bool // whether the drag is our own

	vols   lookups // volume ID per path
	finals lookups // resolved target folder per folder
	dirs   lookups // "dir" or "file" per path (links of a right drag)

	// Drop thread only.
	hover      image.Rectangle // last posted hover zone
	over       image.Point     // last posted pointer
	overActive bool
	overAlt    bool
}

func newDropTarget(u *Window) *dropTarget {
	return &dropTarget{u: u, vol: platform.VolumeOf, final: platform.FinalPath, isDir: lstatDir, isNet: platform.IsNetworkPath, own: dnd.Dragging}
}

// volume returns the volume ID of p; ok is false while it is not known.
func (t *dropTarget) volume(p string) (id string, ok bool) {
	id, ok, err := t.vols.get(p, func() (string, error) {
		v, err := t.vol(p)
		return v.ID, err
	})
	if ok && err != nil {
		id = "?" + p // unknown: never the same as another
	}
	return id, ok
}

// sameVolume reports whether a and b lie on one volume. While a volume is
// not known (a share that does not answer), their drive or share decides.
func (t *dropTarget) sameVolume(a, b string) bool {
	va, oka := t.volume(a)
	vb, okb := t.volume(b)
	if !oka || !okb {
		return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
	}
	return va == vb
}

// intoItself reports whether target folder dir leads through a junction
// or link into one of paths. Only dir is resolved (once per drag); the job
// checks the sources too (Ri), also when dir is not resolved in time.
func (t *dropTarget) intoItself(paths []string, dir string) bool {
	f, ok, err := t.finals.get(dir, func() (string, error) { return t.final(dir) })
	if !ok || err != nil || f == "" || strings.EqualFold(f, dir) {
		return false // the plain check in dropEffect covers it
	}
	for _, p := range paths {
		if job.Within(f, p) {
			return true
		}
	}
	return false
}

func (t *dropTarget) setHover(r image.Rectangle) {
	if r == t.hover {
		return
	}
	t.hover = r
	t.u.post(func() { t.u.drop.hover = r })
}

// setOver posts the pointer of the drag (or its end) and whether Alt is
// held to the window.
func (t *dropTarget) setOver(pt image.Point, active, alt bool) {
	if t.over == pt && t.overActive == active && t.overAlt == alt {
		return
	}
	t.over, t.overActive, t.overAlt = pt, active, alt
	t.u.post(func() {
		t.u.hover.alt = alt
		t.u.setDragOver(pt, active)
	})
}

// Over implements dnd.Target.
func (t *dropTarget) Over(paths []string, k dnd.Keys, pt image.Point) (dnd.Effect, dnd.Label) {
	t.setOver(pt, true, k&dnd.Alt != 0)
	z, ok := t.u.drop.zones.Load().at(pt)
	if !ok {
		t.setHover(image.Rectangle{})
		return dnd.None, dnd.Label{}
	}
	if t.u.drop.bin.Load().is(paths) { // restores, whatever the keys
		if !restoreZone(z) {
			t.setHover(image.Rectangle{})
			return dnd.None, dnd.Label{}
		}
		t.setHover(z.r)
		return dnd.Move, dnd.Label{Name: folderName(z.dir)}
	}
	if z.accept != nil {
		if hint, ok := z.takes(paths, k); !ok {
			t.setHover(image.Rectangle{})
			return dnd.None, dnd.Label{Text: hint}
		}
		t.setHover(z.r)
		return dnd.Link, dnd.Label{Text: z.label} // nothing is copied or moved
	}
	if z.opens(k) {
		e, label := z.programEffect(paths)
		if e == dnd.None {
			t.setHover(image.Rectangle{})
		} else {
			t.setHover(z.r)
		}
		return e, label
	}
	// A program in a search has no dir: Ctrl and Shift go nowhere.
	e := dropEffect(paths, k, z.dir, t.sameVolume)
	if z.onItself(paths) || e != dnd.None && t.intoItself(paths, z.dir) {
		e = dnd.None
	}
	if e == dnd.None {
		t.setHover(image.Rectangle{})
	} else {
		t.setHover(z.r)
	}
	return e, dnd.Label{Name: folderName(z.dir)}
}

// folderName is how a drop description names dir: its last element, or
// the drive or share of a root.
func folderName(dir string) string {
	if n := filepath.Base(dir); n != "" && n != "." && !strings.ContainsAny(n, `\/`) {
		return n
	}
	return strings.TrimRight(dir, `\/`)
}

// Leave implements dnd.Target.
func (t *dropTarget) Leave() {
	t.setOver(image.Point{}, false, false)
	t.vols.reset()
	t.finals.reset()
	t.setHover(image.Rectangle{})
}

// Drop implements dnd.Target.
func (t *dropTarget) Drop(paths []string, k dnd.Keys, pt image.Point, e, allowed dnd.Effect) {
	t.setOver(image.Point{}, false, false)
	z, ok := t.u.drop.zones.Load().at(pt)
	if !ok || z.onItself(paths) {
		return
	}
	u := t.u
	if b := u.drop.bin.Load(); b.is(paths) {
		if restoreZone(z) {
			items := slices.Clone(b.items)
			for i := range items {
				items[i].Dst = filepath.Join(z.dir, items[i].Dst)
			}
			u.post(func() { u.restoreTo(items, z.dir, z.l) })
		}
		return
	}
	if z.accept != nil { // also with the right button: there is no choice to make
		if _, ok := z.takes(paths, k); !ok {
			return
		}
		u.post(func() { z.accept(paths, pt) })
		return
	}
	if z.program != nil && k&dnd.Right == 0 {
		switch {
		case z.opens(k):
			if !z.onProgram(paths) { // files from an archiver: it says why not
				u.post(func() { u.dropOnProgram(z, paths) })
			}
			return
		case z.dir == "":
			return // Ctrl or Shift on a program in a search
		}
	}
	// Still within the drop: the source may delete its files right after.
	// Not for a link (it points at the originals; the menu of a right drag
	// may still make it a copy or move), not into the own folder (a copy
	// there must see that it is one, a move there does nothing), not from
	// our own drag: DuxNav deletes nothing after a drop.
	d := dropped{paths: paths, orig: paths}
	if (e != dnd.Link || k&dnd.Right != 0) && !inOwnFolder(paths, z.dir) && !t.own() {
		d = stageDrop(paths)
	}
	if d.err != nil {
		// The originals may be gone in a moment: a job would only report
		// them missing.
		u.post(func() {
			u.tabError(z.l, i18n.T("Cannot drop"),
				i18n.T("The dropped items could not be secured before their source removes them. Nothing was copied or moved.")+"\n\n"+i18n.ErrText(d.err))
		})
		return
	}
	if k&dnd.Right != 0 {
		if z.opens(k) {
			e = dnd.None // "Open with" is the default, not "Create links here"
		}
		d.links = t.links(paths, z.dir, d.staged != "")
		u.post(func() { u.dropMenu(z, d, e, allowed, pt) })
		return
	}
	u.post(func() { u.dropFiles(z, d, e) })
}

// dropped are the paths of a drop. A copy or move from an archiver
// (stage.Volatile) is staged: paths then lie in the staging folder staged,
// orig are the source's own, places where those lay then and marks what they
// were (stage.Marks). err is why staging failed; such a drop does nothing but
// say so.
type dropped struct {
	paths, orig, places []string

	marks  []stage.Marks
	staged string
	err    error
	// links: which links the menu of a right drag offers besides shortcuts
	// (filled on the drop thread).
	links dropLinks
}

// stageFiles is stage.Stage; tests replace it.
var stageFiles = stage.Stage

// stageDrop stages paths if they are volatile. On an error it keeps no
// fallback to the originals: an archiver removes them right after the drop,
// and a job would only report them missing. Only sources the user may not
// read stay as they are: an archiver could hardly have unpacked them, and
// the job offers to go on as administrator.
func stageDrop(paths []string) dropped {
	d := dropped{paths: paths, orig: paths}
	if !stage.Volatile(paths) {
		return d
	}
	d.places = elevate.Places(paths) // before: what is staged comes from there
	staged, marks, dir, err := stageFiles(paths)
	if errors.Is(err, stage.ErrSourceDenied) {
		dlog.Printf("drop: not staged, the job takes the originals: %v", err)
		return d
	}
	if err != nil {
		dlog.Errorf("drop: %v", err)
		d.err = err
		return d
	}
	d.paths, d.marks, d.staged = staged, marks, dir
	return d
}

// discard removes the staging folder of a drop no job took.
func (d dropped) discard() {
	if d.staged != "" {
		go stage.Remove(d.staged)
	}
}

// dropFiles copies, moves or links the dropped paths into the zone z.
func (u *Window) dropFiles(z dropZone, d dropped, e dnd.Effect) {
	f := jobFollow{l: z.l, dir: z.dir}
	switch e {
	case dnd.Copy:
		u.addJob(job.Spec{Kind: job.Copy, Sources: d.paths, Dest: z.dir, Staged: d.staged}, f)
		return
	case dnd.Move:
		// The job moves the staged entries, then removes the originals it
		// moved completely.
		s := job.Spec{Kind: job.Move, Sources: d.paths, Dest: z.dir, Staged: d.staged}
		if d.staged != "" {
			s.Origins, s.OriginMarks = d.places, d.marks
		}
		u.addJob(s, f)
		return
	case dnd.Link:
		// Shortcuts point at the originals.
		u.addJob(job.Spec{Kind: job.Link, Sources: d.orig, Dest: z.dir}, f)
	}
	d.discard()
}

// dropMenu asks what to do with paths dropped with the right mouse button;
// def is what a left drop would have done, allowed what the source allows
// (we run the job ourselves: a drive must not be copied). On a program
// "Open with" comes first, the default if def is None; the other items go
// into the folder of the zone and are missing without one (a search).
func (u *Window) dropMenu(z dropZone, d dropped, def, allowed dnd.Effect, pos image.Point) {
	paths := d.orig
	taken := false
	var b menuBuilder
	if z.program != nil && !z.onProgram(paths) {
		b.add(widget.MenuItem{Label: i18n.Tf("Open with %s", z.program.name), Default: def == dnd.None}, func(layout.Context) {
			u.dropOnProgram(z, paths) // the originals: a program does not take staged files
		})
		if z.dir != "" {
			b.sep()
		}
	}
	for _, it := range []struct {
		label i18n.Msg
		e     dnd.Effect
	}{{"Copy here", dnd.Copy}, {"Move here", dnd.Move}} {
		if z.dir == "" || it.e&allowed == 0 || it.e == dnd.Move && inOwnFolder(paths, z.dir) {
			continue // moving into the own folder changes nothing
		}
		b.add(widget.MenuItem{Label: i18n.T(it.label), Default: it.e == def}, func(layout.Context) {
			taken = true
			u.dropFiles(z, d, it.e)
		})
	}
	if z.dir != "" && allowed&dnd.Link != 0 {
		b.subItem(widget.MenuItem{Label: i18n.T("Create links here"), Default: def == dnd.Link}, func(sb *menuBuilder) {
			sb.add(widget.MenuItem{Label: i18n.T("Shortcuts"), Default: def == dnd.Link}, func(layout.Context) {
				taken = true
				u.dropFiles(z, d, dnd.Link)
			})
			for _, it := range []struct {
				label i18n.Msg
				on    bool
				typ   job.LinkType
			}{{"Hard links", d.links.hard, job.LinkHard}, {"Symbolic links", d.links.symbolic, job.LinkSymbolic}, {"Junctions", d.links.junction, job.LinkJunction}} {
				if !it.on {
					continue
				}
				sb.add(widget.MenuItem{Label: i18n.T(it.label)}, func(layout.Context) {
					taken = true
					u.addJob(job.Spec{Kind: job.Link, LinkType: it.typ, Sources: d.orig, Dest: z.dir}, jobFollow{l: z.l, dir: z.dir})
					d.discard()
				})
			}
		})
	}
	b.sep()
	b.add(widget.MenuItem{Label: i18n.T("Cancel"), Icon: uiicons.MenuRemove}, func(layout.Context) {})
	u.openMenu(&b, pos)
	u.menuClosed = func() {
		if !taken {
			d.discard()
		}
	}
}

// allOnVolume reports whether all paths lie on the volume of dir.
func allOnVolume(paths []string, dir string, same func(a, b string) bool) bool {
	for _, p := range paths {
		if !same(p, dir) {
			return false
		}
	}
	return len(paths) > 0
}

// lstatDir reports whether path is a folder (not following a link, as the
// job does).
func lstatDir(path string) (bool, error) {
	fi, err := winpath.Lstat(path)
	return err == nil && fi.IsDir(), err
}

// dropLinks are the links a right drag offers besides shortcuts.
type dropLinks struct{ hard, symbolic, junction bool }

// links tells which links to paths the menu of a right drag into dir
// offers: none for staged copies (the originals go away). Hard links need
// a file on the volume of dir, junctions a local folder.
func (t *dropTarget) links(paths []string, dir string, staged bool) dropLinks {
	if dir == "" || staged || len(paths) == 0 {
		return dropLinks{}
	}
	file, folder := t.kinds(paths)
	return dropLinks{
		hard:     file && allOnVolume(paths, dir, t.sameVolume),
		symbolic: true,
		junction: folder && !slices.ContainsFunc(paths, t.isNet),
	}
}

// kinds reports whether one of paths may be a file and whether one may be
// a folder: a path not answered in time may be either.
func (t *dropTarget) kinds(paths []string) (file, folder bool) {
	for _, p := range paths {
		v, ok, err := t.dirs.get(p, func() (string, error) {
			d, err := t.isDir(p)
			if d {
				return "dir", err
			}
			return "file", err
		})
		if !ok || err != nil {
			return true, true
		}
		file = file || v == "file"
		folder = folder || v == "dir"
	}
	return file, folder
}

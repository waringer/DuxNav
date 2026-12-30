package ui

import (
	"errors"
	"fmt"
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/thumbs"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The viewer panel (M10c1) shows the file at the cursor of the active
// lister: pictures fitted into the panel, text (viewer_text.go), else a note. Where it is shown
// is the setting viewer.position; Set VIEWER (F3) opens and closes it.

// Delays of the viewer, variables for the tests.
var (
	// viewerDelay is how long the cursor must stay on a file before it is
	// loaded: scrolling fast does not decode every picture.
	viewerDelay = 150 * time.Millisecond
	// viewerResizeDelay is how long the panel must keep its size before the
	// picture is made again in it (sharp); until then the GPU scales it.
	viewerResizeDelay = 200 * time.Millisecond
	// viewerLoadingDelay is when "Loading…" shows over the last picture.
	viewerLoadingDelay = 300 * time.Millisecond
	// viewerDecode decodes a picture for the viewer (on a goroutine).
	viewerDecode = func(f viewerFile, w, h int) (*image.RGBA, image.Point, error) {
		if f.src == nil {
			return thumbs.Fit(f.path, w, h)
		}
		r, err := vfs.OpenRange(f.src, f.path)
		if err != nil {
			return nil, image.Point{}, err
		}
		return thumbs.FitReader(f.path, r, r.Size(), w, h)
	}
	// viewerVolume is the volume of a file: each is read from on its own.
	viewerVolume = winpath.VolumeKey
)

// viewerFile is a file for the viewer: read through src if set (a folder
// opened as admin), else directly.
type viewerFile struct {
	path string
	src  vfs.RangeReader
}

// viewerSource is what the viewer reads the files of l through; nil:
// directly. It does not touch the disk.
func viewerSource(l *app.Lister) vfs.RangeReader {
	if !l.AsAdmin() {
		return nil
	}
	r, _ := l.Provider().(vfs.RangeReader)
	return r
}

// Sizes of the viewer panel in dp.
const (
	viewerMinSize     unit.Dp = 160
	viewerDefaultSide unit.Dp = 360 // width at the left or right
	viewerDefaultLow  unit.Dp = 260 // height below the panes
)

// viewerKey is what the viewer shows: a version of a file in a box of
// pixels.
type viewerKey struct {
	path      string
	size, mod int64
	box       image.Point // of a picture
	limit     int         // bytes read of a text
	mode      string      // viewer mode asked for (viewerModeAuto…)
	hex       bool        // shown as hex: nothing read up front
}

// sameFile reports whether k and o are the same version of the same file.
func (k viewerKey) sameFile(o viewerKey) bool {
	return k.path == o.path && k.size == o.size && k.mod == o.mod
}

// viewerJob is a decode of the viewer.
type viewerJob struct {
	key  viewerKey
	src  vfs.RangeReader // see viewerFile
	name string          // of the file
	vol  string          // viewerVolume of the file
	gen  uint64
}

// viewerView is the state of the viewer panel.
type viewerView struct {
	show  bool
	mode  string          // viewerModeAuto, viewerModeText or viewerModeHex; "" is auto
	side  widget.Splitter // at the left or right of the panes
	below widget.Splitter // below the panes
	mid   widget.Splitter // between the panes; its size is side's or below's
	// rest and total are the pixels of the last layout between the panes:
	// for both panes, and of u.split.
	rest, total int
	// origin is the top left corner of the panel in window coordinates
	// (for the tests).
	origin image.Point
	area   image.Point // size of the panel in px

	// next is the key the panel wants, due to load at due (the delays).
	next viewerKey
	due  time.Time
	// asked is the key of the last decode started (or queued); gen counts
	// them, results of older ones are dropped.
	asked   viewerKey
	askedAt time.Time
	gen     uint64
	busy    map[string]bool // volumes a decode runs on: a drive that hangs holds up only its own
	queued  *viewerJob      // to run when the one on its volume ends: only the last one counts
	jobs    int             // decodes started, for the tests

	// What is shown: the picture of shown, or note.
	shown   viewerKey
	img     paint.ImageOp
	imgSz   image.Point // size of img in px
	full    image.Point // size of the whole picture
	has     bool        // img is set
	note    i18n.Msg    // why there is nothing to show
	err     error       // why shown cannot be read or decoded
	name    string      // of the file shown
	bytes   int64
	text    *viewerText     // the text of shown, if it is one
	hex     *hexDoc         // the bytes of shown, if shown as hex
	hexBusy map[string]bool // volumes a block of a hex view is read from
	modeBtn viewerModeButtons
	// modeRects are the buttons of the modes in the info line (for the
	// tests).
	modeRects [3]image.Rectangle
	infoAt    image.Point // top left of the info line in the panel
	tv        viewerTextView
}

func newViewerView() viewerView {
	return viewerView{
		side:  widget.Splitter{Axis: layout.Horizontal, Bar: 4, MinSize: viewerMinSize, Size: viewerDefaultSide},
		mid:   widget.Splitter{Bar: 4, MinSize: viewerMinSize, MinSecond: viewerMinSize},
		below: widget.Splitter{Axis: layout.Vertical, Bar: 4, MinSize: viewerMinSize, Size: viewerDefaultLow, SizeSecond: true},
		busy:  map[string]bool{}, hexBusy: map[string]bool{},
	}
}

// viewerPosition is the place of the viewer (app.Viewer…).
func (u *Window) viewerPosition() string { return u.settings.Viewer.PositionOf() }

// setViewerShown opens or closes the viewer. Closed, it forgets its
// picture and drops the results of running decodes.
func (u *Window) setViewerShown(on bool) {
	v := &u.viewer
	v.show = on
	if !on {
		v.gen++
		v.queued = nil
		v.next, v.asked, v.shown = viewerKey{}, viewerKey{}, viewerKey{}
		v.img, v.has, v.note, v.err = paint.ImageOp{}, false, "", nil
		v.text, v.hex = nil, nil
	}
	u.syncViewerSolo()
}

// syncViewerSolo hides the other pane while the viewer takes its half.
func (u *Window) syncViewerSolo() {
	solo := u.viewer.show && u.viewerPosition() == app.ViewerOther
	if u.ws.Solo != solo {
		u.ws.SetSolo(solo)
		u.focusList = true
	}
}

// applyViewerPosition applies the setting viewer.position.
func applyViewerPosition(u *Window) { u.syncViewerSolo() }

// viewerSubject returns the file the viewer shows: the entry at the cursor
// of the active lister with its path, or a note instead (empty: nothing).
// It does not touch the disk.
func (u *Window) viewerSubject() (string, *vfs.Entry, i18n.Msg) {
	l := u.lister()
	if l.Path == app.ThisPC || app.VirtualKind(l.Path) != app.KindNone && !app.IsSearch(l.Path) {
		return "", nil, "No preview here"
	}
	e, ok := l.CursorEntry()
	if !ok || l.IsPlaceholder(l.Cursor) {
		return "", nil, ""
	}
	switch {
	case e.IsDir():
		return "", e, "No preview of folders"
	case e.Attr&vfs.AttrOffline != 0:
		return "", e, "The file is only online; it is not downloaded for a preview"
	}
	return l.Join(e.Name), e, ""
}

// viewerErrNote is the note for a picture that cannot be shown.
func viewerErrNote(err error) string {
	switch {
	case errors.Is(err, thumbs.ErrTooLarge):
		return i18n.T("Too large for a preview (more than 256 MB or 100 megapixels)")
	case errors.Is(err, thumbs.ErrUnsupported):
		return i18n.Tf("The picture cannot be shown: %v", err)
	}
	return i18n.Tf("The file cannot be read: %v", err)
}

// updateViewer decides what the panel loads for a picture box of box px;
// it runs each frame the panel is drawn.
func (u *Window) updateViewer(box image.Point) {
	v := &u.viewer
	path, e, note := u.viewerSubject()
	if path == "" {
		v.next, v.asked = viewerKey{}, viewerKey{}
		v.gen++ // a running decode is not wanted any more
		v.queued = nil
		v.shown, v.has, v.img = viewerKey{}, false, paint.ImageOp{}
		v.text, v.hex = nil, nil
		v.note, v.err = note, nil
		v.name = ""
		if e != nil {
			v.name, v.bytes = e.Name, e.Size
		}
		return
	}
	k := viewerKey{path: path, size: e.Size, mod: e.ModTime}
	k.mode = v.modeOf()
	switch {
	case k.mode == viewerModeHex:
		k.hex = true // blocks are read as they show
	case k.mode == viewerModeAuto && thumbs.Supported(e.Name):
		k.box = box
	default:
		k.limit = u.settings.Viewer.TextLimitOf() << 10 // the size of the panel does not matter
	}
	if k == v.asked {
		return
	}
	now := time.Now()
	if k != v.next {
		d := viewerDelay
		if k.sameFile(v.asked) {
			d = viewerResizeDelay // only the size of the panel changed
		}
		v.next, v.due = k, now.Add(d)
		time.AfterFunc(d, u.invalidate)
	}
	if now.Before(v.due) {
		return
	}
	v.asked, v.askedAt = k, now
	v.gen++
	j := viewerJob{key: k, src: viewerSource(u.lister()), name: e.Name, vol: viewerVolume(path), gen: v.gen}
	time.AfterFunc(viewerLoadingDelay, u.invalidate)
	v.queued = nil // left by the cursor
	if v.busy[j.vol] {
		v.queued = &j
		return
	}
	u.runViewerJob(j)
}

// runViewerJob decodes the picture or reads the text of j on a goroutine;
// one at a time on each volume.
func (u *Window) runViewerJob(j viewerJob) {
	v := &u.viewer
	v.busy[j.vol] = true
	v.jobs++
	file := viewerFile{j.key.path, j.src}
	go func() {
		var img *image.RGBA
		var full image.Point
		var txt *viewerText
		var err error
		switch {
		case j.key.hex:
			// nothing to read up front
		case j.key.limit > 0:
			var p app.TextPreview
			if p, err = viewerReadText(file, j.key.limit, j.key.mode == viewerModeText); err == nil {
				txt = newViewerText(p)
			}
		default:
			img, full, err = viewerDecode(file, j.key.box.X, j.key.box.Y)
		}
		u.post(func() {
			delete(v.busy, j.vol)
			if j.gen == v.gen {
				if !j.key.sameFile(v.shown) || j.key.mode != v.shown.mode {
					v.tv.reset() // a new file starts at the top
				}
				v.shown = j.key
				v.name, v.bytes = j.name, j.key.size
				v.img, v.has, v.text, v.hex = paint.ImageOp{}, false, nil, nil
				v.note, v.err = "", err
				switch {
				case err != nil:
				case j.key.hex, txt != nil && txt.Encoding == app.TextBinary:
					v.hex = newHexDoc(file, j.key.size) // auto: binary files as hex
				case txt != nil:
					v.text = txt
				default:
					v.img, v.has = paint.NewImageOp(img), true
					v.imgSz, v.full = img.Bounds().Size(), full
				}
			}
			if q := v.queued; q != nil && !v.busy[q.vol] {
				v.queued = nil
				if q.gen == v.gen {
					u.runViewerJob(*q)
				}
			}
		})
	}()
}

// loading reports whether the viewer waits for another file than it shows
// for longer than viewerLoadingDelay.
func (v *viewerView) loading() bool {
	return v.asked.path != "" && !v.asked.sameFile(v.shown) && time.Since(v.askedAt) >= viewerLoadingDelay
}

// layoutViewer draws the viewer panel: the picture fitted and centered
// above a line with its name, size and bytes; or a note.
func (u *Window) layoutViewer(gtx layout.Context) layout.Dimensions {
	th, v := u.th, &u.viewer
	size := gtx.Constraints.Max
	v.area = size
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Max: size}.Op())
	pad, row := gtx.Dp(th.Pad), gtx.Dp(th.RowHeight)
	box := image.Pt(max(size.X-2*pad, 1), max(size.Y-2*pad-row, 1))
	u.updateViewer(box)

	at := func(y, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), h))
		f(g)
		st.Pop()
	}
	info := ""
	if v.has {
		// Fitted into the box as drawn now (the GPU scales until the
		// picture is made again in this size), never enlarged.
		w, h := v.imgSz.X, v.imgSz.Y
		f := min(float32(box.X)/float32(w), float32(box.Y)/float32(h), float32(v.full.X)/float32(w))
		dw, dh := int(float32(w)*f+0.5), int(float32(h)*f+0.5)
		x, y := pad+(box.X-dw)/2, pad+(box.Y-dh)/2
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		cl := clip.Rect{Max: image.Pt(dw, dh)}.Push(gtx.Ops)
		aff := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(f, f))).Push(gtx.Ops)
		v.img.Filter = paint.FilterLinear
		v.img.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		aff.Pop()
		cl.Pop()
		st.Pop()
		info = fmt.Sprintf("%s  ·  %d × %d  ·  %s", v.name, v.full.X, v.full.Y, app.FormatSize(v.bytes))
	} else if v.text != nil {
		at(pad, box.Y, u.layoutViewerText)
		info = v.text.info(v.name, v.bytes, v.shown.limit>>10)
	} else if v.hex != nil && v.hex.err == nil {
		at(pad, box.Y, u.layoutViewerHex)
		info = hexInfo(v.name, v.hex)
	} else if note := v.shownNote(); note != "" {
		// Wrapped: the panel is narrow at the side.
		m := op.Record(gtx.Ops)
		h := layoutHelp(gtx, th, pad, 0, size.X-2*pad, note)
		c := m.Stop()
		y := max((size.Y-h-row)/2, pad)
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		st.Pop()
		if v.name != "" {
			at(y+h, row, func(gtx layout.Context) { th.Text(gtx, v.name, text.Middle, th.FgDim) })
		}
	}
	if v.shown.path != "" { // a file: its info and the modes
		v.infoAt = image.Pt(pad, size.Y-pad-row)
		at(v.infoAt.Y, row, func(gtx layout.Context) { u.layoutViewerInfo(gtx, info) })
	}
	if v.loading() {
		at(pad, row, func(gtx layout.Context) { th.Text(gtx, i18n.T("Loading…"), text.Middle, th.FgDim) })
	}
	return layout.Dimensions{Size: size}
}

// layoutPanesWithViewer lays out the panes (with the icon panel) and the
// viewer at its place, if shown; the origins of the panes and the icon
// panel move by the viewer at their left or top. "other" is laid out by
// layoutPanes.
func (u *Window) layoutPanesWithViewer(gtx layout.Context) layout.Dimensions {
	v := &u.viewer
	v.origin = image.Point{}
	u.syncViewerSolo() // the setting may come from the file too
	pos := u.viewerPosition()
	if !v.show || pos == app.ViewerOther || u.viewerBetween() {
		return u.layoutPanesWithIconPanel(gtx) // the viewer among the panes, if at all
	}
	var dims layout.Dimensions
	var off image.Point // of the panes
	switch pos {
	case app.ViewerLeft:
		v.side.SizeSecond = false
		dims = v.side.Layout(gtx, u.th, u.layoutViewer, u.layoutPanesWithIconPanel)
		off = image.Pt(v.side.BarPos()+gtx.Dp(v.side.Bar), 0)
	case app.ViewerRight:
		v.side.SizeSecond = true
		dims = v.side.Layout(gtx, u.th, u.layoutPanesWithIconPanel, u.layoutViewer)
		v.origin = image.Pt(v.side.BarPos()+gtx.Dp(v.side.Bar), 0)
	default:
		dims = v.below.Layout(gtx, u.th, u.layoutPanesWithIconPanel, u.layoutViewer)
		v.origin = image.Pt(0, v.below.BarPos()+gtx.Dp(v.below.Bar))
	}
	u.paneOrigin[0] = u.paneOrigin[0].Add(off)
	u.paneOrigin[1] = u.paneOrigin[1].Add(off)
	u.iconPanel.origin = u.iconPanel.origin.Add(off)
	return dims
}

// viewerPositions are the values of viewer.position, with their labels in
// the panel and the menu of the toolbar button.
var (
	viewerPositions      = []string{app.ViewerBottom, app.ViewerBetween, app.ViewerRight, app.ViewerLeft, app.ViewerOther}
	viewerPositionLabels = []i18n.Msg{"Below the lists", "Between the lists", "Right of the lists", "Left of the lists", "Instead of the other list"}
)

// viewerInPanes tells whether the viewer is drawn by layoutPanes: instead
// of the other pane or between the two.
func (u *Window) viewerInPanes() bool {
	return u.ws.Solo && u.viewer.show || u.viewerBetween()
}

// viewerBetween tells whether the open viewer stands between the two
// visible panes. With one pane, "between" is below it.
func (u *Window) viewerBetween() bool {
	return u.viewer.show && u.ws.Both() && u.viewerPosition() == app.ViewerBetween
}

// viewerMidSize returns the size the viewer between the panes shares with
// the other places: the width beside them, the height below them.
func (u *Window) viewerMidSize() *unit.Dp {
	if u.ws.Horizontal {
		return &u.viewer.below.Size
	}
	return &u.viewer.side.Size
}

// updateViewerMid handles drags of the bar between the viewer and the
// second pane: the viewer changes its size, the first pane keeps its own.
func (u *Window) updateViewerMid(gtx layout.Context) {
	v := &u.viewer
	size := u.viewerMidSize()
	if !v.mid.Update(gtx) {
		return
	}
	if u.viewerBetween() && v.rest > 0 {
		first := u.ws.Split * float32(v.rest)
		rest := v.rest - gtx.Dp(v.mid.Size) + gtx.Dp(*size)
		if rest > 0 {
			u.ws.Split = clampSplit(first / float32(rest))
		}
	}
	*size = v.mid.Size
}

// paneSplit returns ws.Split for ratio r of u.split after a drag. Between
// the panes, Split is the share of the first pane of the room for both,
// not of the whole; a double click (0.5) gives them the same room.
func (u *Window) paneSplit(r float32) float32 {
	v := &u.viewer
	if !u.viewerBetween() || v.rest <= 0 || r == 0.5 {
		return r
	}
	return clampSplit(r * float32(v.total) / float32(v.rest))
}

// clampSplit keeps a share of the first pane within the room.
func clampSplit(r float32) float32 { return min(max(r, 0.02), 0.98) }

// layoutPanesBetween draws the first pane, the viewer and the second pane.
// Both panes share the room beside the viewer as ws.Split says, so the
// viewer takes from each of them. The outer bar (u.split) moves the
// viewer, the inner one sizes it.
func (u *Window) layoutPanesBetween(gtx layout.Context) layout.Dimensions {
	v := &u.viewer
	v.mid.Axis = u.split.Axis
	v.mid.Size = *u.viewerMidSize()
	length := gtx.Constraints.Max.X
	if u.ws.Horizontal {
		length = gtx.Constraints.Max.Y
	}
	v.total = max(length-gtx.Dp(u.split.Bar), 1)
	v.rest = max(v.total-gtx.Dp(v.mid.Size)-gtx.Dp(v.mid.Bar), 1)
	u.split.Ratio = u.ws.Split * float32(v.rest) / float32(v.total)
	pane := func(i int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.layoutPane(gtx, i) }
	}
	rest := func(gtx layout.Context) layout.Dimensions {
		return v.mid.Layout(gtx, u.th, u.layoutViewer, pane(1))
	}
	dims := u.split.Layout(gtx, u.th, pane(0), rest)
	a := u.split.BarPos() + gtx.Dp(u.split.Bar)
	b := a + v.mid.BarPos() + gtx.Dp(v.mid.Bar)
	v.origin, u.paneOrigin[1] = image.Pt(a, 0), image.Pt(b, 0)
	if u.ws.Horizontal {
		v.origin, u.paneOrigin[1] = image.Pt(0, a), image.Pt(0, b)
	}
	return dims
}

package ui

import (
	"io"
	"slices"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Hex in the viewer (M10c3): the whole file, 16 bytes a line; the blocks
// of the lines shown are read as they show, one at a time, and a few are
// kept.

// Blocks of the hex view.
const (
	hexBlock  = 64 << 10 // bytes read at once
	hexBlocks = 16       // blocks kept; the oldest goes
)

// viewerReadAt reads n bytes of file from off (on a
// goroutine); fewer at its end. A variable for the tests.
var viewerReadAt = func(file viewerFile, off int64, n int) ([]byte, error) {
	if file.src != nil {
		r, err := file.src.ReadRange(file.path, off, n)
		return r.Data, err
	}
	f, err := winpath.Open(file.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, n)
	m, err := f.ReadAt(b, off)
	if err == io.EOF {
		err = nil
	}
	return b[:m], err
}

// hexDoc is a file shown as hex.
type hexDoc struct {
	file   viewerFile
	size   int64 // bytes shown; less than the entry if the file ends early
	digits int   // of the offsets
	blocks map[int64][]byte
	order  []int64 // of blocks, the oldest first
	want   []int64 // missing blocks of the last frame, in the order shown
	err    error   // of a read: the view shows it instead
	reads  int     // blocks read, for the tests
}

func newHexDoc(file viewerFile, size int64) *hexDoc {
	return &hexDoc{file: file, size: size, digits: app.HexDigits(size), blocks: map[int64][]byte{}}
}

// rows is the number of lines of d.
func (d *hexDoc) rows() int { return int((d.size + app.HexWidth - 1) / app.HexWidth) }

// line is line i of d; "" while its block is missing (it is wanted then).
func (d *hexDoc) line(i int) string {
	off := int64(i) * app.HexWidth
	blk := off / hexBlock
	b, ok := d.blocks[blk]
	if !ok {
		if !slices.Contains(d.want, blk) {
			d.want = append(d.want, blk)
		}
		return ""
	}
	at := int(off % hexBlock)
	if at >= len(b) {
		return ""
	}
	return app.HexLine(b[at:min(at+app.HexWidth, len(b))], off, d.digits)
}

// store keeps block blk; a short block ends the file there.
func (d *hexDoc) store(blk int64, b []byte) {
	d.blocks[blk] = b
	d.order = append(d.order, blk)
	if len(d.order) > hexBlocks {
		delete(d.blocks, d.order[0])
		d.order = d.order[1:]
	}
	if len(b) < hexBlock {
		d.size = min(d.size, blk*hexBlock+int64(len(b)))
	}
}

// layoutViewerHex draws the hex view in gtx.Constraints.Max and starts
// reading the first block it misses, unless one is read from its volume.
func (u *Window) layoutViewerHex(gtx layout.Context) {
	v := &u.viewer
	d := v.hex
	d.want = d.want[:0]
	u.layoutViewerLines(gtx, d.rows(), d.line, false, d.digits+2+3*app.HexWidth+2+app.HexWidth)
	vol := viewerVolume(d.file.path)
	if v.hexBusy[vol] || len(d.want) == 0 {
		return
	}
	blk := d.want[0]
	v.hexBusy[vol] = true
	d.reads++
	go func() {
		b, err := viewerReadAt(d.file, blk*hexBlock, hexBlock)
		u.post(func() {
			delete(v.hexBusy, vol)
			if v.hex != d {
				return // another file by now
			}
			if err != nil {
				d.err = err
				return
			}
			d.store(blk, b)
		})
	}()
}

// shownNote is the note of the viewer in the language used now: an error, of
// a read of the hex view too, or note.
func (v *viewerView) shownNote() string {
	switch {
	case v.hex != nil && v.hex.err != nil:
		return viewerErrNote(v.hex.err)
	case v.err != nil:
		return viewerErrNote(v.err)
	case v.note != "":
		return i18n.T(v.note)
	}
	return ""
}

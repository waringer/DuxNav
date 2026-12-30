package ui

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// linkCountOf asks the file system for the number of hard links of a file;
// tests replace it.
var linkCountOf = platform.LinkCount

// linkNamesOf asks for the other names of a file with hard links, at most
// limit; tests replace it.
var linkNamesOf = platform.HardLinkNames

// maxLinkNames is how many other names of a file are kept for its menu.
const maxLinkNames = 64

// linkSem bounds the queries running at once; linksAsking counts those
// started and not answered yet (tests wait for them).
var (
	linkSem     = make(chan struct{}, 4)
	linksAsking atomic.Int32
)

// rowLinks returns the number of hard links of row i of l, 0 while it is
// unknown or for entries that have none worth asking for. A due query
// runs in the background; its answer redraws the list.
func (u *Window) rowLinks(l *app.Lister, i int) uint32 {
	n, _, ask := l.LinkCount(i, time.Now())
	if ask {
		name := l.Entry(i).Name
		u.askLinks(l, l.LoadGen(), name, l.Join(name))
	}
	return n
}

// askLinks queries the number of hard links of path, entry name of load
// gen of l, in the background. Network folders are not asked: the
// answer is rarely there, and a share that does not respond would hold up
// the queries of local folders.
func (u *Window) askLinks(l *app.Lister, gen uint64, name, path string) {
	linksAsking.Add(1)
	go func() {
		linkSem <- struct{}{}
		defer func() { <-linkSem }()
		var n uint32
		var names []string
		if !platform.IsNetworkPath(path) {
			n, _ = linkCountOf(path) // unknown on errors
			if n > 1 {
				names, _ = linkNamesOf(path, maxLinkNames)
			}
		}
		u.post(func() { l.SetLinkCount(gen, name, n, names) })
		linksAsking.Add(-1)
	}()
}

// linksCell shows the number of hard links of the file in row i.
func (u *Window) linksCell(l *app.Lister, i int) widget.Cell {
	if n := u.rowLinks(l, i); n > 0 {
		return widget.Cell{Text: strconv.FormatUint(uint64(n), 10), Color: u.th.FgDim}
	}
	return widget.Cell{}
}

// linkMark adds the hard link mark to the icon of row i of l: the file has
// more than one name.
func (u *Window) linkMark(ic widget.Icon, l *app.Lister, i, px int) widget.Icon {
	if u.rowLinks(l, i) < 2 {
		return ic
	}
	if op, ok := u.th.Icons.Icon(uiicons.ListHardLink, widget.MarkSize(px), u.th.Accent); ok {
		ic.Mark, ic.BadgeBg = op, u.th.Bg
	}
	return ic
}

// menuLinkNames is how many other names of a file its menu lists.
const menuLinkNames = 20

// linkItems adds the jumps of row i of l to its context menu: to the
// other names of a file with hard links (as far as known), to the target
// of a symbolic link or junction.
func (u *Window) linkItems(b *menuBuilder, x cmdTarget, l *app.Lister, i int) {
	if linkEntry(l, i) {
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Go to link target"), Icon: uiicons.ListHardLink}, x, "Open LINKTARGET")
	}
	names := l.LinkNames(i)
	if len(names) == 0 {
		return
	}
	b.subItem(widget.MenuItem{Label: i18n.T("Other hard links"), Icon: uiicons.ListHardLink}, func(sb *menuBuilder) {
		for _, n := range names[:min(len(names), menuLinkNames)] {
			u.cmdItem(sb, widget.MenuItem{Label: n}, x, "Open CONTAINING PATH="+command.Quote(n))
		}
		if more := len(names) - menuLinkNames; more > 0 {
			sb.add(widget.MenuItem{Label: i18n.Tf("… %d more", more), Disabled: true}, nil)
		}
	})
}

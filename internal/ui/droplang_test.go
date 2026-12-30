package ui

import (
	"image"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/stage"
)

// dragTexts returns the texts of drag and drop in the language tag: the
// labels at the pointer, the menus of a right drag and the dialogs.
func dragTexts(t *testing.T, tag string) []asked {
	d, _, src := programDriver(t, false)
	u := d.u
	d.settleFocus()
	d.speak(tag)
	d.frame()
	a := &pageAsker{asker: asker{d: d}}
	tg := newDropTarget(u)
	tg.vol = fakeVolumes
	l := u.lister()
	prog, free := pt(d.rowPoint(l.IndexOf("app.exe"))), pt(d.rowPoint(10))
	x := filepath.Join(src, "x.txt")
	all := dnd.Copy | dnd.Move | dnd.Link

	_, label := tg.Over([]string{x}, 0, prog)
	a.add("over a program", label.Text)
	volatile := fromArchiver
	fromArchiver = func([]string) bool { return true }
	_, label = tg.Over([]string{x}, 0, prog)
	a.add("from an archive over a program", label.Text)
	fromArchiver = volatile

	z, _ := u.drop.zones.Load().at(prog)
	links := dropLinks{hard: true, symbolic: true, junction: true}
	drop := dropped{paths: []string{x}, orig: []string{x}, links: links}
	a.menu("menu on a program", func() { u.dropMenu(z, drop, dnd.None, all, image.Pt(50, 50)) })
	z.program = nil
	a.menu("menu", func() { u.dropMenu(z, drop, dnd.Move, all, image.Pt(50, 50)) })

	stageFiles = func([]string) ([]string, []stage.Marks, string, error) { return nil, nil, "", fs.ErrPermission }
	t.Cleanup(func() { stageFiles = stage.Stage })
	shown := func(name, title string, f func()) {
		d.settle()
		d.frame()
		a.open(name, func() { f(); d.waitFor(title, d.tq().IsOpen) })
	}
	shown("not staged", "the dialog", func() { tg.Drop([]string{x}, 0, free, dnd.Copy, all) })
	shown("no link", "the dialog", func() {
		tg.DropURL(dnd.URL{URL: "javascript:alert(1)", Title: "evil"}, 0, free, dnd.Link)
	})
	fromArchiver = func([]string) bool { return true }
	shown("archive on a program", "the dialog", func() { tg.Drop([]string{x}, 0, prog, dnd.Link, all) })
	fromArchiver = volatile
	holdStart(t, func() error { return fs.ErrPermission })
	shown("program fails", "the dialog", func() { tg.Drop([]string{x}, 0, prog, dnd.Link, all) })

	a.add("icon panel", iconDropLabel(t, tag))
	return a.done()
}

// iconDropLabel is the label over the icon panel.
func iconDropLabel(t *testing.T, tag string) string {
	d, root := newTreeDriver(t, "a")
	d.speak(tag)
	f := filepath.Join(root, "a")
	d.u.favorites.Add(f)
	d.u.openIconPanel(f)
	d.settleFocus()
	d.frame()
	p := &d.u.iconPanel
	_, label := newDropTarget(d.u).Over([]string{f}, 0, p.origin.Add(p.size.Div(2)))
	return label.Text
}

// TestDropEnglish: the English texts are those from before there were
// translations.
func TestDropEnglish(t *testing.T) { checkGolden(t, "drop-en.txt", dragTexts(t, i18n.English)) }

func TestDropGerman(t *testing.T) { checkGolden(t, "drop-de.txt", dragTexts(t, "de")) }

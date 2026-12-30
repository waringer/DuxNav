package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// imagePt rounds p to a window pixel.
func imagePt(p f32.Point) image.Point { return image.Pt(int(p.X), int(p.Y)) }

// dropFiles drags paths over pt with keys k and drops them there.
func (d *uiDriver) dropFiles(tg *dropTarget, paths []string, k dnd.Keys, pt image.Point) dnd.Effect {
	d.t.Helper()
	e, _ := tg.Over(paths, k, pt)
	d.frame()
	tg.Drop(paths, k, pt, e, dnd.Copy|dnd.Move|dnd.Link)
	return e
}

// newDropFiles makes a file and a folder to drop.
func newDropFiles(t *testing.T) (file, dir string) {
	t.Helper()
	root := t.TempDir()
	file = filepath.Join(root, "My Notes.txt")
	dir = filepath.Join(root, "sub.d")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return file, dir
}

// TestToolbarDropFile: a file dropped on a toolbar with Alt held becomes an
// Open button at the gap below the pointer, a folder a Go button; the drag
// marks the gap. Without Alt, or with more than one path, nothing is taken.
func TestToolbarDropFile(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	file, dir := newDropFiles(t)
	tg := newDropTarget(u)
	tg.vol = fakeVolumes
	pt := imagePt(d.barPoint(0, "Two", 0.8))

	// Without Alt: a hint, no mark, no button.
	if e, l := tg.Over([]string{file}, 0, pt); e != dnd.None || l.Text != "Hold Alt to add a button" {
		t.Fatalf("without Alt: %v %+v", e, l)
	}
	d.frame()
	if fd := u.fileDrop; fd.on || !u.drop.hover.Empty() {
		t.Fatalf("marked without Alt: %+v %v", fd, u.drop.hover)
	}
	tg.Drop([]string{file}, 0, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.settle()
	if got := barLabelsOf(u, 0); len(got) != 4 {
		t.Fatalf("dropped without Alt: %q", got)
	}

	if e, l := tg.Over([]string{file, dir}, dnd.Alt, pt); e != dnd.None {
		t.Fatalf("two paths: %v %+v", e, l)
	}
	if e, l := tg.Over([]string{file}, dnd.Alt, pt); e != dnd.Link || l.Text != "Add button" {
		t.Fatalf("over the toolbar: %v %+v", e, l)
	}
	d.frame()
	if fd := u.fileDrop; !fd.on || fd.panel || fd.toBar != 0 || fd.toSlot != 2 {
		t.Fatalf("marked %+v", fd)
	}
	tg.Drop([]string{file, dir}, dnd.Alt, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.settle()
	if got := barLabelsOf(u, 0); len(got) != 4 {
		t.Fatalf("two paths dropped: %q", got)
	}
	tg.Drop([]string{file}, dnd.Alt, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("file button", func() bool { return len(barLabelsOf(u, 0)) == 5 })
	if got := barLabelsOf(u, 0); !slices.Equal(got, []string{"One", "Two", "My Notes", "-", "Three"}) {
		t.Fatalf("toolbar %q", got)
	}
	b := u.toolbars[0].def.Buttons[2]
	if b.Icon != iconShell+file || b.Tip != file || !slices.Equal(b.Command, cmdLines{"Open PATH=" + command.Quote(file)}) {
		t.Errorf("button %+v", b)
	}
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"One", "Bad", "Two", "My Notes", "-", "Three"}) {
		t.Errorf("saved %q", got)
	}

	d.dropFiles(tg, []string{dir}, dnd.Alt, imagePt(d.barPoint(1, "Four", 0.2)))
	d.waitFor("folder button", func() bool { return len(barLabelsOf(u, 1)) == 2 })
	if got := barLabelsOf(u, 1); !slices.Equal(got, []string{"sub.d", "Four"}) {
		t.Fatalf("toolbar B %q", got)
	}
	if b := u.toolbars[1].def.Buttons[0]; !slices.Equal(b.Command, cmdLines{"Go PATH=" + command.Quote(dir)}) {
		t.Errorf("folder button %+v", b)
	}
	tg.Leave()
	d.frame()
	if u.fileDrop.on {
		t.Error("still marked after the drag")
	}
}

// TestToolPanelDropFile: dropped on the table of the panel a file goes to
// the place marked as for a dragged row, also into a menu; where it cannot
// go the reason is shown and nothing is added. While a row is edited
// nothing is taken.
func TestToolPanelDropFile(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	file, _ := newDropFiles(t)
	d.openToolPanel()
	tg := newDropTarget(u)
	tg.vol = fakeVolumes

	pt := imagePt(d.toolRowAt("Go", 0.5))
	if e, _ := tg.Over([]string{file}, 0, pt); e != dnd.Link {
		t.Fatalf("over the table: %v", e)
	}
	d.frame()
	if fd := u.fileDrop; !fd.on || !fd.panel || fd.err != nil || !fd.slot.frame {
		t.Fatalf("marked %+v", fd)
	}
	tg.Drop([]string{file}, 0, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("item", func() bool { return len(buttonMenu(u, "Go")) == 3 })
	if got := buttonMenu(u, "Go"); got[2] != "My Notes" {
		t.Fatalf("Go %q", got)
	}
	if s := cursorSig(u); s != "2 Item My Notes" {
		t.Errorf("cursor on %q", s)
	}

	pt = imagePt(d.toolRowAt("Toolbar 2", 0.5))
	tg.Over([]string{file}, 0, pt)
	d.frame()
	if fd := u.fileDrop; !fd.on || fd.err != errToolOutside {
		t.Fatalf("toolbar 2: %+v", fd)
	}
	d.speak("de")
	if !slices.ContainsFunc(d.drawn(), func(x drawnText) bool { return x.text == "Bitte in toolbars.json korrigieren." }) {
		t.Error("the status row does not tell in German why")
	}
	d.speak(i18n.English)
	tg.Drop([]string{file}, 0, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.settle()
	if n := len(u.toolbarsState.bars[1].buttons); n != 0 {
		t.Fatalf("added to toolbar 2: %d", n)
	}

	d.toolCursorTo("Plain")
	d.toolEdit()
	pt = imagePt(d.toolRowAt("Copy", 0.5))
	if e, _ := tg.Over([]string{file}, 0, pt); e != dnd.None {
		t.Fatalf("while editing: %v", e)
	}
	tg.Drop([]string{file}, 0, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.settle()
	if got := barLabels(u, 0); got[0] != "Copy" || len(got) != 5 {
		t.Fatalf("added while editing: %q", got)
	}
	d.key(key.NameEscape, 0)
}

// runReported runs line on the active lister as a toolbar button does
// (errors as a dialog) and settles.
func (d *uiDriver) runReported(line string) {
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), line)
	d.settle()
}

// TestOpenPath: Open PATH shows a folder in the lister (relative to it),
// opens a file with its application; NEWTAB wants a folder.
func TestOpenPath(t *testing.T) {
	d := toolbarDriver(t, `{"version": 1, "toolbars": []}`)
	u := d.u
	root := u.lister().Path
	if err := os.Mkdir(filepath.Join(root, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "f.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var opened []string
	old := openPath
	t.Cleanup(func() { openPath = old })
	openPath = func(path string, open bool) (string, error) {
		if fi, err := os.Stat(path); err != nil || fi.IsDir() {
			return path, err
		}
		if open {
			mu.Lock()
			opened = append(opened, path)
			mu.Unlock()
		}
		return "", nil
	}

	d.runReported("Open PATH=" + command.Quote(file))
	d.waitFor("opened", func() bool { mu.Lock(); defer mu.Unlock(); return len(opened) == 1 })
	if opened[0] != file || d.tq().IsOpen() {
		t.Fatalf("opened %q, dialog %v", opened, d.tq().IsOpen())
	}
	d.runReported("Open PATH=f.txt NEWTAB")
	d.waitFor("error", func() bool { return d.tq().IsOpen() })
	if !strings.Contains(d.tq().Text, "need a folder") || len(opened) != 1 {
		t.Fatalf("dialog %q, opened %q", d.tq().Text, opened)
	}
	d.key(key.NameEscape, 0)
	d.settle()
	d.runReported("Open PATH=inner")
	d.waitFor("inner", func() bool { return app.SamePath(u.lister().Path, filepath.Join(root, "inner")) })
}

// TestShellIcon: shell:<path> is an icon, drawn from the item itself.
func TestShellIcon(t *testing.T) {
	if err := checkIcon(iconShell + `C:\x.txt`); err != nil {
		t.Error(err)
	}
	if err := checkIcon(iconShell); err == nil {
		t.Error("shell: without a path taken")
	}
	b := fileButton(`C:\Tools\app.v2.exe`, false, false)
	if b.Text != "app.v2" || b.Icon != `shell:C:\Tools\app.v2.exe` {
		t.Errorf("file button %+v", b)
	}
	if b := fileButton(`C:\`, true, true); b.Text != "C:" || b.Command[0] != `Go PATH="C:\"` {
		t.Errorf("drive button %+v", b)
	}
}

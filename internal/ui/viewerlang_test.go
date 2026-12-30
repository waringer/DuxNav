package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/thumbs"
	"github.com/waringer/DuxNav/internal/vfs"
)

// panel notes what the viewer draws, of a text or hex view only the line
// below it.
func (a *pageAsker) panel(what string) {
	a.d.frame()
	v := &a.d.u.viewer
	r := image.Rectangle{Min: v.origin, Max: v.origin.Add(v.area)}
	if v.text != nil || v.hex != nil && v.hex.err == nil {
		r.Min.Y += v.infoAt.Y
	}
	a.add(what, a.texts(r)...)
}

// viewerTexts returns what the viewer shows in the language tag.
func viewerTexts(t *testing.T, tag string) []asked {
	d := viewerDriver(t)
	u, v := d.u, &d.u.viewer
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}}
	d.runLine("Set VIEWER=on")
	for _, name := range []string{"a.png", "bad.png", "c.txt", "bin.dat"} {
		d.waitShown(name)
		a.panel(name)
	}
	one := filepath.Join(u.lister().Path, "c.txt")
	writeFile(t, one, "one line\n")
	u.lister().Refresh()
	d.waitFor("one line", func() bool { d.viewOn("c.txt"); return v.text != nil && len(v.text.Lines) == 1 })
	a.panel("one line")
	d.runLine("Settings viewer.textLimit=1")
	d.waitShown("long.txt")
	a.panel("the start of a text")

	d.viewOn("d.png")
	a.panel("folder")
	l := u.lister()
	l.Entry(thumbRow(t, l, "a.png")).Attr |= vfs.AttrOffline
	d.viewOn("a.png")
	a.panel("online")
	for _, err := range []error{thumbs.ErrTooLarge, thumbs.ErrUnsupported, errors.New("why")} {
		t.Run(err.Error(), func(t *testing.T) {
			fakeViewerDecode(t, func(viewerFile, int, int) (*image.RGBA, image.Point, error) { return nil, image.Point{}, err })
			d.viewOn("d.png")
			d.waitShown("e.png")
			a.panel("error " + fmt.Sprint(err))
		})
	}
	t.Run("hex", func(t *testing.T) {
		viewerReadAtHook.use(t, func(viewerFile, int64, int) ([]byte, error) { return nil, errors.New("why") })
		d.waitShown("bin.dat")
		d.waitFor("the error", func() bool { d.frame(); return v.hex != nil && v.hex.err != nil })
		a.panel("hex cannot be read")
	})
	g := newGate(t)
	slowFiles(t, g, "f.png")
	d.viewOn("f.png")
	d.waitFor("Loading", v.loading)
	d.frame()
	a.panel("loading")
	g.open()
	l.Navigate(app.ThisPC)
	d.settle()
	a.panel("This PC")
	return a.done()
}

// iconBrowserTexts returns the messages of the browser of the icon panel.
func iconBrowserTexts(t *testing.T, tag string) []asked {
	d, root := newTreeDriver(t, "a")
	u := d.u
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}}
	f := filepath.Join(root, "a")
	u.favorites.Add(f)
	u.openIconPanel(f)
	d.settleFocus()
	gone := a.gone()
	list := func(what string) {
		d.frame()
		d.frame()
		p := &u.iconPanel
		a.add(what, a.texts(p.browse.rect.Add(p.origin))...)
	}
	u.browseIcons(gone, "", false)
	u.iconPanel.browse.gen++ // holds the answer back
	list("loading")
	u.browseIcons(gone, "", false)
	d.waitFor("the error", func() bool { return !u.iconPanel.browse.loading })
	list("missing folder")
	return a.done()
}

// treeRenameTexts returns the hints of the tree's rename editor.
func treeRenameTexts(t *testing.T, tag string) []asked {
	d, root := newTreeDriver(t, "a")
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}}
	n := treeNodeOf(d.u.tree.model, root)
	for _, s := range []string{" ", "a:b"} {
		d.u.treeRenameFolder(n, s)
		a.add("tree: rename to "+s, d.u.tree.view.RenameError())
	}
	return a.done()
}

func panelTexts(t *testing.T, tag string) []asked {
	all := append(viewerTexts(t, tag), iconBrowserTexts(t, tag)...)
	return append(all, treeRenameTexts(t, tag)...)
}

// TestViewerEnglish: the English texts are those from before there were
// translations, but for "1 line".
func TestViewerEnglish(t *testing.T) { checkGolden(t, "viewer-en.txt", panelTexts(t, i18n.English)) }

func TestViewerGerman(t *testing.T) { checkGolden(t, "viewer-de.txt", panelTexts(t, "de")) }

// TestPanelsTranslated: every text of the viewer, the icon browser, the tree
// and of drag and drop is translated; only names, sizes, encodings and
// foreign reasons are not.
func TestPanelsTranslated(t *testing.T) {
	foreign := map[string]bool{"why": true, "image: unknown format": true, "UTF-8": true, "gone": true}
	seen := 0
	for _, q := range append(panelTexts(t, i18n.PseudoTag), dragTexts(t, i18n.PseudoTag)...) {
		for _, s := range append([]string{q.dlg.Title, q.dlg.Text}, q.dlg.Buttons...) {
			for p := range strings.FieldsFuncSeq(untranslated(s), func(r rune) bool { return strings.ContainsRune("|\n·>", r) }) {
				p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), ":"))
				size := strings.HasSuffix(p, "B") && strings.Trim(p, "0123456789., KMB") == ""
				if strings.IndexFunc(p, unicode.IsLetter) < 0 || foreign[p] || size || filepath.Ext(p) != "" && !strings.Contains(p, " ") {
					continue
				}
				t.Errorf("%s: %q is not translated (%q)", q.name, p, s)
			}
			seen += strings.Count(s, "[")
		}
	}
	if seen < 80 {
		t.Errorf("only %d translated texts seen", seen)
	}
}

// TestPanelsSwitch: another language takes effect at once on a note and an
// error in the viewer and on the error of the icon browser.
func TestPanelsSwitch(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	note := func(tag, want string) {
		t.Helper()
		d.speak(tag)
		if got := v.shownNote(); got != want {
			t.Errorf("%s: %q, want %q", tag, got, want)
		}
	}
	d.viewOn("d.png")
	d.frame()
	note("de", "Keine Vorschau von Ordnern")
	note(i18n.English, "No preview of folders")
	fakeViewerDecode(t, func(viewerFile, int, int) (*image.RGBA, image.Point, error) {
		return nil, image.Point{}, thumbs.ErrUnsupported
	})
	d.waitShown("e.png")
	note("de", "Das Bild kann nicht angezeigt werden: kein Bild, das gelesen werden kann")
	note(i18n.English, "The picture cannot be shown: no image that can be decoded")

	d, root := newTreeDriver(t, "a")
	f := filepath.Join(root, "a")
	d.u.favorites.Add(f)
	d.u.openIconPanel(f)
	d.settleFocus()
	d.u.browseIcons(filepath.Join(root, "gone"), "", false)
	p := &d.u.iconPanel
	d.waitFor("the error", func() bool { return !p.browse.loading })
	for tag, want := range map[string]string{"de": "kann nicht geöffnet werden", i18n.English: "open "} {
		d.speak(tag)
		d.frame()
		found := false
		for _, x := range d.drawn() {
			found = found || strings.Contains(x.text, want)
		}
		if !found {
			t.Errorf("%s: no %q in the icon browser", tag, want)
		}
	}
}

// TestViewerNotesFit: at its default width at the side the notes of the
// viewer are there as a whole, in each language, with the name below them.
func TestViewerNotesFit(t *testing.T) {
	d := viewerDriver(t)
	v, th := &d.u.viewer, d.u.th
	d.runLine("Settings viewer.position=right")
	d.runLine("Set VIEWER=on")
	d.waitShown("bad.png")
	line := wrapText(d.gtx(), th, 1000, "x", th.Fg)
	wrapped := 0
	for _, tag := range []string{i18n.English, "de", i18n.PseudoTag} {
		d.speak(tag)
		for _, x := range []struct {
			note i18n.Msg
			err  error
		}{
			{note: "No preview of folders"},
			{note: "The file is only online; it is not downloaded for a preview"},
			{err: thumbs.ErrTooLarge},
			{err: thumbs.ErrUnsupported},
		} {
			v.note, v.err = x.note, x.err
			d.frame()
			note, name := v.shownNote(), image.Rectangle{}
			var at image.Rectangle
			for _, s := range d.drawn() {
				if !s.at.In(image.Rectangle{Min: v.origin, Max: v.origin.Add(v.area)}) {
					continue
				}
				switch s.text {
				case note:
					at = s.at
				case "bad.png":
					name = s.at
				}
			}
			lines := (th.TextWidth(d.gtx(), note) + at.Dx() - 1) / max(at.Dx(), 1)
			if at.Empty() || at.Dy() < lines*line*9/10 || name.Min.Y < at.Max.Y-1 {
				t.Errorf("%s: %q at %v needs %d lines of %d, the name at %v", tag, note, at, lines, line, name)
			}
			if lines > 1 {
				wrapped++
			}
		}
	}
	if wrapped < 6 {
		t.Errorf("only %d notes wrapped", wrapped)
	}
}

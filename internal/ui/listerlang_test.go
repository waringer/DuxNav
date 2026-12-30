package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
)

// speak gives the running window another language, as the settings do.
func (d *uiDriver) speak(tag string) {
	d.t.Helper()
	resetLanguage(d.t)
	fakeSystemTexts(d.t)
	d.u.settings.Appearance.Language = tag
	if p := d.u.setLanguage(); p.err != nil {
		d.t.Fatal(p.err)
	}
	d.frame()
}

// TestColumnHeadsGerman: every column has a header to translate, and the
// German one fits its default width with the mark of the sorting.
func TestColumnHeadsGerman(t *testing.T) {
	d := newDriver(t)
	th, gtx := d.u.th, d.gtx()
	useLanguage(t, "de")
	for _, c := range columnDefs {
		col := c.column()
		if col.Head == "" || col.Head != c.Title {
			t.Errorf("%s has the header %q", c.ID, col.Head)
			continue
		}
		// Where the English one has no room for the mark, neither needs it.
		_, english := i18n.Split(col.Head)
		room := int(col.Width)
		if marked := room - int(th.Pad+th.UIIcon); !c.NoSort && th.TextWidth(gtx, english) <= marked {
			room = marked
		}
		if w := th.TextWidth(gtx, i18n.T(col.Head)); w > room {
			t.Errorf("%q takes %d of %d", i18n.T(col.Head), w, room)
		}
	}
	useLanguage(t, i18n.PseudoTag)
	for _, c := range columnDefs {
		if s := i18n.T(c.Title); !isPseudo(s) {
			t.Errorf("%q is not translated", s)
		}
	}
}

// TestDriveCellsTranslated: the type of a drive is translated in This PC.
func TestDriveCellsTranslated(t *testing.T) {
	d, _ := newDirDriver(t)
	l := d.u.lister()
	d.runLine("Go THISPC")
	d.waitFor("This PC", func() bool { d.frame(); return l.Path == app.ThisPC && !l.Loading && l.Len() > 0 })
	useLanguage(t, i18n.PseudoTag)
	for i := range l.Len() {
		if c := driveCell(l, l.Entry(i), idType, d.u.th.Fg, d.u.th.Fg, d.u.th.Fg); !isPseudo(c.Text) {
			t.Errorf("type %q", c.Text)
		}
	}
}

// TestSwitchLanguageLister: in the running window a collapsed group stays
// collapsed and opens by a click, and tree, tab and title change.
func TestSwitchLanguageLister(t *testing.T) {
	d, root := newTreeDriver(t, "a/b", "c")
	u, l := d.u, d.u.lister()
	expandTreeRoot(d, root, "a")
	node := treeNodeOf(u.tree.model, filepath.Join(root, "a"))
	d.runLine("Set GROUP=type")
	d.waitFor("groups", func() bool { return len(l.Groups()) == 1 })
	if got := d.groupLabels(); got != "Folders" {
		t.Fatalf("groups %q", got)
	}
	u.groupClicked(u.pane(0), "Folders", false)
	d.groupLabels() // the lister keeps the titles now
	d.speak("de")
	if got := d.groupLabels(); got != "Ordner" || !l.Groups()[0].Collapsed {
		t.Fatalf("groups %q, %+v", got, l.Groups())
	}
	u.groupClicked(u.pane(0), "Ordner", false)
	if l.Groups()[0].Collapsed {
		t.Error("the group does not open")
	}
	for _, collapsed := range []bool{true, false} { // by the menu
		u.groupClicked(u.pane(0), "Ordner", true)
		d.frame()
		d.menuPick(map[bool]string{true: "Gruppe zuklappen", false: "Gruppe aufklappen"}[collapsed])
		if l.Groups()[0].Collapsed != collapsed {
			t.Errorf("the menu leaves collapsed %v", !collapsed)
		}
	}
	d.waitFor("the tree", func() bool { d.frame(); return !u.tree.model.Group(app.GroupThisPC).Loading })
	if treeNodeOf(u.tree.model, node.Path) != node {
		t.Error("the tree is a new one")
	}
	var groups []string
	for _, g := range u.tree.model.Groups {
		groups = append(groups, g.Label)
	}
	if labels, _ := u.treeGroupRows(); !slices.Contains(groups, "Dieser PC") || !slices.Contains(groups, "Favoriten") || !slices.Contains(labels, "Dieser PC") {
		t.Errorf("groups of the tree %q, in the settings %q", groups, labels)
	}
	for _, it := range u.treeHeaderItems() {
		if tip, _, _ := strings.Cut(it.Tip, " ("); !slices.Contains([]string{"Alle zuklappen", "Dem Lister folgen", "Ordnerbaum ausblenden"}, tip) {
			t.Errorf("tip %q", it.Tip)
		}
	}

	d.runLine("Go THISPC")
	d.waitFor("This PC", func() bool { d.frame(); return l.Path == app.ThisPC && !l.Loading })
	for lang, want := range map[string]string{"de": "Dieser PC", "en": "This PC"} {
		d.speak(lang)
		if got := tabLabel(l.Path, true); got != want || tabLabelFull(l.Path) != want {
			t.Errorf("%s: tab %q, %q", lang, got, tabLabelFull(l.Path))
		}
		if u.title != "DuxNav – "+want {
			t.Errorf("%s: title %q", lang, u.title)
		}
	}
}

// TestTypedPlacesGerman: the path bar shows and takes the German names of
// the places, the English ones too, and commands do so as well.
func TestTypedPlacesGerman(t *testing.T) {
	d, _ := binDriver(t, `C:\docs\a.txt`)
	l := d.u.lister()
	start := t.TempDir()
	d.speak("de")
	if d.u.title != "DuxNav – Papierkorb" || tabLabel(l.Path, true) != "Papierkorb" {
		t.Errorf("title %q, tab %q", d.u.title, tabLabel(l.Path, true))
	}
	b := &d.tv().crumb
	for path, want := range map[string]string{app.RecycleBin: "Papierkorb", app.ThisPC: "Dieser PC"} {
		if b.StartEdit(path); b.Text() != want {
			t.Errorf("the editor starts with %q, want %q", b.Text(), want)
		}
		b.StopEdit()
	}
	for _, c := range [][2]string{{"Papierkorb", app.RecycleBin}, {"dieser pc", app.ThisPC}, {"Recycle Bin", app.RecycleBin}, {"This PC", app.ThisPC}} {
		d.goTo(start)
		d.typePath(c[0])
		d.arrive("typed "+c[0], c[1])
		d.goTo(start)
		d.runLine(`Go PATH="` + c[0] + `"`)
		d.arrive("command "+c[0], c[1])
	}
	var sug []string
	for _, s := range d.u.rootSuggestions("papier") {
		sug = append(sug, s.Path)
	}
	if !slices.Contains(sug, app.RecycleBin) {
		t.Errorf("suggested for papier: %q", sug)
	}
	d.key(key.NameEscape, 0)
}

// TestLockedTabPlace: the question about a locked tab names This PC in the
// language of the interface.
func TestLockedTabPlace(t *testing.T) {
	d, _ := newDirDriver(t)
	u, l := d.u, d.u.lister()
	d.runLine("Go THISPC")
	d.waitFor("This PC", func() bool { d.frame(); return l.Path == app.ThisPC && !l.Loading })
	u.ws.AddTab(0, t.TempDir(), -1, false)
	d.settle()
	u.settings.Tabs.ConfirmCloseLocked = true
	i := u.ws.Panes[0].Index(l)
	l.Lock, l.LockPath = app.LockHard, app.ThisPC
	useLanguage(t, "de")
	u.closeTab(0, i)
	d.frame()
	if q := u.view(l).ask.dlg; q.Title != "Gesperrten Tab schließen" || !slices.Equal(q.Buttons, []string{"Schließen", "Abbrechen"}) {
		t.Errorf("dialog %q %q", q.Title, q.Buttons)
	}
	if s := u.view(l).ask.dlg.Text; s != "Der Tab ist auf Dieser PC gesperrt.\nTrotzdem schließen?" {
		t.Errorf("asked %q", s)
	}
}

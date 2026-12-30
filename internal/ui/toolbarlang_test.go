package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// defaultViewBar returns the buttons of the default toolbar "View".
func defaultViewBar() []toolButton { return plainButtons(viewBar()) }

// checkTipsPseudo reports tips of items and their submenus that are not
// translated and returns how many there are.
func checkTipsPseudo(t *testing.T, what string, items []widget.MenuItem) int {
	t.Helper()
	n := 0
	for _, it := range items {
		if it.Tip != "" {
			n++
			if !isPseudo(it.Tip) {
				t.Errorf("%s: tip %q of %q is not translated", what, it.Tip, it.Label)
			}
		}
		if it.Sub != nil {
			n += checkTipsPseudo(t, what, it.Sub.Items)
		}
	}
	return n
}

// moreItems returns the menu of the buttons that do not fit if no button of
// toolbar bar does.
func (d *uiDriver) moreItems(bar int) []widget.MenuItem {
	d.t.Helper()
	tv := d.u.toolbars[bar]
	tv.bar = widget.Toolbar{}
	d.u.toolbarMore(&tv, bar, d.u.toolbarTarget(), image.Rect(0, 0, 10, 10))
	items := d.u.menu.Menu(0).Items
	d.u.menu.Close()
	return items
}

// TestDefaultTextsUnique: no text of the default toolbars has two
// translations for the same command.
func TestDefaultTextsUnique(t *testing.T) {
	seen := map[[3]string]i18n.Msg{}
	var check func(bs []defButton)
	check = func(bs []defButton) {
		for _, b := range bs {
			for kind, m := range map[string]i18n.Msg{"text": b.Text, "tip": b.Tip} {
				k := [3]string{kind, english(m), linesKey(b.Command)}
				if o, ok := seen[k]; ok && o != m && m != "" {
					t.Errorf("%q and %q for %q", o, m, k[2])
				}
				seen[k] = m
			}
			if s := english(b.Text) + english(b.Tip); strings.ContainsRune(s, '\x04') {
				t.Errorf("the context is a part of %q", s)
			}
			check(b.Menu)
		}
	}
	check(filesBar())
	check(viewBar())
	check(toolsBar())
}

// TestDefaultToolbarsTranslated: buttons, tips and menus of the default
// toolbars, also those that do not fit, have no English text left; the
// texts of the toolbars themselves stay English.
func TestDefaultToolbarsTranslated(t *testing.T) {
	d := toolbarDriver(t, "")
	useLanguage(t, i18n.PseudoTag)
	d.frame()
	u, x := d.u, d.u.toolbarTarget()
	texts, menus, tips := 0, 0, 0
	for i := range u.toolbars {
		name := u.toolbars[i].def.Name
		for k, b := range u.toolbarItems(i, x) {
			def := u.toolbars[i].def.Buttons[k]
			if b.Separator {
				continue
			}
			if b.Text != "" {
				texts++
				if !isPseudo(b.Text) {
					t.Errorf("%s: %q is not translated", name, b.Text)
				}
			}
			if !strings.HasPrefix(b.Tip, "[") {
				t.Errorf("%s: tip %q is not translated", name, b.Tip)
			}
			if def.Menu == nil {
				continue
			}
			u.toolbarMenu(&u.toolbars[i], i, k, x, image.Rect(0, 0, 10, 10))
			menus += checkPseudo(t, name+" "+def.label(), u.menu.Menu(0).Items)
			u.menu.Close()
		}
		more := d.moreItems(i)
		if n := checkPseudo(t, name+" more", more); n < 5 {
			t.Errorf("%s: only %d items in the more menu", name, n)
		}
		tips += checkTipsPseudo(t, name, more)
	}
	if texts != 5 || menus < 90 || tips < 10 {
		t.Errorf("%d texts, %d menu items, %d tips", texts, menus, tips)
	}
	if got := u.toolbars[0].def.Buttons[0].Text; got != "Copy" {
		t.Errorf("the button itself says %q", got)
	}
}

// TestDefaultToolbarsGerman: the words with several meanings, and a change
// of the language in the open window.
func TestDefaultToolbarsGerman(t *testing.T) {
	d := toolbarDriver(t, "")
	useLanguage(t, "de")
	d.frame()
	u, x := d.u, d.u.toolbarTarget()
	if b := u.toolbarItems(0, x)[0]; b.Text != "Kopieren" || !strings.HasPrefix(b.Tip, "In den anderen Lister kopieren") {
		t.Errorf("Copy: %q, tip %q", b.Text, b.Tip)
	}
	// Without a tip of its own a button shows its text there.
	if b := u.toolbarItems(0, x)[d.toolIndex("Rename")]; b.Text != "Umbenennen" || b.Tip != "Umbenennen (F2)" {
		t.Errorf("Rename: %q, tip %q", b.Text, b.Tip)
	}
	for tip, want := range map[string][]string{
		"Select": {"Alle", "Keine", "Umkehren"},
		"Go to":  {"Dieser PC", "Papierkorb", "Persönlicher Ordner", "AppData"},
		"View":   {"Details", "Power", "Liste", "Mittelgroße Icons"},
	} {
		d.openDefault(tip)
		got := slices.DeleteFunc(d.menuLabels(0), func(s string) bool { return s == "-" })
		if !slices.Equal(got[:len(want)], want) {
			t.Errorf("%s: %q, want %q", tip, got[:len(want)], want)
		}
		u.menu.Close()
		d.frame()
	}
	// The menu itself: in German the button may not fit any more.
	bar, k := d.toolAt("Tabs")
	u.toolbarMenu(&u.toolbars[bar], bar, k, x, image.Rect(0, 0, 10, 10))
	i := slices.Index(d.menuLabels(0), "Sperren")
	if i < 0 {
		t.Fatalf("no lock in %q", d.menuLabels(0))
	}
	if got, want := itemLabels(u.menu.Menu(0).Items[i].Sub.Items), []string{"Aus", "Gesperrt", "Gesperrt, Ordnerwechsel erlaubt"}; !slices.Equal(got, want) {
		t.Errorf("lock: %q", got)
	}
	u.menu.Close()
	d.frame()

	useLanguage(t, "en")
	if b := u.toolbarItems(0, x)[0]; b.Text != "Copy" || !strings.HasPrefix(b.Tip, "Copy to the other lister") {
		t.Errorf("back in English: %q, tip %q", b.Text, b.Tip)
	}
}

// TestOwnToolbarTexts: only what a default button says for its command is
// translated, text and tip each for itself.
func TestOwnToolbarTexts(t *testing.T) {
	useLanguage(t, "de")
	copyCmd, own := cmdLines{"Copy"}, cmdLines{"CreateFolder NAME=x"}
	entry := func(line string) []toolButton {
		return []toolButton{{Separator: true}, {Text: "Mine", Command: cmdLines{line}}}
	}
	for name, c := range map[string]struct {
		b                toolButton
		text, tip, label string
	}{
		"default":            {toolButton{Text: "Copy", Tip: "Copy to the other lister", Command: copyCmd}, "Kopieren", "In den anderen Lister kopieren", "Kopieren"},
		"own text":           {toolButton{Text: "Copy it", Tip: "Copy to the other lister", Command: copyCmd}, "Copy it", "In den anderen Lister kopieren", "Copy it"},
		"own tip":            {toolButton{Text: "Copy", Tip: "Hello", Command: copyCmd}, "Kopieren", "Hello", "Kopieren"},
		"own command":        {toolButton{Text: "Copy", Tip: "Copy to the other lister", Command: own}, "Copy", "Copy to the other lister", "Copy"},
		"more commands":      {toolButton{Text: "Copy", Command: cmdLines{"Copy", "Undo"}}, "Copy", "", "Copy"},
		"tip only":           {toolButton{Tip: "Undo", Command: cmdLines{"Undo"}}, "", "Rückgängig", "Rückgängig"},
		"default menu":       {toolButton{Tip: "View", Menu: entry("Set VIEW=power")}, "", "Ansicht", "Ansicht"},
		"default submenu":    {toolButton{Text: "Sort by", Menu: entry("Set SORT=size")}, "Sortieren nach", "", "Sortieren nach"},
		"own menu":           {toolButton{Text: "Sort by", Menu: entry("CreateFolder NAME=x")}, "Sort by", "", "Sort by"},
		"own menu, tip":      {toolButton{Tip: "View", Menu: entry("CreateFolder NAME=x")}, "", "View", "View"},
		"menu of separators": {toolButton{Text: "Sort by", Menu: []toolButton{{Separator: true}}}, "Sort by", "", "Sort by"},
		"nameless menu":      {toolButton{Icon: "tabler:star", Menu: entry("Undo")}, "", "", "Menü"},
		"nameless command":   {toolButton{Icon: "tabler:star", Command: own}, "", "", "CreateFolder NAME=x"},
		"nameless split":     {toolButton{Icon: "tabler:star", Command: own, Menu: entry("Undo")}, "", "", "CreateFolder NAME=x"},
	} {
		if text, tip, label := shownText(c.b), shownTip(c.b), shownLabel(c.b); text != c.text || tip != c.tip || label != c.label {
			t.Errorf("%s: %q, %q, %q, want %q, %q, %q", name, text, tip, label, c.text, c.tip, c.label)
		}
	}
	useLanguage(t, "en")
	for _, b := range []toolButton{{Icon: "x", Menu: entry("Undo")}, {Text: "Copy", Command: copyCmd}, {Tip: "View", Menu: entry("Undo")}} {
		if got := shownLabel(b); got != b.label() {
			t.Errorf("English: %q, want %q", got, b.label())
		}
	}
}

// TestToolbarFileStaysEnglish: in German a changed toolbar is saved with
// its English texts, the others as references to the default ones.
func TestToolbarFileStaysEnglish(t *testing.T) {
	d := toolPanelDriver(t, "")
	useLanguage(t, "de")
	d.frame()
	st := &d.u.toolbarsState
	st.bars[1].buttons = slices.Clone(st.bars[1].buttons[1:])
	d.u.toolStructChanged()
	d.frame()
	bars := savedBars(t, d.u)
	if !refersTo(bars[0], "files") || !refersTo(bars[2], "tools") {
		t.Errorf("saved as %s, %s", bars[0], bars[2])
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, toolbarsFile))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, `"Calculate folder sizes"`) || strings.Contains(s, "Ordner") {
		t.Errorf("saved:\n%s", s)
	}
}

// TestToolbarNoticeGerman: the tip of a button that leads to a newer
// release says so in the language of the interface.
func TestToolbarNoticeGerman(t *testing.T) {
	updateServer(t, false, nil)
	d := toolbarDriver(t, "")
	t.Cleanup(func() { d.u.upd.close() })
	useLanguage(t, "de")
	d.u.startUpdateCheck(true)
	d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
	bar, k := d.toolAt("Settings")
	if tip := d.u.toolbarItems(bar, d.u.toolbarTarget())[k].Tip; !strings.HasPrefix(tip, "Einstellungen") || !strings.HasSuffix(tip, " – DuxNav "+testNewer+" ist verfügbar") {
		t.Errorf("tip %q", tip)
	}
}

// TestRemoveDefaultButtonGerman: the question names the button as the
// toolbar shows it.
func TestRemoveDefaultButtonGerman(t *testing.T) {
	d := toolPanelDriver(t, "")
	useLanguage(t, "de")
	for text, want := range map[string]string{
		"New Folder": "Knopf „Neuer Ordner“ entfernen?",
		"Rename":     "Menü „Umbenennen“ mit 2 Einträgen entfernen?",
	} {
		d.u.removeToolButton(toolRow{bar: 0, button: d.toolIndex(text)})
		d.dialogText(want)
		d.closeDialog()
	}
}

// TestContextMenuDefaultEntry: an entry of a default toolbar in the context
// menu is shown as there, one of the user stays as it is.
func TestContextMenuDefaultEntry(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Copy", "tip": "Copy to the other lister", "command": "Copy"},
		{"text": "Copy", "tip": "Mine", "command": "CreateFolder NAME=x"},
		{"text": "More", "menu": [{"text": "Back", "tip": "Undo", "command": "Undo"}]}]}`, "a.txt")
	useLanguage(t, "de")
	d.ctxMenuOn("a.txt")
	var got []string
	for _, it := range d.u.menu.Menu(0).Items {
		if it.Label == "More" {
			if sub := it.Sub.Items[0]; sub.Label != "Back" || sub.Tip != "Rückgängig" {
				t.Errorf("in the submenu: %q, tip %q", sub.Label, sub.Tip)
			}
			got = append(got, it.Label)
		}
		if it.Tip == "Mine" || it.Tip == "In den anderen Lister kopieren" {
			got = append(got, it.Label+"|"+it.Tip)
		}
	}
	if want := []string{"Kopieren|In den anderen Lister kopieren", "Copy|Mine", "More"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

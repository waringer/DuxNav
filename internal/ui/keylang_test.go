package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
)

// keysBad has an entry with each error a key or a click can have.
const keysBad = `{"version": 1,
	"list": {"Ctrl+E": "Set TREE=toggle", "F8": null, "F12": null, "Ctrl+Q": "Foo", "": "Go UP", "++Q": "Go UP", "Hyper+Q": "Go UP",
		"Ctrl+Ctrl+Q": "Go UP", "Ctrl+": "Go UP", "Ctrl+Alt": "Go UP", "Ctrl+Foo": "Go UP", "Q": "Go UP", "Esc": "Go UP",
		"Ctrl+J": "Go UP", "ctrl+j": "Go UP", "Tab MiddleClick": "Go UP", "Nowhere Click": "Go UP", "Tab Triple Click": "Go UP"},
	"keys": {"Up": "Keymap EDIT", "Ctrl+D": "Go UP"},
	"menus": {"Left": "Toolbars EDIT", "Ctrl+D": "Go UP"},
	"mouse": {"Tab": {"Click": "Go UP", "Ctrl+MiddleClick": "Go UP", "Triple": "Go UP"}, "ListEntry": {"Click": "Go UP"},
		"TreeBackground": {"Click": "Go UP"}, "Nowhere": {"Click": "Go UP"}, "Up": {"Ctrl+Up": "Go UP"}, "Back": {"RightClick": null}}}`

// keyPageTexts are the texts of the pages "Keyboard" and "Mouse" in the
// language tag: titles, rows, buttons, menus, hints and the reasons why
// something typed or recorded cannot be used.
func keyPageTexts(t *testing.T, tag string) []asked {
	d := keyPanelDriver(t, keysBad)
	u, p := d.u, &d.u.keyPanel
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.speak(tag)
	d.wider, d.taller = 600, 6000
	a := &asker{d: d}
	add := func(what string, lines ...string) {
		q := asked{name: what}
		q.dlg.Text = strings.Join(lines, "\n")
		a.all = append(a.all, q)
	}
	menu := func(what string, open func()) {
		open()
		d.frame()
		var ls []string
		for _, it := range u.menu.Menu(0).Items {
			ls = append(ls, it.Label+" | "+it.Shortcut)
		}
		u.menu.Close()
		d.frame()
		add(what, ls...)
	}
	cursor := func(line string) keyRow {
		for i, k := range p.shown {
			if p.rows[k].line == line && p.rows[k].source == keySrcDefault {
				p.setCursor(i)
				d.frame()
				return p.rows[k]
			}
		}
		t.Fatalf("no row of %q", line)
		return keyRow{}
	}
	hint := func(what string) { add(what, u.keyPanelHint()) }
	record := func(what, line string, adding bool, f func(string)) {
		p.target = cursor(line)
		u.startCapture(adding)
		hint(what)
		f(what)
		p.mode, p.clickWait = keyView, false
	}
	type typed struct{ key, line string }
	edit := func(what, line string, ts ...typed) {
		for _, x := range ts {
			u.startRowEdit(d.gtx(), cursor(line), keyColKey)
			d.frame()
			if x.key != "" {
				p.edit.key = strings.TrimPrefix(x.key, "=")
			}
			if x.line != "" {
				p.edit.line = strings.TrimPrefix(x.line, "=")
			}
			u.commitRow(d.gtx(), 0)
			if !p.edit.on {
				t.Fatalf("%s: %+v is taken", what, x)
			}
			add(fmt.Sprintf("%s %q %q", what, x.key, x.line), p.list.RenameError())
			u.cancelRowEdit()
			d.frame()
		}
	}

	d.openPanel()
	page := func(what string) {
		var ls []string
		for _, c := range p.list.Columns {
			ls = append(ls, c.Title)
		}
		add(what+" titles", ls...)
		ls = nil
		for i := range p.shown {
			var cs []string
			for j := range p.list.Columns {
				cs = append(cs, p.cellOf(u.th, i, j).Text)
			}
			ls = append(ls, strings.Join(cs, " | "))
		}
		add(what+" rows", ls...)
		ls = nil
		d.frame()
		for _, x := range d.drawn() {
			ls = append(ls, x.text)
		}
		add(what+" drawn", ls[max(len(ls)-8, 0):]...)
		menu(what+" menu", func() { u.keyContextMenu(image.Pt(300, 300)) })
		menu(what+" free menu", func() { u.keyFreeMenu(image.Pt(300, 300)) })
		menu(what+" areas", func() { u.areaMenu(d.gtx(), image.Pt(300, 300)) })
		hint(what + " hint")
		add(what+" status", u.keyPanelStatus())
	}
	page("keyboard")
	press := func(n key.Name, m key.Modifiers) {
		u.keyRecorded(d.gtx(), key.Event{Name: n, Modifiers: m, State: key.Press})
	}
	record("change key", "Focus PATH", false, func(what string) {
		press("J", 0)
		hint(what + " J")
		press("J", key.ModSuper)
		hint(what + " Win+J")
		press("C", key.ModCtrl)
		hint(what + " Ctrl+C")
	})
	record("add key", "Focus PATH", true, func(string) {})
	edit("key", "Focus PATH", typed{key: "="}, typed{key: "Ctrl+Foo"}, typed{key: "Foo+J"}, typed{key: "Ctrl+Ctrl+J"}, typed{key: "Ctrl+"},
		typed{key: "Ctrl+Alt"}, typed{key: "J"}, typed{key: "Esc"}, typed{key: "Ctrl+C"}, typed{key: "Tab MiddleClick"}, typed{line: "="}, typed{line: "Foo"})
	edit("key of the page", "Keymap EDIT", typed{line: "Go UP"}, typed{key: "Up"})
	edit("key of the menus", "Toolbars EDIT", typed{line: "Go UP"}, typed{key: "Left"})

	u.switchPage(d.gtx(), pageMouse)
	d.settleFocus()
	page("mouse")
	record("change click", "Tab CLOSE", false, func(what string) {
		press("J", 0)
		hint(what + " J")
		p.clickWait = true
		hint(what + " waits")
		p.clickWait = false
		u.clickRecorded(d.gtx(), "Click", key.ModCtrl)
		hint(what + " Ctrl+Click")
		u.clickRecorded(d.gtx(), "RightClick", 0)
		hint(what + " RightClick")
		d.frame()
		d.frame()
		var ls []string
		for _, x := range d.drawn() {
			ls = append(ls, x.text)
		}
		add(what+" drawn", ls[max(len(ls)-4, 0):]...)
	})
	record("add click", "Tab CLOSE", true, func(what string) {
		p.target.target = "TreeBackground"
		u.clickRecorded(d.gtx(), "Click", 0)
		hint(what + " Click")
	})
	edit("click", "Tab CLOSE", typed{key: "="}, typed{key: "Triple click"}, typed{key: "Foo+Right click"}, typed{key: "Click"}, typed{key: "Right click"})

	u.keymapState.exists, u.keymapState.plain = true, false
	u.keymapState.errs = map[string]map[string]error{"list": {"Q": fmt.Errorf("x")}}
	hint("comments, one error")
	return a.all
}

// TestKeyPagesEnglish: the English texts are as before they could be
// translated.
func TestKeyPagesEnglish(t *testing.T) {
	checkGolden(t, "keys-en.txt", keyPageTexts(t, i18n.English))
}

// TestKeyPagesGerman: the German texts, as they are to be read.
func TestKeyPagesGerman(t *testing.T) {
	checkGolden(t, "keys-de.txt", keyPageTexts(t, "de"))
}

// shownPart reports whether s, a key or click as shown, is translated:
// letters, digits, signs and F keys have no name.
func shownPart(s string) bool {
	for k := range strings.SplitSeq(s, "+") {
		if !isPseudo(k) && utf8.RuneCountInString(k) > 1 && strings.Trim(strings.TrimPrefix(k, "F"), "0123456789") != "" {
			return false
		}
	}
	return true
}

// TestKeyPagesTranslated: every text of the pages is translated, except
// commands, names of the file and entries as written there.
func TestKeyPagesTranslated(t *testing.T) {
	foreign := []string{"", "J", "[", "keymap.json", "Nowhere", ":", `unknown command "Foo" at 1`, `: unknown command "Foo" at 1`,
		"Up", "Keymap EDIT", "F8", "Set TREE=toggle", "Click", "Ctrl+Up", "Go UP", "+", ".", "J .", "+."}
	seen := 0
	for _, q := range keyPageTexts(t, i18n.PseudoTag) {
		rows := strings.HasSuffix(q.name, "rows")
		for line := range strings.SplitSeq(q.dlg.Text, "\n") {
			seen++
			parts := strings.Split(line, " | ")
			if len(parts) == 2 && !shownPart(parts[1]) {
				t.Errorf("%s: key %q", q.name, parts[1])
			}
			if rows {
				if !strings.Contains(parts[3], ": ") && !shownPart(parts[1]) {
					t.Errorf("%s: key %q of %q", q.name, parts[1], line)
				}
				parts = []string{parts[0], "", parts[3]}
			}
			for i, s := range parts {
				if rest := untranslated(s); (rows || i == 0) && !slices.Contains(foreign, rest) {
					t.Errorf("%s: %q of %q is not translated", q.name, rest, line)
				}
			}
		}
	}
	if seen < 250 {
		t.Errorf("only %d lines", seen)
	}
}

// TestShownKeysRead: every default key and click is read as shown and as in
// the file, in each language; the file takes the English names only.
func TestShownKeysRead(t *testing.T) {
	for _, tag := range []string{i18n.English, "de", i18n.PseudoTag} {
		useLanguage(t, tag)
		for _, sec := range keymapSections {
			for _, b := range sectionDefaults(sec) {
				c := keyCombo{b.name, b.mods}
				if sec == "mouse" {
					target, _ := splitGesture(b.name)
					for _, s := range []string{clickLabel(c), clickEnglish(c), strings.ToUpper(clickLabel(c)), strings.ReplaceAll(clickLabel(c), " ", "")} {
						if got, err := parseClick(target, s); err != nil || got != c {
							t.Errorf("%s: %q gives %v, %v", tag, s, got, err)
						}
					}
					continue
				}
				for _, s := range []string{b.shown(), b.label(), strings.ToLower(b.shown())} {
					if got, err := parseShownKey(s); err != nil || !slices.Contains(got, c) {
						t.Errorf("%s: %q gives %v, %v", tag, s, got, err)
					}
				}
			}
		}
		letters := map[key.Name]bool{}
		for _, sec := range pageSections[pageKeys] {
			letters[areaLetter(sec)] = true
		}
		if tag != i18n.PseudoTag && len(letters) != len(pageSections[pageKeys]) {
			t.Errorf("%s: letters of the areas %v", tag, letters)
		}
	}
	useLanguage(t, "de")
	for s, want := range map[string]keyCombo{"Strg++": {"+", key.ModCtrl}, "strg+bild auf": {key.NamePageUp, key.ModCtrl}, "Umschalt+Ctrl+Entf": {key.NameDeleteForward, key.ModCtrl | key.ModShift}} {
		if got, err := parseShownKey(s); err != nil || !slices.Contains(got, want) {
			t.Errorf("%q gives %v, %v", s, got, err)
		}
		if got, err := parseKey(s); err == nil {
			t.Errorf("the file takes %q as %v", s, got)
		}
	}
	if got, err := parseKey("Tab Mittelklick"); err == nil {
		t.Errorf("the file takes a German click as %v", got)
	}
}

// TestKeyPagesWriteEnglish: what is typed in German or English ends as the
// same keymap.json; the cursor goes to the row that was changed.
func TestKeyPagesWriteEnglish(t *testing.T) {
	saved := map[string]string{}
	for _, c := range []struct{ tag, area, f8, target, click, k1, k2, c1 string }{
		{i18n.English, "List", "F8", "Tab", "Middle click", "Ctrl+Alt+PgUp", "Ctrl+Alt+U", "Ctrl+Middle click"},
		{"de", "Liste", "F8", "Tab", "Mittelklick", "Strg+Alt+Bild auf", "Ctrl+Alt+U", "Strg+Mittelklick"},
	} {
		d := keyPanelDriver(t, `{"version": 1}`)
		d.speak(c.tag)
		u, p := d.u, &d.u.keyPanel
		at := func(what, k string) {
			t.Helper()
			if r, _ := p.cursorRow(); r.key != k {
				t.Errorf("%s: %s: cursor on %q, want %q", c.tag, what, r.key, k)
			}
		}
		edit := func(area, k, to string) {
			t.Helper()
			d.cursorTo(area, k, keySrcDefault)
			u.startRowEdit(d.gtx(), p.rows[p.shown[p.cursor]], keyColKey)
			d.settleFocus()
			d.editLine(to)
			if p.edit.on {
				t.Fatalf("%s: %q: %s", c.tag, to, p.list.RenameError())
			}
		}
		d.openPanel()
		edit(c.area, c.f8, c.k1)
		at("changed", c.k1)
		edit(c.area, "F9", c.k2)
		d.cursorTo(c.area, "F5", keySrcDefault)
		u.keyPanelAction(d.gtx(), keyActRemove)
		d.frame()
		at("removed", "F5")
		if r, _ := p.cursorRow(); r.source != keySrcRemoved {
			t.Errorf("%s: cursor on source %d", c.tag, r.source)
		}
		d.cursorTo(c.area, "F3", keySrcDefault)
		u.keyPanelAction(d.gtx(), keyActRemove)
		u.keyPanelAction(d.gtx(), keyActReset)
		d.frame()
		at("reset", "F3")
		u.switchPage(d.gtx(), pageMouse)
		d.settleFocus()
		edit(c.target, c.click, c.c1)
		at("click", c.c1)
		saved[c.tag] = fmt.Sprintf("%s", savedKeymap(t, u))
	}
	if saved["de"] != saved[i18n.English] || !strings.Contains(saved["de"], "Ctrl+Alt+PgUp") || !strings.Contains(saved["de"], "Ctrl+MiddleClick") {
		t.Errorf("saved\n%s\n%s", saved["de"], saved[i18n.English])
	}
}

// TestKeyErrorsBothLanguages: German names in the file are errors; the page
// tells it in German, the dialog, the log and the schema in English.
func TestKeyErrorsBothLanguages(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Strg+Q": "Go UP"}, "mouse": {"Tab": {"Click": "Go UP"}, "TreeBackground": {"Click": "Go UP"}}}`)
	d.speak("de")
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openPanel()
	if i := shownIndex(d.u, "Liste", "Strg+Q"); i < 0 || panelRows(d.u)[i].cell(3) != "Fehler: unbekannte Zusatztaste „Strg“" {
		t.Errorf("row %d", i)
		if i >= 0 {
			t.Errorf("source %q", panelRows(d.u)[i].cell(3))
		}
	}
	if s := mouseSchema(nil).Properties["TreeFolder"].Description; !strings.HasPrefix(s, "Tree folder. Possible: Click, Double click") {
		t.Errorf("schema %q", s)
	}
	_, st, _ := loadKeymap() // read while the interface is German
	got := strings.Join(st.problems(), "\n")
	for _, want := range []string{`list "Strg+Q": unknown modifier "Strg"`, "Click on Tab is fixed (select, drag)", "Click on Tree background cannot be bound (possible: Middle click, Right"} {
		if !strings.Contains(got, want) {
			t.Errorf("the dialog lacks %q:\n%s", want, got)
		}
	}
}

// TestKeyPageSwitchLanguage: filter, sorting, cursor, what is being typed
// and the key being recorded stay when the language changes.
func TestKeyPageSwitchLanguage(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.keyPanel
	d.openPanel()
	p.filter.Set("ctrl")
	p.refilter()
	p.sortCol = keyColCommand
	p.sortRows()
	p.refilter()
	d.cursorTo("List", "Ctrl+Ins", keySrcDefault)
	n := len(p.shown)
	check := func(tag, area, k, title string) {
		t.Helper()
		d.speak(tag)
		if r, _ := p.cursorRow(); r.area != area || r.key != k || len(p.shown) != n || p.sortCol != keyColCommand || p.list.Columns[1].Title != title || p.other.list.Columns[1].Title != i18n.T("Click") {
			t.Errorf("%s: cursor on %s %s, %d of %d rows, titles %+v", tag, r.area, r.key, len(p.shown), n, p.list.Columns)
		}
	}
	check("de", "Liste", "Strg+Einfg", "Taste")
	check(i18n.English, "List", "Ctrl+Ins", "Key")

	edit := func() {
		r, _ := p.cursorRow()
		u.startRowEdit(d.gtx(), r, keyColKey)
		d.settleFocus()
	}
	edit()
	d.speak("de")
	if s, _ := p.list.RenameText(); !p.edit.on || s != "Strg+Einfg" {
		t.Errorf("the untouched key is %q, editing %v", s, p.edit.on)
	}
	d.speak(i18n.English)
	d.setText("Ctrl+Alt+J")
	d.speak("de")
	if s, _ := p.list.RenameText(); !p.edit.on || s != "Ctrl+Alt+J" {
		t.Errorf("the typed key is %q, editing %v", s, p.edit.on)
	}
	u.cancelRowEdit()
	d.frame()
	r, _ := p.cursorRow()
	u.startRowEdit(d.gtx(), r, keyColCommand)
	d.settleFocus()
	d.speak(i18n.English) // the key is not in the editor
	if p.edit.key != "Ctrl+Ins" {
		t.Errorf("the key beside the command is %q", p.edit.key)
	}
	u.cancelRowEdit()
	d.speak("de")

	p.target, _ = p.cursorRow()
	u.startCapture(false)
	d.speak(i18n.English)
	if h := u.keyPanelHint(); !strings.Contains(h, "(List)") || !strings.Contains(h, "Now: Ctrl+Ins") {
		t.Errorf("recording: %q", h)
	}
	p.mode = keyView

	u.switchPage(d.gtx(), pageMouse)
	d.cursorTo("Up ↑", "Click", keySrcDefault)
	u.switchPage(d.gtx(), pageKeys)
	d.speak("de")
	u.switchPage(d.gtx(), pageMouse)
	d.settleFocus()
	if r, _ := p.cursorRow(); r.area != "Übergeordnet ↑" || r.key != "Klick" || p.list.Columns[1].Title != "Klick" {
		t.Errorf("the other page: cursor on %s %s, title %q", r.area, r.key, p.list.Columns[1].Title)
	}
	d.speak(i18n.English)
	if a, b := p.list.Columns[1].Title, p.other.list.Columns[1].Title; a != "Click" || b != "Key" {
		t.Errorf("titles %q and %q", a, b)
	}
	d.speak("de")
	for i, k := range p.shown[1:] { // Ü beside U, not after Z
		if a, b := p.rows[p.shown[i]].area, p.rows[k].area; a == "Vorwärts →" && b == "Übergeordnet ↑" || a == "Zurück ←" && b == "Übergeordnet ↑" {
			t.Errorf("%s after %s", b, a)
		}
	}
}

// TestKeyFilterBothLanguages: the filter and the search of the settings find
// a row by the text shown and by the English one.
func TestKeyFilterBothLanguages(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"F8": null}}`)
	d.speak("de")
	p := &d.u.keyPanel
	d.openPanel()
	find := func(q string) (rows []string) {
		p.filter.Set(q)
		p.refilter()
		for _, r := range panelRows(d.u) {
			rows = append(rows, r.sec+" "+r.name())
		}
		return rows
	}
	same := func(a, b string) {
		t.Helper()
		if x, y := find(a), find(b); len(x) == 0 || !slices.Equal(x, y) {
			t.Errorf("%q finds %q, %q finds %q", a, x, b, y)
		}
	}
	same("strg+", "ctrl+")
	same("entfernt", "removed")
	same("bild auf", "pgup")
	d.u.switchPage(d.gtx(), pageMouse)
	d.settleFocus()
	same("mittelklick", "middle click")
	same("listeneintrag", "list entry")
}

// TestKeyPagesFit: at the default width no default key, area or button is
// cut off, and the status does not run into the buttons.
func TestKeyPagesFit(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	d.openPanel()
	for _, tag := range []string{i18n.English, "de"} {
		d.speak(tag)
		for page, labels := range map[int][]i18n.Msg{pageKeys: keyPanelButtons[:], pageMouse: mousePanelButtons[:]} {
			d.u.switchPage(d.gtx(), page)
			d.settleFocus()
			p, th, gtx := &d.u.keyPanel, d.u.th, d.gtx()
			for _, r := range p.rows {
				for j := range 2 {
					if w, room := th.TextWidth(gtx, r.cell(j)), int(p.list.Columns[j].Width); w > room {
						t.Errorf("%s: %q takes %d of %d", tag, r.cell(j), w, room)
					}
				}
			}
			var status, first image.Rectangle
			for _, x := range d.drawn() {
				switch x.text {
				case d.u.keyPanelStatus():
					status = x.at
				case i18n.T(labels[0]):
					first = x.at
				}
			}
			if status.Empty() || first.Empty() || status.Max.X > first.Min.X {
				t.Errorf("%s: status %v, first button %v", tag, status, first)
			}
		}
	}
}

// TestKeyAddClickGerman: the menu of the targets for a new click, from the
// row and from the free area, and what it asks then are German.
func TestKeyAddClickGerman(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	d.speak("de")
	d.openPanel()
	u, p := d.u, &d.u.keyPanel
	u.switchPage(d.gtx(), pageMouse)
	d.settleFocus()
	pick := func(what string) {
		t.Helper()
		u.menuActs[menuItem(t, u.menu.Menu(0).Items, "Favoriten ★").ID](layout.Context{})
		u.menu.Close()
		if h := u.keyPanelHint(); !strings.Contains(h, "einen Klick auf Favoriten ★ hinzuzufügen") {
			t.Errorf("%s: %q", what, h)
		}
		p.mode = keyView
		d.frame()
	}
	u.keyPanelAction(d.gtx(), keyActAdd)
	pick("row")
	u.keyFreeMenu(image.Pt(300, 300))
	u.menuActs[menuItem(t, u.menu.Menu(0).Items, "Hinzufügen").ID](layout.Context{})
	pick("free area")
}

// TestKeysNamedTheSame: an own translation may name two keys the same. A change
// of the command keeps the key, and a typed name is always the same key.
func TestKeysNamedTheSame(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.keyPanel
	t.Cleanup(func() { ownLanguages = nil })
	names := ""
	for _, k := range []string{"Ins", "Del", "Home", "End", "Up", "Down"} {
		names += "\nmsgctxt \"key\"\nmsgid \"" + k + "\"\nmsgstr \"Taste\"\n"
	}
	ownLanguages = i18n.Files{"de": {Name: "lang/de.po", Data: []byte(poFile() + names)}}
	d.speak("de")
	first, _ := shownKey("Taste")
	for range 50 {
		if ks, _ := shownKey("taste"); !slices.Equal(ks, first) {
			t.Fatalf("%q, then %q", first, ks)
		}
	}
	d.openPanel()
	for i, k := range p.shown {
		if r := p.rows[k]; r.sec == "list" && r.name() == "Del" {
			p.setCursor(i)
		}
	}
	r, _ := p.cursorRow()
	if r.key != "Taste" || first[0] == r.combo.name {
		t.Fatalf("row %q %q; typed it is %q", r.name(), r.key, first)
	}
	u.startRowEdit(d.gtx(), r, keyColCommand)
	d.settleFocus()
	d.editLine("Go UP")
	got := savedSection(t, u, "list")
	if len(got) != 1 || got["Del"] == nil || *got["Del"] != "Go UP" {
		t.Errorf("saved %v", got)
	}
}

package ui

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// keySource is where a key in the key panel comes from.
type keySource uint8

const (
	keySrcDefault keySource = iota
	keySrcFile              // set or changed in keymap.json
	keySrcRemoved           // a default key removed with null
	keySrcError             // an entry of keymap.json that is skipped
	keySrcNew               // a key being added, until its command line is given
)

// keySourceNames are the sources as the column Source shows them; that of
// keySrcFile is the name of the file.
var keySourceNames = [...]i18n.Msg{keySrcDefault: "default", keySrcRemoved: "removed", keySrcError: "error", keySrcNew: "new"}

// keyRow is a row of the key panel. area and key are shown, in the language
// of the interface; name and sec tell the rows apart.
type keyRow struct {
	area   string    // "List", "Tree", "Keys", "Menus"; a click's target as shown ("List entry")
	key    string    // as in menus ("Ctrl+Middle click"), or as written for an error
	line   string    // the command line
	source keySource // keySrc…
	err    error     // why an entry is skipped
	sec    string    // the section of keymap.json (keymapSections)
	target string    // section "mouse": the target as in keymap.json ("ListEntry")
	combo  keyCombo  // the key; zero for an error entry whose key cannot be read
	entry  string    // keySrcError: the key as written in keymap.json (flat for clicks)
}

// rowLabels returns the area and key texts of key c of section sec.
func rowLabels(sec string, c keyCombo) (area, key string) {
	if sec == "mouse" {
		t, _ := splitGesture(c.name)
		return targetLabel(t, i18n.T), clickLabel(c)
	}
	return areaOf(sec), comboShown(c)
}

// comboShown is key c as shown, e.g. "Ctrl+Del".
func comboShown(c keyCombo) string { return binding{name: c.name, mods: c.mods}.shown() }

// comboText names key c of section sec in a message: "Ctrl+Q", or
// "Middle click on Tab".
func comboText(sec string, c keyCombo) string {
	if area, k := rowLabels(sec, c); sec == "mouse" {
		return i18n.Tf("%s on %s", k, area)
	}
	return comboShown(c)
}

// name names the key of r within its section in every language: as in
// keymap.json, as written there for an error.
func (r keyRow) name() string {
	if r.source == keySrcError {
		return r.entry
	}
	return comboLabel(r.combo)
}

// sameKey reports whether r and o are rows of the same key.
func (r keyRow) sameKey(o keyRow) bool { return r.sec == o.sec && r.name() == o.name() }

// cell returns the text of column j as shown.
func (r keyRow) cell(j int) string {
	switch j {
	case 0:
		return r.area
	case 1:
		return r.key
	case 2:
		return r.line
	}
	return r.sourceText(i18n.T, i18n.ErrText)
}

// english returns the text of column j in English.
func (r keyRow) english(j int) string {
	switch j {
	case 0:
		if r.sec == "mouse" {
			return targetLabel(r.target, english)
		}
		return english(areaName(r.sec))
	case 1:
		switch {
		case r.source == keySrcError:
			return r.key
		case r.sec == "mouse":
			return clickEnglish(r.combo)
		}
		return comboLabel(r.combo)
	case 2:
		return r.line
	}
	return r.sourceText(english, error.Error)
}

// sourceText is the column Source in the language of text and errText.
func (r keyRow) sourceText(text func(i18n.Msg) string, errText func(error) string) string {
	if r.source == keySrcFile {
		return keymapFile
	}
	s := text(keySourceNames[r.source])
	if r.err != nil {
		return s + ": " + errText(r.err)
	}
	return s
}

// keymapRows returns the rows of the key panel: the keys in effect (km),
// the default keys removed in keymap.json and its entries with errors (st).
// Rows that read the same (Enter, keypad Enter) are shown once.
func keymapRows(km keymap, st *keymapState, page int) []keyRow {
	var rows []keyRow
	seen := map[[4]string]bool{}
	for _, sec := range pageSections[page] {
		defaults, bs := sectionDefaults(sec), *km.section(sec)
		add := func(r keyRow) {
			if r.combo.name != "" {
				r.area, r.key = rowLabels(sec, r.combo)
				if sec == "mouse" {
					r.target, _ = splitGesture(r.combo.name)
				}
			}
			if r.source == keySrcError {
				r.key = r.entry
				if sec != "mouse" {
					r.area = areaOf(sec)
				} else { // as written: by target
					r.target, r.key = splitEntry(r.entry)
					r.area = targetLabel(r.target, i18n.T)
				}
			}
			k := [4]string{r.area, r.key, r.line, r.cell(3)}
			if !seen[k] {
				seen[k] = true
				r.sec = sec
				rows = append(rows, r)
			}
		}
		entries, errs := st.entries[sec], st.errs[sec]
		own := map[keyCombo]bool{} // keys set or removed by valid entries
		var removed []keyCombo
		for _, k := range slices.Sorted(maps.Keys(entries)) {
			if errs[k] != nil {
				continue
			}
			cs, err := parseKey(k)
			if err != nil {
				continue
			}
			for _, c := range cs {
				own[c] = true
			}
			if entries[k] == nil {
				removed = append(removed, cs...)
			}
		}
		for _, b := range bs {
			src := keySrcDefault
			if own[keyCombo{b.name, b.mods}] {
				src = keySrcFile
			}
			add(keyRow{line: b.line, source: src, combo: keyCombo{b.name, b.mods}})
		}
		for _, c := range removed {
			n := len(rows)
			for _, b := range defaults {
				if b.name == c.name && b.mods == c.mods {
					add(keyRow{line: b.line, source: keySrcRemoved, combo: c})
				}
			}
			if len(rows) == n && !slices.ContainsFunc(defaults, func(b binding) bool { return b.name == c.name && b.mods == c.mods }) {
				add(keyRow{source: keySrcRemoved, combo: c})
			}
		}
		for _, k := range slices.Sorted(maps.Keys(errs)) {
			line := "null" //i18n:skip as in keymap.json
			if l := entries[k]; l != nil {
				line = *l
			}
			var c keyCombo
			if cs, err := parseKey(k); err == nil {
				c = cs[0]
			}
			add(keyRow{line: line, source: keySrcError, err: errs[k], combo: c, entry: k})
		}
	}
	return rows
}

// areaName returns the name of the area of a section of keymap.json with
// keys.
func areaName(sec string) i18n.Msg {
	switch sec {
	case "tree":
		return "area\x04Tree"
	case "keys":
		return "area\x04Keys"
	case "menus":
		return "area\x04Menus"
	}
	return "area\x04List"
}

// areaOf returns the area shown for a section of keymap.json with keys.
func areaOf(sec string) string { return i18n.T(areaName(sec)) }

// areaLetter returns the key that chooses the area of section sec: the
// first letter of its name as shown.
func areaLetter(sec string) key.Name {
	r, _ := utf8.DecodeRuneInString(areaOf(sec))
	return key.Name(strings.ToUpper(string(r)))
}

// sortRows sorts the rows by the sort column, then by area, key and command.
func (p *keyPanel) sortRows() {
	low, compare := strings.ToLower, labelOrder(i18n.Tag())
	slices.SortStableFunc(p.rows, func(a, b keyRow) int {
		c := compare(low(a.cell(p.sortCol)), low(b.cell(p.sortCol)))
		if p.sortDesc {
			c = -c
		}
		for j := 0; c == 0 && j < 4; j++ {
			c = compare(low(a.cell(j)), low(b.cell(j)))
		}
		return c
	})
	p.list.Sorts = []dwidget.SortMark{{Col: p.sortCol, Desc: p.sortDesc}}
}

// refilter shows the rows that contain the filter text in any column, as
// shown or in English, ignoring case; the cursor goes to the top.
func (p *keyPanel) refilter() {
	q := strings.ToLower(strings.TrimSpace(p.filter.Text()))
	p.shown = p.shown[:0]
	for i, r := range p.rows {
		if q == "" || keyRowMatches(r, q) {
			p.shown = append(p.shown, i)
		}
	}
	p.setCursor(0)
}

// keyRowMatches reports whether a column of r contains q (lower case), as
// shown or in English.
func keyRowMatches(r keyRow, q string) bool {
	return slices.ContainsFunc([]int{0, 1, 2, 3}, func(j int) bool {
		return strings.Contains(strings.ToLower(r.cell(j)), q) || strings.Contains(strings.ToLower(r.english(j)), q)
	})
}

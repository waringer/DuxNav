package ui

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The sources of a key in the key panel.
const (
	keySrcDefault = "default"
	keySrcFile    = "keymap.json" // set or changed in keymap.json
	keySrcRemoved = "removed"     // a default key removed with null
	keySrcError   = "error"       // an entry of keymap.json that is skipped
	keySrcNew     = "new"         // a key being added, until its command line is given
)

// keyRow is a row of the key panel.
type keyRow struct {
	area   string   // "List", "Tree", "Keys", "Menus"; a click's target as shown ("List entry")
	key    string   // as in menus ("Ctrl+Middle click"), or as written for an error
	line   string   // the command line
	source string   // keySrc…
	err    string   // why an entry is skipped
	sec    string   // the section of keymap.json (keymapSections)
	target string   // section "mouse": the target as in keymap.json ("ListEntry")
	combo  keyCombo // the key; zero for an error entry whose key cannot be read
	entry  string   // keySrcError: the key as written in keymap.json (flat for clicks)
}

// rowLabels returns the area and key texts of key c of section sec.
func rowLabels(sec string, c keyCombo) (area, key string) {
	if sec == "mouse" {
		t, _ := splitGesture(c.name)
		return targetLabel(t), clickLabel(c)
	}
	return areaOf(sec), comboLabel(c)
}

// comboText names key c of section sec in a message: "Ctrl+Q", or
// "Middle click on Tab".
func comboText(sec string, c keyCombo) string {
	if area, k := rowLabels(sec, c); sec == "mouse" {
		return k + " on " + area
	}
	return comboLabel(c)
}

// cell returns the text of column j.
func (r keyRow) cell(j int) string {
	switch j {
	case 0:
		return r.area
	case 1:
		return r.key
	case 2:
		return r.line
	}
	if r.err != "" {
		return r.source + ": " + r.err
	}
	return r.source
}

// keymapRows returns the rows of the key panel: the keys in effect (km),
// the default keys removed in keymap.json and its entries with errors (st).
// Rows that read the same (Enter, keypad Enter) are shown once.
func keymapRows(km keymap, st *keymapState, page int) []keyRow {
	var rows []keyRow
	seen := map[[5]string]bool{}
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
				r.area, r.key = areaOf(sec), r.entry
				if sec == "mouse" { // as written: by target
					r.target, r.key = splitEntry(r.entry)
					r.area = targetLabel(r.target)
				}
			}
			k := [5]string{r.area, r.key, r.line, r.source, r.err}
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
			line := "null"
			if l := entries[k]; l != nil {
				line = *l
			}
			var c keyCombo
			if cs, err := parseKey(k); err == nil {
				c = cs[0]
			}
			add(keyRow{line: line, source: keySrcError, err: errs[k].Error(), combo: c, entry: k})
		}
	}
	return rows
}

// areaOf returns the area shown for a section of keymap.json.
func areaOf(sec string) string {
	switch sec {
	case "tree":
		return "Tree"
	case "keys":
		return "Keys"
	case "menus":
		return "Menus"
	case "mouse":
		return "Mouse"
	}
	return "List"
}

// sortRows sorts the rows by the sort column, then by area, key and command.
func (p *keyPanel) sortRows() {
	low := strings.ToLower
	slices.SortStableFunc(p.rows, func(a, b keyRow) int {
		c := cmp.Compare(low(a.cell(p.sortCol)), low(b.cell(p.sortCol)))
		if p.sortDesc {
			c = -c
		}
		for j := 0; c == 0 && j < 4; j++ {
			c = cmp.Compare(low(a.cell(j)), low(b.cell(j)))
		}
		return c
	})
	p.list.Sorts = []dwidget.SortMark{{Col: p.sortCol, Desc: p.sortDesc}}
}

// refilter shows the rows that contain the filter text in any column,
// ignoring case; the cursor goes to the top.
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

// keyRowMatches reports whether a column of r contains q (lower case).
func keyRowMatches(r keyRow, q string) bool {
	return slices.ContainsFunc([]int{0, 1, 2, 3}, func(j int) bool { return strings.Contains(strings.ToLower(r.cell(j)), q) })
}

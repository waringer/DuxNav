package widget

import (
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/widget"
)

// Word keys of the edit fields. Gio moves and deletes by words that end at
// white space only; a file name like "my-file_v2.txt" is one word to it.
// Here a text is made of parts: runs of letters and digits, and runs of
// other characters except white space, which only separates them
// ("my", "-", "file", "_", "v2", ".", "txt").

// runeClass is 0 for white space, 1 for letters and digits, 2 for others.
func runeClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r):
		return 1
	}
	return 2
}

// wordStop returns where Ctrl+→ (dir > 0) or Ctrl+← (dir < 0) moves the
// caret from rune pos: forward to the start of the next part (the end of
// rs if there is none), backward to the start of the part at or before
// pos.
func wordStop(rs []rune, pos, dir int) int {
	n := len(rs)
	pos = min(max(pos, 0), n)
	if dir > 0 {
		if pos < n {
			if c := runeClass(rs[pos]); c != 0 {
				for pos < n && runeClass(rs[pos]) == c {
					pos++
				}
			}
		}
		for pos < n && runeClass(rs[pos]) == 0 {
			pos++
		}
		return pos
	}
	for pos > 0 && runeClass(rs[pos-1]) == 0 {
		pos--
	}
	if pos > 0 {
		c := runeClass(rs[pos-1])
		for pos > 0 && runeClass(rs[pos-1]) == c {
			pos--
		}
	}
	return pos
}

// wordSpan returns the part of rs at rune i, for a double click: a run of
// letters and digits, of other characters or of white space.
func wordSpan(rs []rune, i int) (lo, hi int) {
	if len(rs) == 0 {
		return 0, 0
	}
	i = min(max(i, 0), len(rs)-1)
	c := runeClass(rs[i])
	lo, hi = i, i+1
	for lo > 0 && runeClass(rs[lo-1]) == c {
		lo--
	}
	for hi < len(rs) && runeClass(rs[hi]) == c {
		hi++
	}
	return lo, hi
}

// WordFilters are the word keys of the editor with focus tag ed: Ctrl+←
// and Ctrl+→ (with Shift they select), Ctrl+Backspace and Ctrl+Delete.
// Poll them before the editor, which would handle them itself, and pass
// the keys to WordKey.
func WordFilters(ed event.Tag) []event.Filter {
	const ctrl = key.ModShortcutAlt
	return []event.Filter{
		key.Filter{Focus: ed, Name: key.NameLeftArrow, Required: ctrl, Optional: key.ModShift},
		key.Filter{Focus: ed, Name: key.NameRightArrow, Required: ctrl, Optional: key.ModShift},
		key.Filter{Focus: ed, Name: key.NameDeleteBackward, Required: ctrl},
		key.Filter{Focus: ed, Name: key.NameDeleteForward, Required: ctrl},
	}
}

// WordKey handles ke if it is one of WordFilters: it reports whether it
// did and whether the text of ed changed (the editor sends no ChangeEvent
// for it).
func WordKey(ed *widget.Editor, ke key.Event) (handled, changed bool) {
	if ke.State != key.Press || !matchesAny(WordFilters(nil), ke) {
		return false, false
	}
	rs := []rune(ed.Text())
	caret, anchor := ed.Selection()
	switch ke.Name {
	case key.NameLeftArrow, key.NameRightArrow:
		dir := 1
		if ke.Name == key.NameLeftArrow {
			dir = -1
		}
		p := wordStop(rs, caret, dir)
		if ke.Modifiers.Contain(key.ModShift) {
			ed.SetCaret(p, anchor)
		} else {
			ed.SetCaret(p, p)
		}
		return true, false
	}
	if ed.ReadOnly {
		return true, false
	}
	if caret == anchor {
		dir := 1
		if ke.Name == key.NameDeleteBackward {
			dir = -1
		}
		p := wordStop(rs, caret, dir)
		if p == caret {
			return true, false
		}
		ed.SetCaret(p, caret)
	}
	ed.Insert("") // the selection, with undo
	return true, true
}

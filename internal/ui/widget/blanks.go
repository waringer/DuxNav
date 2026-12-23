package widget

import (
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// markBlanks returns s as it is laid out with its blanks marked, and which
// of its runes are marks (theme.LayoutMarked); nil if there are none. With
// edges the blanks at the edges count (edgeBlanks), with ext those before
// the extension (extBlanks).
func markBlanks(s string, edges, ext bool) (string, []bool) {
	marks := nameBlanks(s, edges, ext)
	if marks == nil {
		return s, nil
	}
	rs := []rune(s)
	for i, m := range marks {
		if m {
			rs[i] = theme.BlankRune
		}
	}
	return string(rs), marks
}

// nameBlanks returns which runes of s are blanks to mark, as markBlanks.
func nameBlanks(s string, edges, ext bool) []bool {
	var marks []bool
	if edges {
		marks = edgeBlanks(s)
	}
	if ext {
		if from, to := extBlanks(s); from < to {
			if marks == nil {
				marks = make([]bool, utf8.RuneCountInString(s))
			}
			for i := from; i < to; i++ {
				marks[i] = true
			}
		}
	}
	return marks
}

// extBlanks returns the range of runes of s that are the blanks right
// before the extension of a file name, of a path that of its last part;
// empty if there are none. A name that starts or ends with its last dot has
// no extension, as for app.Extension.
func extBlanks(s string) (from, to int) {
	dot := strings.LastIndexByte(s, '.')
	if dot < 0 || dot == len(s)-1 || strings.IndexFunc(s[dot:], isSeparator) >= 0 {
		return 0, 0
	}
	name := s[strings.LastIndexFunc(s[:dot], isSeparator)+1 : dot]
	n := utf8.RuneCountInString(name) - utf8.RuneCountInString(strings.TrimRightFunc(name, unicode.IsSpace))
	if n == 0 {
		return 0, 0
	}
	to = utf8.RuneCountInString(s[:dot])
	return to - n, to
}

// edgeBlanks returns which runes of s are blanks at its edges, of a path at
// those of each part; nil if there are none. In a name that ends with a dot
// those before the dot count too (dotBlanks).
func edgeBlanks(s string) []bool { return blanksBetween(s, isSeparator, true) }

// textBlanks is edgeBlanks of a text that is no path: only its own edges
// count.
func textBlanks(s string) []bool { return blanksBetween(s, func(rune) bool { return false }, false) }

// lineBlanks is edgeBlanks of paths, one per line.
func lineBlanks(s string) []bool {
	return blanksBetween(s, func(r rune) bool { return r == '\n' || r == '\r' || isSeparator(r) }, true)
}

// blanksBetween returns which runes of s are blanks at the edges of its
// parts, those between the runes for which sep is; nil if there are none.
// With dots those of dotBlanks count too.
func blanksBetween(s string, sep func(rune) bool, dots bool) []bool {
	if !hasEdgeBlank(s, sep, dots) {
		return nil
	}
	rs := []rune(s)
	marks := make([]bool, len(rs))
	for start := 0; start <= len(rs); {
		end := start
		for end < len(rs) && !sep(rs[end]) {
			end++
		}
		l, r := start, end
		for l < end && unicode.IsSpace(rs[l]) {
			l++
		}
		for r > l && unicode.IsSpace(rs[r-1]) {
			r--
		}
		if l > start && l < end && unicode.IsMark(rs[l]) {
			l-- // a combining character sits on this blank
		}
		for i := start; i < end; i++ {
			if i < l || i >= r {
				marks[i] = true
			}
		}
		if dots {
			dotBlanks(rs[start:end], marks[start:end])
		}
		start = end + 1
	}
	return marks
}

// dotBlanks marks the blanks of name before a dot at its end ("name .",
// "name . ."), and those before what looks like its extension then
// ("name .txt."), which extBlanks takes for none.
func dotBlanks(name []rune, marks []bool) {
	end, dot := len(name), false
	for ; end > 0 && (name[end-1] == '.' || unicode.IsSpace(name[end-1])); end-- {
		dot = dot || name[end-1] == '.'
	}
	if !dot {
		return
	}
	for i := end; i < len(name); i++ {
		if name[i] != '.' {
			marks[i] = true
		}
	}
	i := end - 1
	for i >= 0 && name[i] != '.' {
		i--
	}
	for i--; i >= 0 && unicode.IsSpace(name[i]); i-- {
		marks[i] = true
	}
}

// layoutEditor lays ed out, with mark the blanks that marks finds in its
// text (nameBlanks, edgeBlanks, textBlanks, lineBlanks) marked as in a cell with
// MarkBlanks.
func layoutEditor(gtx layout.Context, th *theme.Theme, ed material.EditorStyle, mark bool, marks func(string) []bool) layout.Dimensions {
	if !mark {
		return ed.Layout(gtx)
	}
	return theme.LayoutMarkedEditor(gtx, ed, marks, th.Accent)
}

// hasEdgeBlank reports whether a part of s between separators (sep) starts
// or ends with a blank, or with dots ends with a dot and has a blank before
// one, without allocating: nearly no name does.
func hasEdgeBlank(s string, sep func(rune) bool, dots bool) bool {
	edge, blank := true, false  // at the start of a part; the last rune was a blank
	dot, before := false, false // the last rune was a dot; a blank stood before one
	for _, r := range s {
		if sep(r) {
			if blank || dots && dot && before {
				return true
			}
			edge, dot, before = true, false, false
			continue
		}
		dot = r == '.'
		before = before || dot && blank
		blank = unicode.IsSpace(r)
		if blank && edge {
			return true
		}
		edge = false
	}
	return blank || dots && dot && before
}

func isSeparator(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) }

// shown returns the text of c as it is laid out and measured, and its
// marks (nil: none).
func (c Cell) shown() (string, []bool) {
	return markBlanks(c.Text, c.MarkBlanks, c.MarkExt)
}

// cutMarks returns the marks of head and tail, a text with marks as cut by
// cutTileName; the "…" that tail may start with is none.
func cutMarks(marks []bool, head, tail string) (h, t []bool) {
	if marks == nil {
		return nil, nil
	}
	h = marks[:min(utf8.RuneCountInString(head), len(marks))]
	t = append(t, marks[max(len(marks)-utf8.RuneCountInString(tail), 0):]...)
	if r, _ := utf8.DecodeRuneInString(tail); r == '…' && len(t) > 0 {
		t[0] = false
	}
	return h, t
}

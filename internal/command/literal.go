package command

import "strings"

// What a placeholder stands for is the name or path of an entry, which may
// look like a variable ("%TEMP%.txt") or begin with ~. A command that expands
// variables in a path must leave that text alone but expand what was typed
// around it: C:\Users\%USERNAME%, {dest}\%USERNAME%. So the characters an
// expansion looks for are replaced by marks in the text of placeholders
// (Args.Marked) until Unmark. The marks are control characters, which no
// name has on Windows.
var (
	markText   = strings.NewReplacer("%", "\x01", "~", "\x02", "$", "\x03")
	unmarkText = strings.NewReplacer("\x01", "%", "\x02", "~", "\x03", "$")
)

// mark returns s, the text of a placeholder, with marks.
func mark(s string) string { return markText.Replace(s) }

// Unmark returns the plain text of a value with marks (Args.Marked), after
// variables have been expanded in it.
func Unmark(s string) string {
	if !strings.ContainsAny(s, "\x01\x02\x03") {
		return s
	}
	return unmarkText.Replace(s)
}

// Marked is String with marks, for a value whose variables are expanded:
// what came from a placeholder is not. The text goes through Unmark then.
func (a Args) Marked(name string) string {
	if v := a.marked[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// MarkedValues is Values with marks (Marked).
func (a Args) MarkedValues(name string) []string { return a.marked[name] }

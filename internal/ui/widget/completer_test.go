package widget

import (
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/widget"
)

// filterNames returns the key names of the filters of c for tag.
func filterNames(c *Completer, tag *widget.Editor) []key.Name {
	var ns []key.Name
	for _, f := range c.Filters(tag) {
		if kf, ok := f.(key.Filter); ok {
			ns = append(ns, kf.Name)
		}
	}
	return ns
}

// TestCompleterMultiLine: in an editor of several lines ↑ ↓ are the
// list's only while it is open, and Enter takes a selected completion;
// a single line keeps ↑ ↓ always and leaves Enter to the editor.
func TestCompleterMultiLine(t *testing.T) {
	var ed widget.Editor
	ed.SetText("a\nFa")
	c := &Completer{MultiLine: true}
	c.Reset(ed.Text())
	ns := filterNames(c, &ed)
	if slices.Contains(ns, key.NameUpArrow) || slices.Contains(ns, key.NameDownArrow) {
		t.Errorf("closed list filters %v: the arrows belong to the editor", ns)
	}
	c.Set(2, 4, []Completion{{Text: "Favorite ", Label: "Favorite"}, {Text: "Fast ", Label: "Fast"}})
	ns = filterNames(c, &ed)
	if !slices.Contains(ns, key.NameUpArrow) || !slices.Contains(ns, key.NameDownArrow) {
		t.Errorf("open list filters %v, want the arrows", ns)
	}
	if slices.Contains(ns, key.NameReturn) {
		t.Errorf("filters %v: Enter without a selection makes a new line", ns)
	}
	if c.Key(&ed, key.Event{Name: key.NameReturn, State: key.Press}) {
		t.Error("Enter without a selection was taken")
	}
	if !c.Key(&ed, key.Event{Name: key.NameDownArrow, State: key.Press}) {
		t.Fatal("↓ not taken by the open list")
	}
	if ns = filterNames(c, &ed); !slices.Contains(ns, key.NameReturn) || !slices.Contains(ns, key.NameEnter) {
		t.Errorf("filters %v with a selection, want Enter", ns)
	}
	if !c.Key(&ed, key.Event{Name: key.NameReturn, State: key.Press}) {
		t.Fatal("Enter on a selection not taken")
	}
	if got := ed.Text(); got != "a\nFavorite " {
		t.Errorf("text %q", got)
	}

	// A single line: the arrows always, Enter never (the editor submits).
	s := &Completer{}
	s.Reset("Fa")
	if ns := filterNames(s, &ed); !slices.Contains(ns, key.NameUpArrow) {
		t.Errorf("single line filters %v, want the arrows", ns)
	}
	s.Set(0, 2, []Completion{{Text: "Favorite ", Label: "Favorite"}})
	s.Key(&ed, key.Event{Name: key.NameDownArrow, State: key.Press})
	if ns := filterNames(s, &ed); slices.Contains(ns, key.NameReturn) {
		t.Errorf("single line filters %v: Enter belongs to the editor", ns)
	}
	if s.Key(&ed, key.Event{Name: key.NameReturn, State: key.Press}) {
		t.Error("single line: Enter taken by Key")
	}
}

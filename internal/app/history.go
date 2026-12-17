package app

import "strings"

const maxHistory = 100

// History holds the back and forward stacks of a lister.
type History struct {
	back, fwd []HistEntry
}

// HistEntry is a location left behind, with where its list stood.
type HistEntry struct {
	Path string
	Name string // the entry under the cursor, "" if none
	// Top is how far the line of the cursor was below the top of the list,
	// px; it may lie outside the list (the cursor scrolled out of view).
	// HasTop is false if the list was never drawn.
	Top    int
	HasTop bool
}

// Push records cur as left behind by a regular navigation; the forward stack
// is discarded.
func (h *History) Push(cur HistEntry) {
	h.back = append(h.back, cur)
	if len(h.back) > maxHistory {
		h.back = h.back[len(h.back)-maxHistory:]
	}
	h.fwd = h.fwd[:0]
}

// PeekBack returns the location Back would go to.
func (h *History) PeekBack() (string, bool) { e, ok := peek(h.back); return e.Path, ok }

// PeekBackEntry returns the entry Back would go to.
func (h *History) PeekBackEntry() (HistEntry, bool) { return peek(h.back) }

// PeekForward returns the location Forward would go to.
func (h *History) PeekForward() (string, bool) { e, ok := peek(h.fwd); return e.Path, ok }

// GoBack moves one step back, leaving cur on the forward stack.
func (h *History) GoBack(cur HistEntry) {
	if len(h.back) == 0 {
		return
	}
	h.back = h.back[:len(h.back)-1]
	h.fwd = append(h.fwd, cur)
}

// GoBackN moves n steps back, as n calls of GoBack.
func (h *History) GoBackN(cur HistEntry, n int) {
	for ; n > 0 && len(h.back) > 0; n-- {
		next := h.back[len(h.back)-1]
		h.GoBack(cur)
		cur = next
	}
}

// GoForwardN moves n steps forward, as n calls of GoForward.
func (h *History) GoForwardN(cur HistEntry, n int) {
	for ; n > 0 && len(h.fwd) > 0; n-- {
		next := h.fwd[len(h.fwd)-1]
		h.GoForward(cur)
		cur = next
	}
}

// GoForward moves one step forward, leaving cur on the back stack.
func (h *History) GoForward(cur HistEntry) {
	if len(h.fwd) == 0 {
		return
	}
	h.fwd = h.fwd[:len(h.fwd)-1]
	h.back = append(h.back, cur)
}

// Move is a folder moved or renamed from From to To.
type Move struct{ From, To string }

// Moved rewrites the locations in or below from, which was moved to to.
func (h *History) Moved(from, to string) { h.MovedAll([]Move{{from, to}}) }

// MovedAll rewrites the locations in or below the From of moves, which
// were moved at once (see movedAny).
func (h *History) MovedAll(moves []Move) {
	for _, s := range [][]HistEntry{h.back, h.fwd} {
		for i := range s {
			if np, ok := movedAny(s[i].Path, moves); ok {
				s[i].Path = np
			}
		}
	}
}

// movedAny is movedPath for moves done at once (a bulk rename: a→b and b→c
// moves a to b, not to c): the deepest move p is in decides, as its To
// holds the new names of the folders above.
func movedAny(p string, moves []Move) (string, bool) {
	to, depth := "", -1
	for _, m := range moves {
		if len(m.From) <= depth {
			continue
		}
		if np, ok := movedPath(p, m.From, m.To); ok {
			to, depth = np, len(m.From)
		}
	}
	return to, depth >= 0
}

// movedPath returns where p is after its folder from (or p itself) was moved
// to to; ok is false if p is not in or below from.
func movedPath(p, from, to string) (string, bool) {
	if samePath(p, from) {
		return to, true
	}
	f := strings.TrimRight(from, `\/`)
	if f == "" || len(p) <= len(f) || !samePath(p[:len(f)], f) {
		return "", false
	}
	if c := p[len(f)]; c != '\\' && c != '/' {
		return "", false
	}
	return strings.TrimRight(to, `\/`) + p[len(f):], true
}

// BackList returns the back stack, most recent first.
func (h *History) BackList() []string { return histPaths(h.back) }

// BackEntry returns entry i of BackList.
func (h *History) BackEntry(i int) HistEntry { return h.back[len(h.back)-1-i] }

// ForwardList returns the forward stack, next first.
func (h *History) ForwardList() []string { return histPaths(h.fwd) }

// ForwardEntry returns entry i of ForwardList.
func (h *History) ForwardEntry(i int) HistEntry { return h.fwd[len(h.fwd)-1-i] }

func peek(s []HistEntry) (HistEntry, bool) {
	if len(s) == 0 {
		return HistEntry{}, false
	}
	return s[len(s)-1], true
}

// histPaths returns the paths of s, most recent first.
func histPaths(s []HistEntry) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v.Path
	}
	return out
}

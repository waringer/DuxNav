package ui

import (
	"errors"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// cursorWhat are the directions of Cursor, in the order of cursorKeys.
var cursorWhat = []string{"UP", "DOWN", "LEFT", "RIGHT", "PAGEUP", "PAGEDOWN", "HOME", "END"}

// cursorKeys are the keys of the directions of Cursor.
var cursorKeys = []key.Name{
	key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
	key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
}

// cursorBindings returns the bindings of the cursor keys: plain and, with
// extendKeep (the list), with Shift (EXTEND), Ctrl (KEEPSEL) and both.
func cursorBindings(extendKeep bool) []binding {
	type variant struct {
		mods key.Modifiers
		args string
	}
	vs := []variant{{0, ""}}
	if extendKeep {
		vs = append(vs,
			variant{key.ModShift, " EXTEND"},
			variant{key.ModShortcut, " KEEPSEL"},
			variant{key.ModShortcut | key.ModShift, " EXTEND KEEPSEL"})
	}
	var out []binding
	for _, v := range vs {
		for i, k := range cursorKeys {
			out = append(out, binding{k, v.mods, 0, "Cursor " + cursorWhat[i] + v.args})
		}
	}
	return out
}

func registerCursorCommands(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name:      "Cursor",
		Args:      append(flags(cursorWhat...), flags("EXTEND", "KEEPSEL")...),
		CheckArgs: oneOf("Cursor", cursorWhat...),
		Run:       runCursor,
		Enabled:   cursorEnabled,
	})
}

// cursorEnabled: an empty list or tree has no cursor to move.
func cursorEnabled(c *cmdCtx, a command.Args) error {
	if _, err := one("Cursor", a, cursorWhat...); err != nil {
		return nil // Run reports it
	}
	empty := c.p.l.Len() == 0
	if c.tree {
		empty = c.u.tree.model.Len() == 0
	}
	if empty {
		return notHere("Cursor")
	}
	return nil
}

// runCursor moves the cursor of the list or, from the tree, of the tree.
// In the list the step depends on the view: a row, a row of tiles or a
// column; LEFT and RIGHT scroll the columns of Details. EXTEND selects the
// range, KEEPSEL moves the cursor only.
func runCursor(c *cmdCtx, a command.Args) error {
	what, err := one("Cursor", a, cursorWhat...)
	if err != nil {
		return err
	}
	extend, keep := a.Has("EXTEND"), a.Has("KEEPSEL")
	if c.tree {
		if extend || keep {
			return errors.New("EXTEND and KEEPSEL need the list")
		}
		treeCursor(c.u, what)
		return nil
	}
	l, tv := c.p.l, c.p.tv
	move := func(i int) { l.MoveCursor(i, keep, extend) }
	pl := tv.list.PerLine()
	tiles := tv.list.Mode == widget.ModeIcons || tv.list.Mode == widget.ModeLargeIcons
	switch what {
	case "UP":
		switch {
		case tiles:
			// A row up; from the first row nothing, as in Explorer.
			if l.Cursor >= pl {
				move(l.Cursor - pl)
			}
		default:
			move(l.Cursor - 1)
		}
	case "DOWN":
		switch {
		case !tiles:
			move(l.Cursor + 1)
		case l.Cursor/pl < (l.Len()-1)/pl:
			// A row down; into a shorter last row to its last entry.
			move(min(l.Cursor+pl, l.Len()-1))
		}
	case "PAGEUP":
		move(l.Cursor - tv.list.PageItems())
	case "PAGEDOWN":
		move(l.Cursor + tv.list.PageItems())
	case "HOME":
		move(0)
	case "END":
		move(l.Len() - 1)
	case "LEFT":
		switch {
		case tv.list.Mode == widget.ModeList:
			if l.Cursor >= pl {
				move(l.Cursor - pl)
			}
		case tiles:
			move(l.Cursor - 1)
		default:
			tv.list.ScrollXBy(-c.gtx.Dp(hScrollStep))
		}
	case "RIGHT":
		switch {
		case tv.list.Mode == widget.ModeList:
			// From the last column: to the last entry, as in Explorer.
			move(l.Cursor + pl)
		case tiles:
			move(l.Cursor + 1)
		default:
			tv.list.ScrollXBy(c.gtx.Dp(hScrollStep))
		}
	}
	return nil
}

// treeCursor moves the cursor of the folder tree: LEFT collapses or goes
// to the parent, RIGHT expands or goes to the first child.
func treeCursor(u *Window, what string) {
	t := &u.tree
	m := t.model
	switch what {
	case "UP":
		m.SetCursor(m.Cursor - 1)
	case "DOWN":
		m.SetCursor(m.Cursor + 1)
	case "PAGEUP":
		m.SetCursor(m.Cursor - t.view.PageRows())
	case "PAGEDOWN":
		m.SetCursor(m.Cursor + t.view.PageRows())
	case "HOME":
		m.SetCursor(0)
	case "END":
		m.SetCursor(m.Len() - 1)
	case "LEFT":
		m.Left()
		m.ScrollTo = m.Cursor
	case "RIGHT":
		m.Right()
		m.ScrollTo = m.Cursor
	}
}

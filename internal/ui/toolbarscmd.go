package ui

import (
	"slices"

	"github.com/waringer/DuxNav/internal/command"
)

// registerToolbarsCommand registers Toolbars: open or close the panel
// "Toolbars"; change the structure at the cursor, edit it, add an entry,
// open the row menu or show or hide the command list of the shown page
// "Toolbars" or "Context menu" (menuPage); show or place a toolbar (only
// on "Toolbars").
func registerToolbarsCommand(r *command.Registry[*cmdCtx]) {
	names := append([]string{"CLOSE", "MENU", "COMMANDS", "SHOW", "EDIT", "ADD", "RESET", "RESETALL"}, toolStructArgs[:]...)
	action := func(a command.Args) (string, int) {
		for act, n := range toolStructArgs {
			if a.Has(n) {
				return n, act
			}
		}
		switch {
		case a.Has("MENU"):
			return "MENU", -1
		case a.Has("EDIT"):
			return "EDIT", -1
		case a.Has("ADD"):
			return "ADD", -1
		case a.Has("COMMANDS"):
			return "COMMANDS", -1
		case a.Has("SHOW"):
			return "SHOW", -1
		case a.Has("RESET"):
			return "RESET", -1
		case a.Has("RESETALL"):
			return "RESETALL", -1
		case a.Has("RESTORE"):
			return "RESTORE", -1
		case a.Has("FOLD"):
			return "FOLD", -1
		case a.Has("NEW"):
			return "NEW", slices.Index(toolNewArgs[:], a.String("NEW"))
		case a.Has("POSITION"):
			return "POSITION", -1
		case a.Has("ROW"):
			return "ROW", -1
		case a.Has("ALIGN"):
			return "ALIGN", -1
		}
		return "", -1
	}
	args := append(flags(names...),
		command.ArgSpec{Name: "NEW", Kind: command.Enum, Values: toolNewArgs[:]},
		command.ArgSpec{Name: "POSITION", Kind: command.Enum, Values: positionArgs},
		command.ArgSpec{Name: "ROW", Kind: command.Enum, Values: rowArgs},
		command.ArgSpec{Name: "ALIGN", Kind: command.Enum, Values: alignArgs},
		command.ArgSpec{Name: "RESTORE", Kind: command.Enum, Values: restoreArgs},
		command.ArgSpec{Name: "FOLD", Kind: command.Enum, Values: foldArgs})
	names = append(names, "NEW", "POSITION", "ROW", "ALIGN", "RESTORE", "FOLD")
	r.Register(command.Spec[*cmdCtx]{
		Name: "Toolbars",
		Args: args,
		CheckArgs: func(a command.Args) error {
			if a.Len() > 1 {
				_, err := one("Toolbars", a, names...)
				return err
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			u := c.u
			if a.Has("CLOSE") {
				if u.toolPanel.show {
					u.closeSettingsPanel(c.gtx)
				}
				return nil
			}
			mp := u.menuPage // Enabled checks it for the actions on a page
			switch what, act := action(a); {
			case what == "":
				u.openToolPage(c.gtx)
			case what == "MENU":
				u.toolContextMenu(mp, mp.cursorPoint(c.gtx, u))
			case what == "EDIT":
				u.startToolEdit(c.gtx, mp)
			case what == "ADD":
				u.toolNewMenuAt(c.gtx, mp)
			case what == "COMMANDS":
				u.toggleToolCmds()
			case what == "SHOW":
				u.toggleToolShown()
			case what == "POSITION":
				bottom := a.String("POSITION") == posBottom
				u.setToolLayout(what, func(tb *toolbarState) { tb.bottom = bottom })
			case what == "ROW":
				same := a.String("ROW") == rowSame // Enabled checks canJoinRow
				u.setToolLayout(what, func(tb *toolbarState) { tb.sameRow = same })
			case what == "ALIGN":
				right := a.String("ALIGN") == alignRight
				u.setToolLayout(what, func(tb *toolbarState) { tb.setAlign(right) })
			case what == "RESET":
				u.resetToolbar()
			case what == "RESETALL":
				u.resetAllToolbarsAsk()
			case what == "RESTORE":
				u.restoreToolbar(a.String("RESTORE"), false)
			case what == "NEW":
				u.toolNewAction(c.gtx, mp, act)
			case what == "FOLD":
				mp.fold(a.String("FOLD"))
			default:
				u.toolStructAction(c.gtx, mp, act)
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			what, act := action(a)
			p := c.u.menuPage
			switch {
			case what == "" || a.Has("CLOSE"):
				return nil
			case what == "RESET":
				return wrapNotHere("Toolbars RESET", c.u.resetToolbarEnabled())
			case what == "RESETALL":
				return wrapNotHere("Toolbars RESETALL", c.u.resetAllToolbarsEnabled())
			case what == "RESTORE":
				_, _, err := c.u.restoreToolbarPlace(a.String("RESTORE"), false)
				return wrapNotHere("Toolbars RESTORE", err)
			case what == "SHOW" || what == "POSITION" || what == "ROW" || what == "ALIGN":
				// Only the page "Toolbars": below.
			case p == nil || !p.show:
				return notHere("Toolbars " + what)
			case what == "FOLD":
				if !p.foldEnabled(a.String("FOLD")) {
					return notHere("Toolbars FOLD")
				}
				return nil
			case what == "MENU":
				if _, ok := p.cursorRow(); !ok {
					return notHere("Toolbars MENU")
				}
				return nil
			case what == "EDIT":
				if _, ok := p.cursorRow(); !ok || p.edit.on || p.doc.locked() != nil {
					return notHere("Toolbars EDIT")
				}
				return nil
			case what == "ADD":
				if c.u.toolNewEnabled(p, p.doc.newKinds()[0]) != nil {
					return notHere("Toolbars ADD")
				}
				return nil
			case what == "COMMANDS":
				if noCommands(p.doc) {
					return notHere("Toolbars COMMANDS")
				}
				return nil
			}
			switch {
			case what == "SHOW" || what == "POSITION" || what == "ROW" || what == "ALIGN":
				bar, err := c.u.toolCursorBar(what)
				if err != nil || what == "ROW" && a.String("ROW") == rowSame && !c.u.toolbarsState.canJoinRow(bar) {
					return notHere("Toolbars " + what)
				}
				return nil
			case what == "NEW":
				if err := c.u.toolNewEnabled(p, act); err != nil {
					return notHere("Toolbars NEW")
				}
				return nil
			}
			if err := c.u.toolStructEnabled(p, act); err != nil {
				return notHere("Toolbars " + what)
			}
			return nil
		},
	})
}

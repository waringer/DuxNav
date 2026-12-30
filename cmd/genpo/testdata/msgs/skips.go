package msgs

import "github.com/waringer/DuxNav/internal/i18n"

func skipped(s string) {
	Show(s)
	// In this line old.go has a mistake.
	Show(i18n.T(i18n.Msg(s))) //i18n:skip a reason
	Show("Fixed zero")        // want "fixed text \"Fixed zero\""
	//i18n:skip a reason for all lines
	for range s {
		Show("Fixed one")
		Show("Fixed two")
	}
	Show("Fixed three") // want "fixed text \"Fixed three\""
	// below "needs a reason"
	Show("Fixed four") //i18n:skip
	// below "has no effect"
	//i18n:skip there is nothing
	Show(s)
	Show("Fixed five") //i18n:skipped // want "fixed text \"Fixed five\""
}

package msgs

import (
	"errors"

	"github.com/waringer/DuxNav/internal/i18n"
)

// old has mistakes in a file of its own.
func old(s string) {
	Show("Fixed as well")                 // want "fixed text \"Fixed as well\""
	Show(errors.New("plain too").Error()) // want "an error in English"
	Show(i18n.T("Direct"))
	Show(i18n.T(i18n.Msg(s + "x"))) // want "a text that is not constant"
}

// Package shellreg makes DuxNav replace the Windows Explorer for the
// current user: folders and drives open in DuxNav, and so does Win+E.
// Everything lives under HKCU\Software\Classes, without admin rights.
package shellreg

import "github.com/waringer/DuxNav/internal/i18n"

// State is how far the replacement is registered.
type State int

const (
	Off     State = iota // nothing of DuxNav registered
	On                   // folders, drives and Win+E
	Partial              // only some of them, or not all for the same program
)

// ErrUnsupported is returned outside Windows.
var ErrUnsupported = i18n.Errorf("replacing the file manager is only available on Windows")

// Classes is where the entries go; Root is a key below HKCU.
type Classes struct {
	Root   string
	Notify bool // tell the shell about changed associations (SHChangeNotify)

	// Software is the key below which Hooks looks for ShellExecute hooks
	// (Microsoft\Windows\CurrentVersion\…) and their classes (Classes\CLSID),
	// in HKCU and, with Machine, also in HKLM.
	Software string
	Machine  bool

	step func() error // tests: runs before every change, which fails with its error
}

// User is the real place of the current user's classes.
var User = Classes{Root: `Software\Classes`, Notify: true, Software: `Software`, Machine: true}

// Verb is the name of DuxNav's verb under Directory\shell and Drive\shell.
const Verb = "duxnav" //i18n:skip a name in the registry

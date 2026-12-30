// Package autostart starts DuxNav when the current user signs in to
// Windows: a value in HKCU\…\CurrentVersion\Run, without admin rights.
package autostart

import (
	"github.com/waringer/DuxNav/internal/i18n"
)

// State is whether DuxNav starts with Windows.
type State int

const (
	Off      State = iota // no entry
	On                    // the entry exists and is enabled
	Disabled              // the entry exists, but is disabled in the Task Manager
)

// ErrUnsupported is returned outside Windows.
var ErrUnsupported = i18n.Errorf("starting with the system is only available on Windows")

// Flag is the command line switch the entry passes to DuxNav.
const Flag = "--autostart"

// Name is the name of the value under Run and StartupApproved\Run.
const Name = "DuxNav"

// Run is where the entries go: Root is a key below HKCU that holds Run and
// Explorer\StartupApproved\Run.
type Run struct {
	Root string
}

// User is the real place for the current user.
var User = Run{Root: `Software\Microsoft\Windows\CurrentVersion`}

package elevation

import (
	"errors"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// startTimeout is how long the starter may take once the UAC prompt was
// answered.
var startTimeout = 60 * time.Second

// startFailed marks an exit code of the starter as an error of Windows (the
// bit Windows leaves to applications): a crash ends with a plain 2, which
// would read "file not found".
const startFailed = 1 << 29

// startOther is the exit code of the starter for platform.ErrOtherProgram.
const startOther = 1<<29 | 1<<28

// StartProgram starts the program that really lies at place and has the
// platform.HandleID id as administrator, for programs the user has no rights to
// read; if another file lies there by then, nothing starts and the error is
// platform.ErrOtherProgram.
//
// DuxNav itself is started elevated (UAC, the prompt belongs to owner), starts
// the program in its folder and ends. The helper of the jobs cannot do it:
// whoever got hold of its pipe could start programs without a prompt. Declining
// the prompt returns ErrDeclined.
func StartProgram(owner uintptr, place, id string) error {
	return startWith(func(args ...string) (windows.Handle, error) {
		return runasSelf(currentOwner(owner), args...)
	}, place, id)
}

// startWith is StartProgram with run starting the starter.
func startWith(run func(args ...string) (windows.Handle, error), place, id string) error {
	if err := checkProgram(place, id); err != nil {
		return err // before the prompt
	}
	h, err := run(StartFlag, place, id)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	switch ev, err := windows.WaitForSingleObject(h, uint32(startTimeout.Milliseconds())); {
	case err != nil:
		return err
	case ev != windows.WAIT_OBJECT_0:
		return i18n.Errorf("the program has not started after %v", startTimeout)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return err
	}
	switch {
	case code == 0:
		return nil
	case code == startOther:
		return platform.ErrOtherProgram
	case code&startFailed != 0:
		return windows.Errno(code &^ startFailed)
	}
	return i18n.Errorf("starting it failed (exit code %d)", code)
}

// checkProgram returns an error unless path is one for the starter: the full
// path of a program that Windows, and cmd for a batch file, takes as it is; id
// must be known.
func checkProgram(path, id string) error {
	switch {
	case winpath.Inexact(path):
		return winpath.ErrInexact
	case !filepath.IsAbs(path) || !platform.IsProgram(path):
		return i18n.Errorf("not the full path of a program")
	case id == "":
		return i18n.Errorf("not known which file the program is")
	}
	return platform.CheckBatch(path)
}

// runProgram starts a program (a variable for tests).
var runProgram = platform.StartProgram

// RunStarter is the process StartProgram starts: args are where the
// program lies and its ID. It returns the exit code.
func RunStarter(args []string) int {
	// Before anything loads one. If it fails, the start is as safe as before
	// Windows knew it; there is no log here to tell.
	onlySystemDLLs()
	if len(args) != 2 || checkProgram(args[0], args[1]) != nil {
		return startFailed | int(windows.ERROR_INVALID_PARAMETER)
	}
	err := runProgram(args[0], args[1])
	switch {
	case err == nil:
		return 0
	case errors.Is(err, platform.ErrOtherProgram):
		return startOther
	}
	var no windows.Errno
	if !errors.As(err, &no) || no == 0 || no >= 1<<28 {
		no = windows.ERROR_CAN_NOT_COMPLETE
	}
	return startFailed | int(no)
}

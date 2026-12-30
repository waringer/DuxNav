package platform

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// startOptions are what createProcess starts a program with besides its
// command line.
type startOptions struct {
	flags uint32 // CREATE_*
	show  uint16 // SW_*, 0: up to the program

	hold windows.Handle // stays open in the program until it ends; 0: none
}

// ErrOtherProgram is returned by StartProgram if the file is not the one meant.
var ErrOtherProgram = i18n.Errorf("another file has taken the place of the program since DuxNav asked, or a folder on the way is a link now; nothing was started")

// batchError says why a batch file is not for StartProgram.
type batchError struct{}

func (batchError) Error() string {
	return `a batch file with % in its path cannot be started as administrator: Windows would replace it by the value of a variable`
}

func (batchError) ErrText() string {
	return i18n.T("a batch file with % in its path cannot be started as administrator: Windows would replace it by the value of a variable")
}

// CheckBatch returns an error if path is a batch file that cmd would take for
// another one: it expands %name% also in quotes. Quotes and control
// characters are in no file name, but would end the command.
func CheckBatch(path string) error {
	if isBatch(path) && strings.ContainsFunc(path, func(r rune) bool { return r == '%' || r == '"' || r < ' ' }) {
		return batchError{}
	}
	return nil
}

func isBatch(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".bat" || ext == ".cmd"
}

// StartProgram starts the program with the full path file (IsProgram) in its
// folder. file must be where the program really lies and id its HandleID:
// ErrOtherProgram otherwise. While it starts, and a batch file as long as it
// runs, nobody can put another one at its place.
//
// It is for the process that has administrator rights only for that: not by the
// shell, which would ask the file types of the user, where any program may name
// another one to start. Batch files run in the cmd.exe of Windows without what
// the registry of the user says about it: commands to run first (/d), extensions
// and delayed expansion. It sets ComSpec, which batch files use, for the whole
// process.
func StartProgram(file, id string) error {
	if err := winpath.Check("start", file); err != nil {
		return err
	}
	if err := CheckBatch(file); err != nil {
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := filepath.Join(sys, "cmd.exe")
	if err := os.Setenv("ComSpec", cmd); err != nil {
		return err
	}
	h, err := openProgram(file, id)
	if err != nil {
		return &fs.PathError{Op: "start", Path: file, Err: err}
	}
	defer windows.CloseHandle(h)
	// This process has no console and is hidden.
	opts := startOptions{flags: windows.CREATE_NEW_CONSOLE, show: windows.SW_SHOWNORMAL}
	app, line := file, `"`+file+`"`
	if isBatch(file) {
		// cmd reads the file bit by bit and opens it each time. This handle
		// keeps the folders above it in place, but lets the batch file change
		// or delete itself.
		opts.hold, err = openThereShared(file, windows.FILE_READ_DATA|windows.FILE_READ_ATTRIBUTES, shareAll, windows.FILE_NON_DIRECTORY_FILE)
		if err != nil {
			return &fs.PathError{Op: "start", Path: file, Err: err}
		}
		defer windows.CloseHandle(opts.hold)
		// /s: cmd takes off the outer quotes and nothing else.
		app, line = cmd, `"`+cmd+`" /d /e:on /v:off /s /c ""`+file+`""`
	}
	if err := createProcess(app, line, StartDir(file), opts); err != nil {
		return &fs.PathError{Op: "start", Path: file, Err: err}
	}
	return nil
}

// openProgram opens the program file, which must be the one with the ID id.
// Until the handle is closed nobody can write to the file, delete it or rename
// it or a folder above it.
func openProgram(file, id string) (windows.Handle, error) {
	// A right to the content, or the share mode would not count; the one that
	// starting it needs anyway.
	access := uint32(windows.FILE_EXECUTE)
	if isBatch(file) {
		access = windows.FILE_READ_DATA
	}
	h, err := openThereShared(file, access|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, windows.FILE_NON_DIRECTORY_FILE)
	if err == ErrNotThere {
		return 0, ErrOtherProgram
	}
	if err != nil {
		return 0, err
	}
	if id == "" || HandleID(h) != id {
		windows.CloseHandle(h)
		return 0, ErrOtherProgram
	}
	return h, nil
}

//go:build windows

package platform

import (
	"strings"

	"golang.org/x/sys/windows"
)

// Run starts file (a program, or a document opened by its application)
// with args, each quoted by the Windows rules, in folder dir ("": none),
// elevated if admin; owner is the window the UAC prompt belongs to. It
// does not wait for the program. Declining the UAC prompt returns
// ErrDeclined. Windows shows no error dialogs of its own.
func Run(file string, args []string, dir string, admin bool, owner uintptr) error {
	if _, err := checkStart(file, dir, admin); err != nil {
		return err // names the program before an argument
	}
	args, err := PassPaths(args)
	if err != nil {
		return err
	}
	return RunParams(file, JoinArgs(args), dir, admin, owner)
}

// RunParams is Run with the parameters as one finished command line text
// ("": none), e.g. the arguments of a shortcut followed by quoted paths. For
// a file or dir the shell would take for another entry, also in a shortcut,
// see SetStartDirect.
func RunParams(file, params string, dir string, admin bool, owner uintptr) error {
	direct, err := checkStart(file, dir, admin)
	if err != nil {
		return err
	}
	if direct {
		return startExact(file, params, dir)
	}
	if done, err := startShortcut(file, params, dir, admin); done {
		return err
	}
	_, err = ShellExecute(ShellStart{File: file, Params: params, Dir: dir, Admin: admin, Owner: owner, Show: windows.SW_SHOWNORMAL})
	return err
}

// JoinArgs quotes each value by the rules of CommandLineToArgvW and joins
// them with spaces.
func JoinArgs(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = windows.EscapeArg(a)
	}
	return strings.Join(q, " ")
}

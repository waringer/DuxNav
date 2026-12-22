package platform

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var procAssocQueryStringW = windows.NewLazySystemDLL("shlwapi.dll").NewProc("AssocQueryStringW")

// Values of ASSOCSTR and ASSOCF.
const (
	assocStrCommand         = 1
	assocStrExecutable      = 2
	assocStrDelegateExecute = 18

	assocfNoTruncate    = 0x20
	assocfIgnoreUnknown = 0x400 // not the dialog "Open with"
)

func assocString(ext string, what uintptr) string {
	e, err := windows.UTF16PtrFromString(ext)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	hr, _, _ := procAssocQueryStringW.Call(assocfNoTruncate|assocfIgnoreUnknown, what,
		uintptr(unsafe.Pointer(e)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if hr != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// commandOf returns the program and the command that open files of the type
// ext, "" if there is none that can be started without the shell (such as
// store apps that take files only from it). A variable for tests.
var commandOf = func(ext string) (exe, command string) {
	if ext == "" || assocString(ext, assocStrDelegateExecute) != "" {
		return "", ""
	}
	exe, command = assocString(ext, assocStrExecutable), assocString(ext, assocStrCommand)
	if exe == "" || command == "" {
		return "", ""
	}
	return exe, expandEnv(command)
}

// createProcess starts app with the command line in folder dir. A variable
// for tests: the real one starts it.
var createProcess = func(app, line, dir string) error {
	a, err := windows.UTF16PtrFromString(app)
	if err != nil {
		return err
	}
	l, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	d, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(a, l, nil, nil, false, windows.CREATE_DEFAULT_ERROR_MODE, nil, d, &si, &pi); err != nil {
		return err
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}

// startExact starts the program file, or the one that opens the document
// file, without the shell and with the exact path; params as RunParams. dir
// is the working folder ("": StartDir of the program).
func startExact(file, params, dir string) error {
	fi, err := winpath.Stat(file)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return refused("open", file, whyDir)
	}
	long := winpath.Long(file)
	app, line := long, strings.TrimRight(`"`+long+`" `+params, " ")
	prog := file
	switch ext := typeExt(file); ext {
	case ".exe", ".com":
	case ".bat", ".cmd":
		return refused("start", file, whyBatch)
	default:
		exe, command := commandOf(ext)
		if exe == "" {
			return refused("open", file, noProgram(ext))
		}
		line = expandCommand(command, long, params)
		if !strings.HasPrefix(strings.TrimLeft(command, `" `), "%") { // else the file is a program (.scr)
			app, prog = exe, exe
			if winpath.Inexact(exe) {
				app = winpath.Long(exe)
			}
		}
	}
	if dir == "" && filepath.IsAbs(prog) {
		dir = StartDir(prog)
	}
	if dir == "" {
		dir = StartDir(file)
	}
	if err := createProcess(app, line, dir); err != nil {
		return &fs.PathError{Op: "start", Path: prog, Err: err}
	}
	return nil
}

// noProgram is why a document of the type ext cannot be opened.
func noProgram(ext string) string {
	if ext == "" {
		return "a file without an extension has no program to start directly"
	}
	return fmt.Sprintf("no program is known that can be started directly for %s files", ext)
}

// openShortcut opens the shortcut lnk itself if the shell would open
// another entry than its target; done is false if it is one for the shell.
func openShortcut(lnk string) (done bool, err error) {
	l, err := ReadLink(lnk)
	if err != nil || !winpath.Inexact(l.Target) && !winpath.Inexact(l.Dir) {
		return false, nil
	}

	return true, RunParams(l.Target, l.Args, l.Dir, l.Admin, 0)
}

package platform

import (
	"io/fs"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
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
var createProcess = func(app, line, dir string, opts startOptions) error {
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
	if opts.show != 0 {
		si.Flags, si.ShowWindow = windows.STARTF_USESHOWWINDOW, opts.show
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(a, l, nil, nil, false, windows.CREATE_DEFAULT_ERROR_MODE|opts.flags, nil, d, &si, &pi); err != nil {
		return err
	}
	if opts.hold != 0 {
		// Not inherited: what the process starts must not hold the file too.
		// This fails if the process has ended already.
		var h windows.Handle
		windows.DuplicateHandle(windows.CurrentProcess(), opts.hold, pi.Process, &h, 0, false, windows.DUPLICATE_SAME_ACCESS)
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
	if err := createProcess(app, line, dir, startOptions{}); err != nil {
		return &fs.PathError{Op: "start", Path: prog, Err: err}
	}
	return nil
}

// noProgram is why a document of the type ext cannot be opened.
func noProgram(ext string) error {
	if ext == "" {
		return i18n.Errorf("a file without an extension has no program to start directly")
	}
	return i18n.Errorf("no program is known that can be started directly for %s files", ext)
}

// AdminOpener returns the program that opens the document file and its
// parameters (for RunParams), to start it as administrator: documents have
// no such verb of their own. The error says why there is none. file itself
// is not touched, the user may have no rights for it. It may block.
func AdminOpener(file string) (exe, params string, err error) {
	if winpath.Inexact(file) {
		return "", "", &startError{whyAdmin}
	}
	ext := typeExt(file)
	exe, command := commandOf(ext)
	// A bare name would be searched for; "%1" is a program itself (.scr),
	// a DLL is what rundll32 loads.
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return "", "", noProgram(ext)
	}
	tmpl, err := quoteFile(commandParams(command, exe), file)
	if err != nil {
		return "", "", err
	}
	return exe, expandCommand(tmpl, file, ""), nil
}

// readShortcut is ReadLink; a variable for tests, which cannot make a
// shortcut to an inexact target.
var readShortcut = ReadLink

// startShortcut starts the target of file itself, or refuses to, if file is
// a shortcut and the shell would take its target or working folder for
// another entry; done is false if file is one for the shell. params follow
// those of the shortcut, dir is the working folder if it names none. A bare
// name is looked for in dir, as the shell does first; one like "x.lnk." is
// never for the shell, which would take x.lnk.
func startShortcut(file, params, dir string, admin bool) (done bool, err error) {
	if typeExt(file) != ".lnk" {
		return false, nil
	}
	if !filepath.IsAbs(file) {
		if dir == "" || filepath.Base(file) != file {
			return false, nil
		}
		file = filepath.Join(dir, file)
		// The callers could not tell for the bare name.
		if direct, err := checkStart(file, dir, admin); err != nil || direct {
			if err == nil {
				err = startExact(file, params, dir)
			}
			return true, err
		}
	}
	l, err := readShortcut(file)
	if err != nil || !winpath.Inexact(l.Target) && !winpath.Inexact(l.Dir) {
		return false, nil
	}
	if l.Dir != "" {
		dir = l.Dir
	}
	if _, err := checkStart(l.Target, dir, admin || l.Admin); err != nil {
		return true, err
	}
	// Not refused, so it is the target that is inexact: never for the shell.
	return true, startExact(l.Target, strings.TrimSpace(l.Args+" "+params), dir)
}

package platform

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// The shell takes a path like `C:\foo.` for another entry (`C:\foo`), so
// everything that opens or starts something decides here, in one place,
// what to do with one: refuse it, or start the program itself with the
// exact path (SetStartDirect). Programs may still open the other entry
// then; nothing can tell. A folder like that is no working folder of any
// program: Windows shortens it even in its exact form.

// startDirect is what SetStartDirect says.
var startDirect atomic.Bool

// SetStartDirect tells whether Open, Run, RunParams and Start start
// programs themselves for paths the shell cannot address (winpath.Inexact),
// instead of refusing them. Other paths always go to the shell.
func SetStartDirect(on bool) { startDirect.Store(on) }

// startError says why something with an inexact path was not started. It is
// winpath.ErrInexact for errors.Is.
type startError struct{ why string }

func (e *startError) Error() string { return winpath.ErrInexact.Error() + "; " + e.why }
func (e *startError) Unwrap() error { return winpath.ErrInexact }

// The reasons of a startError.
const (
	whyOff    = `rename it, or allow "Start directly" for such names in the settings`
	whyAdmin  = "only the shell starts programs as administrator"
	whyFolder = "no program can use it as its working folder"
	whyBatch  = "a batch file cannot be started without the shell"
	whyDir    = "only the shell opens folders"
)

func refused(op, path, why string) error {
	return &fs.PathError{Op: op, Path: path, Err: &startError{why}}
}

// checkStart tells how to start file in the working folder dir: by the
// shell, or directly. The error names the path at fault.
func checkStart(file, dir string, admin bool) (direct bool, err error) {
	if winpath.Inexact(file) {
		switch {
		case !startDirect.Load():
			return false, refused("start", file, whyOff)
		case admin:
			return false, refused("start", file, whyAdmin)
		}
		direct = true
	}
	if winpath.Inexact(dir) {
		return false, refused("start in", dir, whyFolder)
	}
	return direct, nil
}

// PassPaths returns args as a program gets them: one that is, as a whole,
// the path of an existing entry like "foo." is refused or, with
// SetStartDirect, passed in its exact form; the program would open foo
// otherwise. It may block.
func PassPaths(args []string) ([]string, error) {
	var out []string
	for i, a := range args {
		if winpath.Plain(a) != a || !winpath.Inexact(a) {
			continue // exact already, or no such path
		}
		if _, err := winpath.Lstat(a); err != nil {
			continue // a text that looks like one
		}
		if !startDirect.Load() {
			return nil, refused("pass", a, whyOff)
		}
		if out == nil {
			out = append(out, args...)
		}
		out[i] = winpath.Long(a)
	}
	if out == nil {
		return args, nil
	}
	return out, nil
}

// StartDir is the working folder for the program file if nothing else
// names one: its folder, or the nearest above that can be one.
func StartDir(file string) string {
	d := filepath.Dir(file)
	for winpath.Inexact(d) {
		d = filepath.Dir(d)
	}
	return d
}

// typeExt is the extension that tells the type of file, in lower case:
// dots and spaces at the end of the name do not count.
func typeExt(file string) string {
	return strings.ToLower(filepath.Ext(strings.TrimRight(filepath.Base(file), ". ")))
}

// expandCommand fills the command of a file type (`"C:\x.exe" "%1"`) as the
// shell does, which drops params without %*: %1 (also %L, %V, %0) is file, %W its folder, %* params. A
// command that does not name the file gets it at the end.
func expandCommand(tmpl, file, params string) string {
	var b strings.Builder
	named := false
	for i := 0; i < len(tmpl); i++ {
		if tmpl[i] != '%' || i+1 == len(tmpl) {
			b.WriteByte(tmpl[i])
			continue
		}
		i++
		switch c := tmpl[i]; c {
		case '0', '1', 'l', 'L', 'v', 'V', 'u', 'U':
			b.WriteString(file)
			named = true
		case 'w', 'W':
			b.WriteString(winpath.Long(filepath.Dir(file)))
		case '*':
			b.WriteString(params)
		case '%':
			b.WriteByte('%')
		case '2', '3', '4', '5', '6', '7', '8', '9', '~':
		default:
			b.WriteByte('%')
			b.WriteByte(c)
		}
	}
	if !named {
		b.WriteString(` "` + file + `"`)
	}
	return strings.TrimRight(b.String(), " ")
}

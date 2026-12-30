package platform

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/i18n"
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
type startError struct{ why error }

func (e *startError) Error() string { return winpath.ErrInexact.Error() + "; " + e.why.Error() }
func (e *startError) Unwrap() error { return winpath.ErrInexact }

// ErrText is the text in the language of the interface.
func (e *startError) ErrText() string {
	return i18n.ErrText(winpath.ErrInexact) + "; " + i18n.ErrText(e.why)
}

// The reasons of a startError.
var (
	whyOff    = i18n.Errorf(`rename it, or allow "Start directly" for such names in the settings`)
	whyAdmin  = i18n.Errorf("only the shell starts programs as administrator")
	whyFolder = i18n.Errorf("no program can use it as its working folder")
	whyBatch  = i18n.Errorf("a batch file cannot be started without the shell")
	whyDir    = i18n.Errorf("only the shell opens folders")
)

func refused(op, path string, why error) error {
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

// IsProgram reports whether path is a program by its extension (.exe,
// .com, .bat, .cmd).
func IsProgram(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com", ".bat", ".cmd":
		return true
	}
	return false
}

// commandParams returns what follows the program exe in command, the
// command of a file type.
func commandParams(command, exe string) string {
	command = strings.TrimSpace(command)
	if rest, ok := strings.CutPrefix(command, "\""); ok {
		_, params, _ := strings.Cut(rest, "\"")
		return strings.TrimSpace(params)
	}
	// Without quotes the path of the program may contain spaces.
	end := func(n int) bool { return n == len(command) || strings.IndexByte(" \t\"", command[n]) >= 0 }
	if n := len(exe); n <= len(command) && strings.EqualFold(command[:n], exe) && end(n) {
		return strings.TrimSpace(command[n:])
	}
	lower := strings.ToLower(command)
	for from := 0; ; {
		i := strings.Index(lower[from:], ".exe")
		if i < 0 {
			break
		}
		if from += i + len(".exe"); len(lower) == len(command) && end(from) {
			return strings.TrimSpace(command[from:])
		}
	}
	_, params, _ := strings.Cut(command, " ")
	return strings.TrimSpace(params)
}

// typeExt is the extension that tells the type of file, in lower case:
// dots and spaces at the end of the name do not count.
func typeExt(file string) string {
	return strings.ToLower(filepath.Ext(strings.TrimRight(filepath.Base(file), ". ")))
}

// errLoosePath: a command that would split the path of the file.
var errLoosePath = i18n.Errorf("its file type passes the path in a way that breaks at the spaces")

// quoteFile returns tmpl, the parameters of a file type for expandCommand,
// so that the path of file and its folder stay within one parameter each. A
// placeholder without quotes gets them if it is a parameter of its own
// (NOTEPAD.EXE %1); within other text (/l:%1) it is errLoosePath. Paths
// without spaces need nothing.
func quoteFile(tmpl, file string) (string, error) {
	var b strings.Builder
	space := func(c byte) bool { return c <= ' ' }
	quoted, slashes := false, 0 // within quotes; backslashes before i
	for i := 0; i < len(tmpl); i++ {
		c := tmpl[i]
		if c != '%' || i+1 == len(tmpl) {
			if c == '"' && slashes%2 == 0 {
				quoted = !quoted
			}
			if slashes++; c != '\\' {
				slashes = 0
			}
			b.WriteByte(c)
			continue
		}
		start := i
		i++
		slashes = 0
		var value string
		switch tmpl[i] {
		case '0', '1', 'l', 'L', 'v', 'V', 'u', 'U':
			value = file
		case 'w', 'W':
			value = winpath.Long(filepath.Dir(file))
		}
		mark, end := tmpl[start:i+1], i+1 == len(tmpl)
		// A backslash at the end (C:\) would take the quote after it as text.
		open := strings.HasSuffix(value, `\`)
		switch {
		case quoted && open && !end && tmpl[i+1] == '"':
			return "", errLoosePath
		case quoted || !strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' }):
			b.WriteString(mark)
		case open || start > 0 && !space(tmpl[start-1]) || !end && !space(tmpl[i+1]):
			return "", errLoosePath
		default:
			b.WriteString(`"` + mark + `"`)
		}
	}
	return b.String(), nil
}

// RunsFiles reports whether the program exe, going by its name, runs what
// is in the files it opens (scripts, installers, registry files) rather
// than show it. The list is not complete.
func RunsFiles(exe string) bool {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
	switch name {
	case "wscript", "cscript", "mshta", "powershell", "pwsh", "cmd", "regedit", "reg", "msiexec", "mmc", "hh",
		"py", "pyw", "java", "javaw", "node", "perl", "ruby", "php", "bash", "sh":
		return true
	}
	for _, p := range []string{"python", "autohotkey", "autoit3"} { // python3.12
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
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

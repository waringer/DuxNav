package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/shellreg"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// explorerReg is where the replacement of the Explorer is registered
// (shellreg.User; a fake in tests).
type explorerReg interface {
	Status() (shellreg.State, string, error)
	Enable(exe string) error
	Disable() error
	Hooks() ([]string, error)
}

// explorerState is the replacement of the Explorer as last read; the
// setting shell.replaceExplorer shows it and is not in settings.json.
type explorerState struct {
	reg   explorerReg
	known bool // read at least once
	busy  bool // a read or change runs
	state shellreg.State
	exe   string   // the program the entries run
	err   error    // of the last read
	hooks []string // ShellExecute hooks of other programs (shellreg.Hooks)
	// check asks, after the next read, whether this copy should take over
	// entries that run another program (once, at start; W1b).
	check bool
	keep  string // the other program to keep without asking (session)
}

const explorerPath = "shell.replaceExplorer"

// explorerSetting is the setting shell.replaceExplorer of the page System.
var explorerSetting = settingDef{
	page: setPageSystem, path: explorerPath, label: "Replace the Explorer",
	help: "Folders and drives that Windows or other programs open, and Win+E, open in DuxNav. " +
		"Only for this user; switched off, the Explorer opens them again. Not saved in settings.json: " +
		"it shows what Windows has registered. Programs that ask for the verb \"open\" or \"explore\" by name still get the Explorer.",
	// Partial is off: switching on repairs it.
	extOn:    func(u *Window) bool { return u.explorer.state == shellreg.On },
	extSet:   func(u *Window, on bool) { u.switchExplorer(on) },
	extReady: func(u *Window) bool { return u.explorer.known && !u.explorer.busy && u.explorer.reg != nil },
	note:     explorerNote,
}

// explorerNote says how the replacement stands.
func explorerNote(u *Window) (string, bool) {
	e := &u.explorer
	switch {
	case runtime.GOOS != "windows":
		return "Only available on Windows.", false
	case !e.known:
		return "Reading what is registered…", false
	case e.err != nil:
		return "Cannot read what is registered: " + e.err.Error(), true
	case e.state == shellreg.Partial:
		s := "Only partly registered"
		if e.exe != "" {
			s += " (" + e.exe + ")"
		}
		return s + "; switch on to repair.", true
	case e.state == shellreg.On && len(e.hooks) > 0:
		return "Registered for " + e.exe + ". Another program hooks into the Explorer and may keep Win+E: " +
			strings.Join(e.hooks, ", ") + ".", true
	case e.state == shellreg.On:
		return "Registered for " + e.exe + ".", false
	}
	return "", false
}

// readExplorer reads the replacement of the Explorer in the background.
func (u *Window) readExplorer() {
	e := &u.explorer
	if e.reg == nil || e.busy {
		return
	}
	e.busy = true
	reg := e.reg
	go func() {
		r := readExplorerReg(reg)
		own, oerr := ownExe()
		u.post(func() {
			e.busy = false
			e.set(r)
			if e.check {
				e.check = false
				if oerr == nil {
					u.checkStartExe(own)
				}
			}
			u.invalidate()
		})
	}()
}

// switchExplorer registers DuxNav as the replacement of the Explorer, or
// removes it, in the background; a failure shows a dialog, and the setting
// shows what is registered afterwards.
func (u *Window) switchExplorer(on bool) {
	e := &u.explorer
	if e.reg == nil || e.busy {
		return
	}
	e.busy = true
	reg := e.reg
	go func() {
		var err error
		if on {
			var exe string
			if exe, err = ownExe(); err == nil {
				err = reg.Enable(exe)
			}
		} else {
			err = reg.Disable()
		}
		r := readExplorerReg(reg)
		u.post(func() {
			e.busy = false
			e.set(r)
			if err != nil {
				title := "Cannot replace the Explorer"
				if !on {
					title = "Cannot give folders back to the Explorer"
				}
				u.showError(title, err.Error())
			}
			u.invalidate()
		})
	}()
}

// explorerRead is what readExplorerReg found.
type explorerRead struct {
	state shellreg.State
	exe   string
	err   error
	hooks []string
}

// readExplorerReg reads the registration and the hooks of other programs;
// it runs off the UI thread. Hooks that cannot be read count as none.
func readExplorerReg(reg explorerReg) explorerRead {
	var r explorerRead
	r.state, r.exe, r.err = reg.Status()
	r.hooks, _ = reg.Hooks()
	return r
}

// set takes what readExplorerReg found.
func (e *explorerState) set(r explorerRead) {
	e.known = true
	e.state, e.exe, e.err, e.hooks = r.state, r.exe, r.err, r.hooks
}

// checkStartExe asks, once both reads at start are done, whether this copy
// (own) should take over where the Explorer replacement or the start with
// Windows runs another program that was not kept before (W1b, W1c); one
// question for both. An update keeps the path and does not ask.
func (u *Window) checkStartExe(own string) {
	e, a := &u.explorer, &u.autostart
	if e.check || a.check {
		return // the other read is still to come
	}
	exOther, asOther := e.exe, a.exe
	ex := e.state != shellreg.Off && exOther != "" && !app.SamePath(exOther, own) && !app.SamePath(exOther, e.keep)
	as := a.state == autostart.On && asOther != "" && !app.SamePath(asOther, own) && !app.SamePath(asOther, a.keep)
	if !ex && !as {
		return
	}
	title := "Explorer replacement"
	var text string
	switch {
	case ex && as && app.SamePath(exOther, asOther):
		text = "Folders and Win+E open " + exOther + ", and Windows starts it at sign-in.\n"
	case ex && as:
		text = "Folders and Win+E open " + exOther + ".\nWindows starts " + asOther + " at sign-in.\n"
	case ex:
		text = "Folders and Win+E open " + exOther + ".\n"
	default:
		title = "Start with Windows"
		text = "Windows starts " + asOther + " at sign-in.\n"
	}
	u.ask(widget.Dialog{
		Title:   title,
		Text:    text + "Use this copy (" + own + ") instead?",
		Buttons: []string{"Use this copy", "Keep"},
		Cancel:  1,
	}, 0, func(r widget.DialogResult) {
		if r.Button == 0 {
			if ex {
				e.keep = ""
				u.switchExplorer(true)
			}
			if as {
				a.keep = ""
				u.switchAutostart(true)
			}
			return
		}
		if ex {
			e.keep = exOther
		}
		if as {
			a.keep = asOther
		}
	})
}

// ownExe returns the path of the running program, links resolved.
func ownExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

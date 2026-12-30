package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/shellreg"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// explorerReg is where the replacement of the Explorer is registered
// (shellreg.User; a fake in tests).
type explorerReg interface {
	Status() (shellreg.State, string, error)
	Enable(exe, label string) error
	SetLabel(exe, label string) error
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
	// label is the text of the context menu entry last written or found
	// right, "" if not known.
	label string
}

// explorerVerb is the entry for a folder in the context menu of the shell.
const explorerVerb i18n.Msg = "Open in DuxNav"

// labelExplorer gives the entry in the context menu of the shell the
// language of the interface, in the background, if the replacement is
// registered. It touches only an entry that runs this program. While a read
// or change runs it does nothing: their end calls it again. A failure is
// only logged, as the entry works in the old language too.
func (u *Window) labelExplorer() {
	e, label := &u.explorer, i18n.T(explorerVerb)
	if e.reg == nil || !e.known || e.busy || e.state == shellreg.Off || e.label == label {
		return
	}
	e.busy = true
	reg := e.reg
	go func() {
		exe, err := ownExe()
		if err == nil {
			err = reg.SetLabel(exe, label)
		}
		if err != nil {
			dlog.Errorf("explorer: the text of the context menu: %v", err)
		}
		u.post(func() {
			e.busy = false
			e.label = label   // after a failure too: once is enough
			u.labelExplorer() // the language may have changed meanwhile
			u.invalidate()
		})
	}()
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
		return i18n.T("Only available on Windows."), false
	case !e.known:
		return i18n.T("Reading what is registered…"), false
	case e.err != nil:
		return i18n.Tf("Cannot read what is registered: %v", e.err), true
	case e.state == shellreg.Partial:
		if e.exe == "" {
			return i18n.T("Only partly registered; switch on to repair."), true
		}
		return i18n.Tf("Only partly registered (%s); switch on to repair.", e.exe), true
	case e.state == shellreg.On && len(e.hooks) > 0:
		return i18n.Tf("Registered for %s. Another program hooks into the Explorer and may keep Win+E: %s.",
			e.exe, strings.Join(e.hooks, ", ")), true
	case e.state == shellreg.On:
		return i18n.Tf("Registered for %s.", e.exe), false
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
			u.labelExplorer()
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
	reg, label := e.reg, i18n.T(explorerVerb)
	go func() {
		var err error
		if on {
			var exe string
			if exe, err = ownExe(); err == nil {
				err = reg.Enable(exe, label)
			}
		} else {
			err = reg.Disable()
		}
		r := readExplorerReg(reg)
		u.post(func() {
			e.busy = false
			e.set(r)
			if err != nil {
				title := i18n.T("Cannot replace the Explorer")
				if !on {
					title = i18n.T("Cannot give folders back to the Explorer")
				}
				u.showError(title, i18n.ErrText(err))
			}
			e.label = "" // written anew or gone
			u.labelExplorer()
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
	title := i18n.T("Explorer replacement")
	var text string
	switch {
	case ex && as && app.SamePath(exOther, asOther):
		text = i18n.Tf("Folders and Win+E open %s, and Windows starts it at sign-in.\nUse this copy (%s) instead?", exOther, own)
	case ex && as:
		text = i18n.Tf("Folders and Win+E open %s.\nWindows starts %s at sign-in.\nUse this copy (%s) instead?", exOther, asOther, own)
	case ex:
		text = i18n.Tf("Folders and Win+E open %s.\nUse this copy (%s) instead?", exOther, own)
	default:
		title = i18n.T("Start with Windows")
		text = i18n.Tf("Windows starts %s at sign-in.\nUse this copy (%s) instead?", asOther, own)
	}
	u.ask(widget.Dialog{
		Title:   title,
		Text:    text,
		Buttons: []string{i18n.T("Use this copy"), i18n.T("Keep")},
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

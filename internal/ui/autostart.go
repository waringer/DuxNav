package ui

import (
	"runtime"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/autostart"
)

// autostartReg is where the start with Windows is registered
// (autostart.User; a fake in tests).
type autostartReg interface {
	Status() (autostart.State, string, error)
	Enable(exe string) error
	Disable() error
}

// autostartState is the start with Windows as last read; the setting
// system.autostart shows it and is not in settings.json (W1c).
type autostartState struct {
	reg   autostartReg
	known bool // read at least once
	busy  bool // a read or change runs
	state autostart.State
	exe   string // the program the entry starts
	err   error  // of the last read
	// check takes part in the check at start whether this copy should take
	// over entries that run another program (checkStartExe).
	check bool
	keep  string // the other program to keep without asking (session)
}

const autostartPath = "system.autostart"

// autostartSetting is the setting system.autostart of the page System.
var autostartSetting = settingDef{
	page: setPageSystem, path: autostartPath, label: "Start with Windows",
	help: "DuxNav starts when you sign in to Windows. Only for this user; the Task Manager lists it under Startup apps. " +
		"Not saved in settings.json: it shows what Windows has registered.",
	extOn:    func(u *Window) bool { return u.autostart.state == autostart.On },
	extSet:   func(u *Window, on bool) { u.switchAutostart(on) },
	extReady: func(u *Window) bool { return u.autostart.known && !u.autostart.busy && u.autostart.reg != nil },
	note:     autostartNote,
}

// startMinimizedSetting is system.startMinimized, in settings.json; it is
// grey while DuxNav does not start with Windows.
var startMinimizedSetting = settingDef{
	page: setPageSystem, path: "system.startMinimized", label: "Start minimized",
	help:     "When Windows starts DuxNav at sign-in, the window opens minimized in the taskbar. A start by hand opens it as usual.",
	isOn:     func(s *app.Settings) bool { return s.System.StartMinimized },
	switchTo: func(s *app.Settings, on bool) { s.System.StartMinimized = on },
	greyWhen: func(u *Window) bool { return u.autostart.state != autostart.On },
}

// autostartNote says how the start with Windows stands.
func autostartNote(u *Window) (string, bool) {
	a := &u.autostart
	switch {
	case runtime.GOOS != "windows":
		return i18n.T("Only available on Windows."), false
	case !a.known:
		return i18n.T("Reading what is registered…"), false
	case a.err != nil:
		return i18n.Tf("Cannot read what is registered: %v", a.err), true
	case a.state == autostart.Disabled:
		return i18n.Tf("Disabled in the Task Manager (%s); switch on to enable it again.", a.exe), true
	case a.state == autostart.On:
		return i18n.Tf("Starts %s.", a.exe), false
	}
	return "", false
}

// autostartRead is what Status found.
type autostartRead struct {
	state autostart.State
	exe   string
	err   error
}

func readAutostartReg(reg autostartReg) autostartRead {
	var r autostartRead
	r.state, r.exe, r.err = reg.Status()
	return r
}

// set takes what readAutostartReg found.
func (a *autostartState) set(r autostartRead) {
	a.known = true
	a.state, a.exe, a.err = r.state, r.exe, r.err
}

// readAutostart reads the start with Windows in the background.
func (u *Window) readAutostart() {
	a := &u.autostart
	if a.reg == nil || a.busy {
		return
	}
	a.busy = true
	reg := a.reg
	go func() {
		r := readAutostartReg(reg)
		own, oerr := ownExe()
		u.post(func() {
			a.busy = false
			a.set(r)
			if a.check {
				a.check = false
				if oerr == nil {
					u.checkStartExe(own)
				}
			}
			u.invalidate()
		})
	}()
}

// switchAutostart makes DuxNav start with Windows, or not, in the
// background; switching on also enables an entry the Task Manager has
// disabled. A failure shows a dialog.
func (u *Window) switchAutostart(on bool) {
	a := &u.autostart
	if a.reg == nil || a.busy {
		return
	}
	a.busy = true
	reg := a.reg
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
		r := readAutostartReg(reg)
		u.post(func() {
			a.busy = false
			a.set(r)
			if err != nil {
				title := i18n.T("Cannot start DuxNav with Windows")
				if !on {
					title = i18n.T("Cannot stop starting DuxNav with Windows")
				}
				u.showError(title, i18n.ErrText(err))
			}
			u.invalidate()
		})
	}()
}

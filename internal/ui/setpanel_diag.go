package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/diag/dump"
	"github.com/waringer/DuxNav/internal/diag/pprofsrv"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/version"
)

// The page Diagnostics of the panel "Settings": the profiling server
// (pprof) and its port, a text field (settingDef.field).

// pprofEnvAddr returns the address of DUXNAV_PPROF, "" if it is not set;
// a variable for the tests. cmd/duxnav starts that server; the settings
// have no effect then.
var pprofEnvAddr = func() string { return os.Getenv(pprofsrv.Env) }

// pprofCtl is the profiling server of the settings: it is started,
// moved and stopped on a goroutine (applyPprof), and what it did comes
// back through u.post.
type pprofCtl struct {
	srv  pprofsrv.Server
	seq  uint64 // of the last change asked for
	addr string // where it runs, as last reported; "" if it does not
	err  error  // why it could not start, as last reported
}

// pprofWanted returns the address the server should run at with the
// settings s, "" for none.
func pprofWanted(s *app.Settings) string {
	if !s.Diagnostics.Pprof {
		return ""
	}
	port, _ := s.Diagnostics.PprofPortOf()
	return pprofsrv.Addr(port)
}

// applyPprof starts, moves or stops the server as the settings say, on
// a goroutine; a server that cannot start shows a dialog with the reason.
// Nothing happens while DUXNAV_PPROF is set.
func applyPprof(u *Window) {
	if pprofEnvAddr() != "" {
		return
	}
	c := &u.pprof
	want := pprofWanted(&u.settings)
	c.seq++
	seq := c.seq
	go func() {
		addr, err := c.srv.Set(seq, want)
		u.post(func() {
			if seq != c.seq {
				return // a later change is on its way
			}
			c.addr, c.err = addr, err
			if err != nil {
				u.pprofFailed(want, err)
			}
			u.invalidate()
		})
	}()
}

// pprofFailed shows the dialog about a server that cannot listen on addr.
func (u *Window) pprofFailed(addr string, err error) {
	u.showError(i18n.T("Profiling server"), i18n.Tf("The profiling server cannot listen on %s:\n%v\n\nChoose another port on the page %s of the settings.", addr, err, i18n.T(setPageNames[setPageDiagnostics])))
}

// pprofEnabled reports whether the settings of the server have an effect:
// not while DUXNAV_PPROF is set.
func pprofEnabled(*app.Settings) bool { return pprofEnvAddr() == "" }

// pprofNote is the line below the switch of the server: where it runs,
// why not, or that DUXNAV_PPROF takes precedence; bad says it is an error.
func pprofNote(u *Window) (text string, bad bool) {
	if a := pprofEnvAddr(); a != "" {
		//i18n:skip the variable
		return i18n.Tf("%s is set and takes precedence over these settings.", pprofsrv.Env+"="+a), false
	}
	switch c := &u.pprof; {
	case c.addr != "":
		return i18n.Tf("Running at %s", pprofsrv.URL(c.addr)), false
	case c.err != nil:
		return i18n.Tf("Not running: %v", c.err), true
	}
	return i18n.T("Not running."), false
}

// pprofPortValue is diagnostics.pprofPort of s as a value of the panel.
func pprofPortValue(s *app.Settings) string {
	port, _ := s.Diagnostics.PprofPortOf()
	return strconv.Itoa(port)
}

// setField is a setting typed into a field (settingDef.field), such as a
// port: Enter, Tab or leaving the field applies the text; one that
// settingDef.free does not take stays, with a hint below the field.
type setField struct {
	edit    dwidget.FilterField
	focused bool   // the field had the focus in the last frame
	off     bool   // grey: no stop of Tab
	hint    error  // why the text was not applied; nil if nothing is wrong
	shown   string // the value last put into the field
}

// show puts value v into the field.
func (f *setField) show(v string) {
	f.edit.Set(v)
	f.shown = v
}

// init opens the field of d on first use, with the value of s. The label
// is that of the language now.
func (f *setField) init(d settingDef, s *app.Settings) {
	f.edit.Label = i18n.T(d.column)
	if f.edit.Open() {
		return
	}
	f.edit.Framed = true
	f.show(d.get(s))
}

// tags are the focus stops of the field: none while it is grey.
func (f *setField) tags() []event.Tag {
	if f.off {
		return nil
	}
	return []event.Tag{f.edit.Tag()}
}

// reset shows the value of s again and drops the hint.
func (f *setField) reset(d settingDef, s *app.Settings) {
	f.hint = nil
	if f.edit.Open() {
		f.show(d.get(s))
	}
}

// setFieldEvents handles the input of the field of setting i.
func (u *Window) setFieldEvents(gtx layout.Context, i int) {
	p := &u.setPanel
	d := settingDefs[i]
	f := &p.fields[i]
	f.init(d, &u.settings)
	f.off = d.isOff(&u.settings, u.settingsLocked != nil)
	f.edit.Off = f.off
	// A click on the folders takes one; the press may take the focus,
	// which the field keeps (and applies nothing yet).
	comp := d.dir && p.dirField == i
	took := false
	if comp {
		if k, ok := p.dirComp.Clicks(gtx); ok {
			p.dirComp.Take(f.edit.Editor(), k)
			gtx.Execute(key.FocusCmd{Tag: f.edit.Tag()})
			took = true
		}
	}
	was := f.focused
	f.focused = took || f.edit.Focused(gtx)
	keys := u.toolPanelKeys()
	f.edit.Pass = append(filterPassKeys(keys), ctrlTabFilter(nil), ctrlFFilter(nil))
	if comp {
		f.edit.Pass = append(f.edit.Pass, key.Filter{Name: key.NameSpace, Required: key.ModShortcut})
	}
	for _, e := range f.edit.Update(gtx) {
		if comp && p.setDirKey(e, f) {
			continue // the list's: select, take, close it
		}
		switch e.Kind {
		case dwidget.FilterChanged:
			if f.off {
				f.show(d.get(&u.settings))
			}
		case dwidget.FilterKey:
			if e.Key.Name == key.NameReturn || e.Key.Name == key.NameEnter {
				u.commitSetField(i)
			}
		case dwidget.FilterPass:
			u.runSettingsKey(gtx, keys, e.Key)
			if !p.show {
				return
			}
		case dwidget.FilterEscape:
			// First the text typed, then the search, then the panel.
			switch {
			case f.edit.Text() != d.get(&u.settings) || f.hint != nil:
				f.reset(d, &u.settings)
			case p.searching():
				u.escapeSettingsSearch()
			default:
				u.closeSettingsPanel(gtx)
				return
			}
		case dwidget.FilterLeave:
			// Tab: on to the next stop; leaving applies the text.
			stops := u.settingsFocusStops()
			if k := slices.Index(stops, f.edit.Tag()); k >= 0 {
				gtx.Execute(key.FocusCmd{Tag: stops[(k+1)%len(stops)]})
			}
		}
	}
	if was && !f.focused {
		u.commitSetField(i)
	}
	if d.dir {
		u.completeSetDir(gtx, i)
	}
	// As it is now, also after Setting, unless something is typed there.
	typed := f.hint != nil || f.focused && f.edit.Text() != f.shown
	if cur := d.get(&u.settings); !typed && f.edit.Text() != cur {
		f.show(cur)
	}
}

// commitSetField applies the text of the field of setting i and reports
// whether it is applied; if settingDef.free does not take it, the field
// keeps it and shows settingDef.fieldHint below.
func (u *Window) commitSetField(i int) bool {
	d := settingDefs[i]
	f := &u.setPanel.fields[i]
	if f.off {
		return true
	}
	t := strings.TrimSpace(f.edit.Text())
	if t == d.get(&u.settings) {
		f.reset(d, &u.settings)
		return true
	}
	v, ok := d.free(t)
	if !ok {
		f.hint = d.fieldHint
		u.invalidate()
		return false
	}
	f.hint = nil
	u.setSetting(d, v)
	f.show(d.get(&u.settings))
	return true
}

// leaveSetFields applies the fields of the form with text typed into them,
// for leaving the page or closing the panel; if one keeps its text (it
// cannot be applied), it gets the focus and leaveSetFields reports false.
func (u *Window) leaveSetFields(gtx layout.Context) bool {
	p := &u.setPanel
	if len(p.fields) != len(settingDefs) {
		return true
	}
	for _, i := range p.formItems() {
		if i < 0 || !settingDefs[i].field {
			continue
		}
		if f := &p.fields[i]; f.edit.Open() && !u.commitSetField(i) {
			gtx.Execute(key.FocusCmd{Tag: f.edit.Tag()})
			return false
		}
	}
	return true
}

// resetSetFields shows the values of the settings in all fields again,
// dropping what was typed (the panel is hidden).
func (u *Window) resetSetFields() {
	p := &u.setPanel
	for i := range p.fields {
		p.fields[i].reset(settingDefs[i], &u.settings)
	}
}

// diagnosticsCmd is the name of the command Diagnostics.
const diagnosticsCmd = "Diagnostics"

// dumpNow is the time of a goroutine dump; a variable for the tests.
var dumpNow = time.Now

// The values of Diagnostics FOLDER SHOW=…: the entry the cursor goes to.
const (
	showLog  = "log"
	showDump = "dump"
)

// The buttons of the dialog after a dump.
const (
	dumpShow = iota
	dumpOK
)

// registerDiagnosticsCommand registers Diagnostics:
//   - DUMP writes a goroutine dump to the configuration folder and shows
//     its path;
//   - PPROF opens the page of the profiling server in the browser;
//   - LOG opens duxnav.log with its application;
//   - FOLDER shows the configuration folder in a new tab, the cursor on the
//     log or (SHOW=dump) on the newest dump; an open panel Settings closes.
func registerDiagnosticsCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: diagnosticsCmd,
		Args: append(flags("DUMP", "PPROF", "LOG", "FOLDER"),
			command.ArgSpec{Name: "SHOW", Kind: command.Enum, Values: []string{showLog, showDump}}),
		CheckArgs: func(a command.Args) error {
			what, err := one(diagnosticsCmd, a, "DUMP", "PPROF", "LOG", "FOLDER")
			if err == nil && a.Has("SHOW") && what != "FOLDER" {
				err = fmt.Errorf("%s: SHOW needs FOLDER", diagnosticsCmd)
			}
			return err
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if a.Has("PPROF") && pprofURL(c.u) == "" {
				return i18n.Errorf("%w: the profiling server is not running", command.ErrDisabled)
			}
			return nil
		},
		Run: runDiagnostics,
	})
}

func runDiagnostics(c *cmdCtx, a command.Args) error {
	u := c.u
	switch {
	case a.Has("PPROF"):
		url := pprofURL(u)
		if url == "" {
			return i18n.Errorf("the profiling server is not running")
		}
		return c.laterWait(func() (func() error, error) {
			return func() error { return nil }, app.OpenURL(url)
		})
	case a.Has("LOG"):
		return c.laterWait(func() (func() error, error) {
			path, err := config.LogPath()
			if err == nil {
				_, err = app.OpenPath(path, true)
			}
			return func() error { return nil }, err
		})
	case a.Has("FOLDER"):
		dumps := a.String("SHOW") == showDump
		return c.later(func() (func() error, error) {
			path, err := diagnosticsFile(dumps)
			if err != nil {
				return nil, err
			}
			return func() error {
				u.showConfigFile(c.p, path)
				return nil
			}, nil
		})
	}
	return c.later(func() (func() error, error) {
		path, err := writeGoroutineDump()
		if err != nil {
			return nil, err
		}
		return func() error {
			d := dwidget.Dialog{Title: i18n.T("Goroutine dump"), Text: i18n.Tf("Written to:\n%s", path),
				Buttons: []string{i18n.T("Show in folder"), i18n.T("OK")}, Cancel: dumpOK}
			u.ask(d, dumpOK, func(r dwidget.DialogResult) {
				if r.Button == dumpShow {
					u.showConfigFile(c.p, path)
				}
			})
			return nil
		}, nil
	})
}

// pprofURL returns the address of the page of the running profiling
// server, that of DUXNAV_PPROF if it is set; "" if none runs.
func pprofURL(u *Window) string {
	if a := pprofEnvAddr(); a != "" {
		return pprofsrv.URL(a)
	}
	if a := u.pprof.addr; a != "" {
		return pprofsrv.URL(a)
	}
	return ""
}

// diagnosticsFile returns the file Diagnostics FOLDER shows: the newest
// dump with dumps if there is one, else the log. It touches the disk: not
// on the UI thread.
func diagnosticsFile(dumps bool) (string, error) {
	path, err := config.LogPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); err != nil {
		return "", err
	}
	if dumps {
		if d, err := dump.Newest(dir); err != nil {
			return "", err
		} else if d != "" {
			return d, nil
		}
	}
	return path, nil
}

// showConfigFile closes the panel Settings and shows the folder of path
// in a new tab of the lister of p, the cursor on path.
func (u *Window) showConfigFile(p paneParts, path string) {
	if u.setPanel.show {
		u.hideSettingsPanel()
	}
	u.addTab(p.idx, filepath.Dir(path), u.ws.Panes[p.idx].Current, true, p.l).Reveal(path)
	u.focusList = true
	u.invalidate()
}

// writeGoroutineDump writes a goroutine dump to the configuration folder,
// creating it if need be, and returns its path. It touches the disk: not
// on the UI thread.
func writeGoroutineDump() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	now := dumpNow()
	header := "DuxNav " + version.Version() + ", " + version.Platform() + " - " + now.Format("2006-01-02 15:04:05")
	return dump.WriteGoroutines(dir, now, header)
}

// applyLogLevel sets the level of the log as the settings say.
func applyLogLevel(u *Window) {
	l, _ := dlog.ParseLevel(u.settings.Diagnostics.LogLevelOf())
	dlog.SetLevel(l)
}

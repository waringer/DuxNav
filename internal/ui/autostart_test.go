package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	gioapp "gioui.org/app"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/shellreg"
)

// fakeAutostartReg keeps the start with Windows in memory.
type fakeAutostartReg struct {
	mu       sync.Mutex
	state    autostart.State
	exe      string
	enabled  []string // the executables Enable got
	disabled int
}

func (f *fakeAutostartReg) Status() (autostart.State, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.exe, nil
}

func (f *fakeAutostartReg) Enable(exe string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, exe)
	f.state, f.exe = autostart.On, exe
	return nil
}

func (f *fakeAutostartReg) Disable() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disabled++
	f.state, f.exe = autostart.Off, ""
	return nil
}

// TestAutostartSetting: system.autostart shows what is registered, is not
// saved in settings.json, warns when the Task Manager disabled it, and
// switching on enables it again; Start minimized is grey while off (W1c).
func TestAutostartSetting(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	fake := &fakeAutostartReg{}
	u.autostart.reg = fake
	x := u.toolbarTarget()
	line := "Settings " + autostartPath + "=toggle"
	minLine := "Settings system.startMinimized=toggle"
	ctx := func() *cmdCtx { return &cmdCtx{cmdTarget: x, u: u} }
	if err := commands.Check(ctx(), line); err == nil {
		t.Fatal("toggle available before the state is read")
	}
	u.readAutostart()
	d.waitFor("read", func() bool { return u.autostart.known && !u.autostart.busy })
	if autostartSetting.on(u) {
		t.Fatal("on before switched")
	}
	if !startMinimizedSetting.greyIn(u, false) || commands.Check(ctx(), minLine) == nil {
		t.Fatal("Start minimized not grey while the autostart is off")
	}

	if err := commands.Run(ctx(), line); err != nil {
		t.Fatal(err)
	}
	d.waitFor("enabled", func() bool { return !u.autostart.busy && u.autostart.state == autostart.On })
	exe, _ := ownExe()
	if len(fake.enabled) != 1 || fake.enabled[0] != exe {
		t.Fatalf("Enable got %q, want %q", fake.enabled, exe)
	}
	if note, bad := autostartNote(u); bad || !strings.Contains(note, exe) {
		t.Fatalf("note %q %v", note, bad)
	}
	if startMinimizedSetting.greyIn(u, false) {
		t.Fatal("Start minimized grey while the autostart is on")
	}
	if err := commands.Run(ctx(), minLine); err != nil {
		t.Fatal(err)
	}
	if !u.settings.System.StartMinimized {
		t.Fatal("Start minimized not switched on")
	}
	u.settingsSaver.wait()
	data, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(data), `"autostart"`) || !strings.Contains(string(data), `"startMinimized": true`) {
		t.Fatalf("settings.json: %s %v", data, err)
	}

	// Disabled in the Task Manager: off, with a warning; switching on
	// enables it again.
	fake.mu.Lock()
	fake.state = autostart.Disabled
	fake.mu.Unlock()
	u.readAutostart()
	d.waitFor("read disabled", func() bool { return !u.autostart.busy && u.autostart.state == autostart.Disabled })
	if autostartSetting.on(u) {
		t.Fatal("on while disabled in the Task Manager")
	}
	if note, bad := autostartNote(u); !bad || !strings.Contains(note, "Task Manager") {
		t.Fatalf("note %q %v", note, bad)
	}
	if err := commands.Run(ctx(), line); err != nil {
		t.Fatal(err)
	}
	d.waitFor("enabled again", func() bool { return !u.autostart.busy && u.autostart.state == autostart.On })
	if len(fake.enabled) != 2 {
		t.Fatalf("Enable ran %d times", len(fake.enabled))
	}

	if err := commands.Run(ctx(), line); err != nil {
		t.Fatal(err)
	}
	d.waitFor("disabled", func() bool { return !u.autostart.busy && u.autostart.state == autostart.Off })
	if fake.disabled != 1 {
		t.Fatalf("Disable ran %d times", fake.disabled)
	}

	// =on takes over the entry of another copy, =off removes one the Task
	// Manager has disabled.
	other := filepath.Join(t.TempDir(), "duxnav.exe")
	for _, c := range []struct {
		state autostart.State
		v     string
		want  autostart.State
		exe   string
	}{
		{autostart.On, "on", autostart.On, exe},
		{autostart.Disabled, "off", autostart.Off, ""},
	} {
		fake.mu.Lock()
		fake.state, fake.exe = c.state, other
		fake.mu.Unlock()
		u.readAutostart()
		d.waitFor("read other", func() bool { return !u.autostart.busy && u.autostart.exe == other })
		if err := commands.Run(ctx(), "Settings "+autostartPath+"="+c.v); err != nil {
			t.Fatal(err)
		}
		d.waitFor("switched", func() bool { return !u.autostart.busy })
		if u.autostart.state != c.want || u.autostart.exe != c.exe {
			t.Fatalf("=%s: %v %q, want %v %q", c.v, u.autostart.state, u.autostart.exe, c.want, c.exe)
		}
	}
}

// TestAutostartStartCheck: another program in the start with Windows asks
// too; with the Explorer replacement on the same program it is one
// question for both (W1c).
func TestAutostartStartCheck(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	own, err := ownExe()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "duxnav.exe")
	as := &fakeAutostartReg{state: autostart.On, exe: other}
	ex := &fakeExplorerReg{state: shellreg.On, exe: other}
	u.autostart.reg = as
	u.explorer.reg = ex
	start := func() {
		t.Helper()
		u.explorer.check, u.autostart.check = true, true
		u.readExplorer()
		u.readAutostart()
		d.waitFor("read", func() bool {
			return !u.explorer.check && !u.autostart.check && !u.explorer.busy && !u.autostart.busy
		})
		d.frame()
	}

	start()
	d.dialogIs("Explorer replacement")
	if !strings.Contains(u.dlg.Text, "starts it at sign-in") || !strings.Contains(u.dlg.Text, own) {
		t.Fatalf("text %q", u.dlg.Text)
	}
	d.key(key.NameEscape, 0) // Keep
	d.waitFor("closed", func() bool { return !u.dlg.IsOpen() })
	if s := u.Snapshot(); s.AutostartKeep != other || s.ExplorerKeep != other {
		t.Fatalf("session keeps %q %q", s.ExplorerKeep, s.AutostartKeep)
	}
	start()
	if u.dlg.IsOpen() {
		t.Fatal("asked again for a kept program")
	}

	// Only the autostart runs another program: its own question; Use this
	// copy switches only it.
	ex.mu.Lock()
	ex.exe = own
	ex.mu.Unlock()
	as.mu.Lock()
	as.exe = filepath.Join(t.TempDir(), "duxnav.exe")
	as.mu.Unlock()
	start()
	d.dialogIs("Start with Windows")
	d.key(key.NameReturn, 0)
	d.waitFor("enabled", func() bool { return !u.autostart.busy && len(as.enabled) == 1 })
	if as.enabled[0] != own || u.autostart.keep != "" || len(ex.enabled) != 0 {
		t.Fatalf("autostart enabled %q keep %q, explorer enabled %q", as.enabled, u.autostart.keep, ex.enabled)
	}

	// Disabled in the Task Manager: no question, the user switched it off.
	as.mu.Lock()
	as.state, as.exe = autostart.Disabled, other+"x"
	as.mu.Unlock()
	start()
	if u.dlg.IsOpen() {
		t.Fatal("asked for an entry disabled in the Task Manager")
	}
}

// TestStartMode: the window opens minimized only when Windows started
// DuxNav and Start minimized is on; a maximized window stays maximized.
func TestStartMode(t *testing.T) {
	maxed := &WindowPlacement{Width: 800, Height: 600, Maximized: true}
	normal := &WindowPlacement{Width: 800, Height: 600}
	for _, c := range []struct {
		atSignIn, minimized bool
		p                   *WindowPlacement
		want                gioapp.WindowMode
	}{
		{true, true, maxed, gioapp.Minimized},
		{true, true, nil, gioapp.Minimized},
		{true, false, maxed, gioapp.Maximized},
		{false, true, maxed, gioapp.Maximized},
		{false, true, normal, gioapp.Windowed},
		{true, false, nil, gioapp.Windowed},
	} {
		if got := startMode(c.atSignIn, c.minimized, c.p); got != c.want {
			t.Errorf("startMode(%v, %v, %+v) = %v, want %v", c.atSignIn, c.minimized, c.p, got, c.want)
		}
	}
}

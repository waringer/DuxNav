package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/platform/shellreg"
)

// fakeExplorerReg keeps the replacement of the Explorer in memory.
type fakeExplorerReg struct {
	mu        sync.Mutex
	state     shellreg.State
	exe       string
	enableErr error
	enabled   []string // the executables Enable got
	disabled  int
	hooks     []string
}

func (f *fakeExplorerReg) Status() (shellreg.State, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.exe, nil
}

func (f *fakeExplorerReg) Enable(exe string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, exe)
	if f.enableErr != nil {
		f.state, f.exe = shellreg.Partial, exe
		return f.enableErr
	}
	f.state, f.exe = shellreg.On, exe
	return nil
}

func (f *fakeExplorerReg) Hooks() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hooks, nil
}

func (f *fakeExplorerReg) Disable() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disabled++
	f.state, f.exe = shellreg.Off, ""
	return nil
}

// TestExplorerSetting: shell.replaceExplorer shows what is registered, is
// grey until read, switches through Settings and is not saved in
// settings.json; a failure shows a dialog.
func TestExplorerSetting(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	fake := &fakeExplorerReg{}
	u.explorer.reg = fake
	x := u.toolbarTarget()
	line := "Settings " + explorerPath + "=toggle"
	run := func() {
		t.Helper()
		if err := commands.Run(&cmdCtx{cmdTarget: x, u: u}, line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	if err := commands.Check(&cmdCtx{cmdTarget: x, u: u}, line); err == nil {
		t.Fatal("toggle available before the state is read")
	}
	u.readExplorer()
	d.waitFor("read", func() bool { return u.explorer.known && !u.explorer.busy })
	if explorerSetting.on(u) || commands.Checked(&cmdCtx{cmdTarget: x, u: u}, line) {
		t.Fatal("on before switched")
	}

	run()
	d.waitFor("enabled", func() bool { return !u.explorer.busy && u.explorer.state == shellreg.On })
	exe, _ := ownExe()
	if len(fake.enabled) != 1 || fake.enabled[0] != exe {
		t.Fatalf("Enable got %q, want %q", fake.enabled, exe)
	}
	if !explorerSetting.on(u) || !commands.Checked(&cmdCtx{cmdTarget: x, u: u}, line) {
		t.Fatal("not on after switching")
	}
	if note, bad := explorerNote(u); bad || !strings.Contains(note, exe) {
		t.Fatalf("note %q %v", note, bad)
	}
	u.settingsSaver.wait()
	if data, err := os.ReadFile(file); err != nil || strings.Contains(string(data), "replaceExplorer") {
		t.Fatalf("settings.json: %s %v", data, err)
	}

	run()
	d.waitFor("disabled", func() bool { return !u.explorer.busy && u.explorer.state == shellreg.Off })
	if fake.disabled != 1 {
		t.Fatalf("Disable ran %d times", fake.disabled)
	}

	fake.enableErr = errors.New("access denied")
	run()
	d.waitFor("failure", func() bool { return !u.explorer.busy && u.dlg.IsOpen() })
	if !strings.Contains(u.dlg.Title, "Cannot replace") || !strings.Contains(u.dlg.Text, "access denied") {
		t.Fatalf("dialog %q: %q", u.dlg.Title, u.dlg.Text)
	}
	if u.explorer.state != shellreg.Partial {
		t.Fatalf("state %v after the failure, want what was read", u.explorer.state)
	}
	if _, bad := explorerNote(u); !bad {
		t.Fatal("a partial registration is no warning")
	}
	if explorerSetting.on(u) {
		t.Fatal("a partial registration counts as on")
	}

	// A ShellExecute hook of another program (Directory Opus) keeps Win+E:
	// the note warns while the replacement is on, read on the next read.
	fake.enableErr = nil
	fake.hooks = []string{`C:\Opus\dopuslib.dll`}
	run() // toggle repairs the partial state
	d.waitFor("enabled with a hook", func() bool { return !u.explorer.busy && u.explorer.state == shellreg.On })
	if note, bad := explorerNote(u); !bad || !strings.Contains(note, `C:\Opus\dopuslib.dll`) || !strings.Contains(note, exe) {
		t.Fatalf("note with a hook %q %v", note, bad)
	}
	fake.hooks = nil
	u.readExplorer()
	d.waitFor("hook gone", func() bool { return !u.explorer.busy && len(u.explorer.hooks) == 0 })
	if note, bad := explorerNote(u); bad {
		t.Fatalf("note without a hook %q", note)
	}

	// =on takes over the entries of another copy, =off removes what is left
	// of a partial registration.
	set := func(v string) {
		t.Helper()
		if err := commands.Run(&cmdCtx{cmdTarget: x, u: u}, "Settings "+explorerPath+"="+v); err != nil {
			t.Fatal(err)
		}
		d.waitFor("switched "+v, func() bool { return !u.explorer.busy })
	}
	fake.exe = filepath.Join(t.TempDir(), "duxnav.exe")
	u.readExplorer()
	d.waitFor("other copy", func() bool { return !u.explorer.busy && u.explorer.exe == fake.exe })
	set("on")
	if u.explorer.exe != exe {
		t.Fatalf("=on left the entries with %q", u.explorer.exe)
	}
	fake.state, fake.exe = shellreg.Partial, ""
	u.readExplorer()
	d.waitFor("partial", func() bool { return !u.explorer.busy && u.explorer.state == shellreg.Partial })
	if note, bad := explorerNote(u); !bad || strings.Contains(note, "()") {
		t.Fatalf("note without a program %q", note)
	}
	set("off")
	if fake.disabled != 2 || u.explorer.state != shellreg.Off {
		t.Fatalf("=off on a partial registration: Disable ran %d times, state %v", fake.disabled, u.explorer.state)
	}
}

// TestExplorerStartCheck: at start, entries that run another program ask
// whether this copy takes over; Keep is remembered in the session, the own
// program and a kept one do not ask (W1b).
func TestExplorerStartCheck(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	own, err := ownExe()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "duxnav.exe")
	fake := &fakeExplorerReg{state: shellreg.On, exe: other}
	u.explorer.reg = fake
	start := func() {
		t.Helper()
		u.explorer.check = true
		u.readExplorer()
		d.waitFor("read", func() bool { return !u.explorer.check && !u.explorer.busy })
		d.frame()
	}

	start()
	d.dialogIs("Explorer replacement")
	if !strings.Contains(u.dlg.Text, other) || !strings.Contains(u.dlg.Text, own) {
		t.Fatalf("text %q", u.dlg.Text)
	}
	d.key(key.NameEscape, 0) // Keep
	d.waitFor("closed", func() bool { return !u.dlg.IsOpen() })
	if s := u.Snapshot(); s.ExplorerKeep != other {
		t.Fatalf("session keeps %q, want %q", s.ExplorerKeep, other)
	}
	start()
	if u.dlg.IsOpen() || len(fake.enabled) != 0 {
		t.Fatal("asked again for a kept program")
	}

	// The own program (an update keeps the path) does not ask.
	fake.exe = own
	start()
	if u.dlg.IsOpen() {
		t.Fatal("asked for the own program")
	}

	// Another program: Use this copy registers the own one.
	fake.exe = filepath.Join(t.TempDir(), "duxnav.exe")
	start()
	d.dialogIs("Explorer replacement")
	d.key(key.NameReturn, 0)
	d.waitFor("enabled", func() bool { return !u.explorer.busy && len(fake.enabled) == 1 })
	if fake.enabled[0] != own || u.explorer.exe != own || u.explorer.keep != "" {
		t.Fatalf("enabled %q exe %q keep %q", fake.enabled, u.explorer.exe, u.explorer.keep)
	}
	// A later read of the page does not check again.
	fake.exe = other
	u.readExplorer()
	d.waitFor("read", func() bool { return !u.explorer.busy })
	d.frame()
	if u.dlg.IsOpen() {
		t.Fatal("checked on a later read")
	}
}

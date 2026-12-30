package ui

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/diag/dump"
	"github.com/waringer/DuxNav/internal/diag/pprofsrv"
)

// freePort returns a loopback port nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// pprofAnswers reports whether a pprof server at port answers with the
// goroutines.
func pprofAnswers(port int) bool {
	c := http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(pprofsrv.URL(pprofsrv.Addr(port)) + "goroutine?debug=2")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode == http.StatusOK && strings.Contains(string(body), "goroutine ")
}

// TestDiagnosticsPprof: the page Diagnostics starts, moves and stops the
// profiling server at once; the port is typed into a field that takes
// only ports from 1024 on, a bad one stays there with a hint; a port in
// use shows a dialog.
func TestDiagnosticsPprof(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	t.Cleanup(u.pprof.srv.Stop)
	x := u.toolbarTarget()
	run := func(line string) error {
		t.Helper()
		err := u.runCommandOn(d.gtx(), x, line, nil)
		d.settle()
		return err
	}
	must := func(line string) {
		t.Helper()
		if err := run(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	saved := func(key string) any {
		t.Helper()
		s, _ := savedSettings(t, u, file)["diagnostics"].(map[string]any)
		return s[key]
	}
	note := func() string {
		t.Helper()
		s, _ := pprofNote(u)
		return s
	}
	fi := defIndex(t, "diagnostics.pprofPort")
	var f *setField // once the panel made them

	// The page: the switch, then the port field.
	d.openSettings()
	must("Settings PAGE=diagnostics")
	d.settleFocus()
	if p.pages.Value != setPageDiagnostics {
		t.Fatalf("page %d", p.pages.Value)
	}
	f = &p.fields[fi]
	if f.edit.Text() != "6060" || note() != "Not running." {
		t.Fatalf("start: port %q, note %q", f.edit.Text(), note())
	}
	d.key(key.NameTab, 0) // the switch
	d.key(key.NameTab, 0) // the field
	d.settleFocus()
	if !f.focused {
		t.Fatal("Tab, Tab: the field has no focus")
	}

	// A good port: Enter applies it, also while the server is off.
	port := freePort(t)
	typePort := func(s string) {
		t.Helper()
		d.key("A", key.ModShortcut)
		d.typeText(s)
	}
	typePort(strconv.Itoa(port))
	d.key(key.NameReturn, 0)
	if got, _ := u.settings.Diagnostics.PprofPortOf(); got != port || saved("pprofPort") != float64(port) || f.hint != nil {
		t.Fatalf("port %d: settings %d, saved %v, hint %v", port, got, saved("pprofPort"), f.hint)
	}
	// Leaving the field with Tab applies it as well.
	typePort("5000")
	d.key(key.NameTab, 0)
	d.settleFocus()
	if got, _ := u.settings.Diagnostics.PprofPortOf(); got != 5000 || f.focused || p.focusedStop() != slices.Index(p.focusStops(), p.groups[defIndex(t, "diagnostics.logLevel")].Tag()) {
		t.Fatalf("Tab: settings %d, field focused %v, stop %d is not the log level", got, f.focused, p.focusedStop())
	}
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	typePort(strconv.Itoa(port))
	d.key(key.NameReturn, 0)
	if got, _ := u.settings.Diagnostics.PprofPortOf(); got != port {
		t.Fatalf("back to %d: %d", port, got)
	}

	// Bad ports stay in the field with the hint; nothing changes, also
	// on leaving it or the page; Esc brings back the value.
	for _, bad := range []string{"80", "abc", "70000"} {
		typePort(bad)
		d.key(key.NameReturn, 0)
		if f.hint != settingDefs[fi].fieldHint || f.edit.Text() != bad {
			t.Fatalf("%s: hint %v, text %q", bad, f.hint, f.edit.Text())
		}
		d.key(key.NameTab, 0) // leaving the field
		d.settleFocus()
		d.key(key.NameTab, key.ModShortcut) // the next page
		d.settleFocus()
		if p.pages.Value != setPageDiagnostics || !f.focused || f.edit.Text() != bad {
			t.Fatalf("%s: page %d, field focused %v, text %q", bad, p.pages.Value, f.focused, f.edit.Text())
		}
		if got, _ := u.settings.Diagnostics.PprofPortOf(); got != port || saved("pprofPort") != float64(port) {
			t.Fatalf("%s: settings %d, saved %v", bad, got, saved("pprofPort"))
		}
		d.key(key.NameEscape, 0)
		if f.hint != nil || f.edit.Text() != strconv.Itoa(port) || !p.show {
			t.Fatalf("%s, Esc: hint %v, text %q, panel %v", bad, f.hint, f.edit.Text(), p.show)
		}
	}

	// On: the server answers at the port; off: it is gone.
	must("Settings diagnostics.pprof=on")
	d.waitFor("server running", func() bool { return u.pprof.addr == pprofsrv.Addr(port) })
	if !pprofAnswers(port) || saved("pprof") != true || note() != "Running at "+pprofsrv.URL(pprofsrv.Addr(port)) {
		t.Fatalf("on: answers %v, saved %v, note %q", pprofAnswers(port), saved("pprof"), note())
	}
	// Another port moves it.
	port2 := freePort(t)
	must("Settings diagnostics.pprofPort=" + strconv.Itoa(port2))
	d.waitFor("server moved", func() bool { return u.pprof.addr == pprofsrv.Addr(port2) })
	if !pprofAnswers(port2) || pprofAnswers(port) || f.edit.Text() != strconv.Itoa(port2) {
		t.Fatalf("moved: new %v, old %v, field %q", pprofAnswers(port2), pprofAnswers(port), f.edit.Text())
	}
	must("Settings diagnostics.pprof=off")
	d.waitFor("server stopped", func() bool { return u.pprof.addr == "" })
	if pprofAnswers(port2) || saved("pprof") != false {
		t.Fatalf("off: answers %v, saved %v", pprofAnswers(port2), saved("pprof"))
	}
	if err := run("Settings diagnostics.pprofPort=80"); err == nil || !strings.Contains(err.Error(), settingDefs[fi].fieldHint.Error()) {
		t.Fatalf("Settings with port 80: %v", err)
	}

	// A port in use: a dialog says why; the note too.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port
	must("Settings diagnostics.pprofPort=" + strconv.Itoa(busy) + " diagnostics.pprof=on")
	d.dialogIs("Profiling server")
	if !strings.Contains(u.dlg.Text, pprofsrv.Addr(busy)) || u.pprof.addr != "" {
		t.Fatalf("busy: dialog %q, running at %q", u.dlg.Text, u.pprof.addr)
	}
	if s, bad := pprofNote(u); !bad || !strings.HasPrefix(s, "Not running: ") {
		t.Fatalf("busy: note %q, bad %v", s, bad)
	}
	if got, _ := u.settings.Diagnostics.PprofPortOf(); got != busy || !u.settings.Diagnostics.Pprof {
		t.Fatalf("busy: settings %+v", u.settings.Diagnostics)
	}
	d.key(key.NameReturn, 0) // OK
	d.settle()
}

// TestDiagnosticsEnv: with DUXNAV_PPROF set, the settings of the server are
// grey and Settings does not change them.
func TestDiagnosticsEnv(t *testing.T) {
	old := pprofEnvAddr
	pprofEnvAddr = func() string { return "127.0.0.1:6061" }
	t.Cleanup(func() { pprofEnvAddr = old })
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Settings PAGE=diagnostics", nil); err != nil {
		t.Fatal(err)
	}
	d.settle()
	fi := defIndex(t, "diagnostics.pprofPort")
	if !p.fields[fi].off || !p.fields[fi].edit.Off || len(p.fields[fi].tags()) != 0 {
		t.Fatalf("field: off %v, stops %d", p.fields[fi].off, len(p.fields[fi].tags()))
	}
	if s, _ := pprofNote(u); !strings.Contains(s, pprofsrv.Env+"=127.0.0.1:6061") {
		t.Fatalf("note %q", s)
	}
	err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Settings diagnostics.pprof=on", nil)
	if !errors.Is(err, command.ErrDisabled) || u.settings.Diagnostics.Pprof {
		t.Fatalf("Setting: %v, on %v", err, u.settings.Diagnostics.Pprof)
	}
	if slices.Contains(u.settingsFocusStops(), p.fields[fi].edit.Tag()) {
		t.Fatal("the grey field is a stop of Tab")
	}
}

// TestSettingsSearchAllPages: the search shows the hits of the pages
// Appearance and Diagnostics too.
func TestSettingsSearchAllPages(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	p := &d.u.setPanel
	d.openSettings()
	for q, path := range map[string]string{"theme": "appearance.theme", "pprof": "diagnostics.pprof", "port of the": "diagnostics.pprofPort"} {
		d.u.setSearchText(q)
		d.settle()
		if !slices.Contains(p.formItems(), defIndex(t, path)) {
			t.Errorf("search %q: %s is no hit", q, path)
		}
	}
}

// TestDiagnosticsDump: Diagnostics DUMP and the button on the page
// Diagnostics (Enter, click) write a goroutine dump to the configuration
// folder, never over an older one, and show its path; a folder that
// cannot be written shows the error; the search finds the button.
func TestDiagnosticsDump(t *testing.T) {
	at := time.Date(2026, 12, 5, 14, 3, 7, 0, time.Local)
	old := dumpNow
	dumpNow = func() time.Time { return at }
	t.Cleanup(func() { dumpNow = old })
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	dir := filepath.Dir(file)
	written := func(n int, how string) {
		t.Helper()
		path := filepath.Join(dir, dump.Name(at, n))
		d.dialogIs("Goroutine dump")
		if u.dlg.Text != "Written to:\n"+path {
			t.Fatalf("%s: dialog %q, want the path %s", how, u.dlg.Text, path)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		if s := string(b); !strings.HasPrefix(s, "DuxNav ") || !strings.Contains(s, "2026-12-05 14:03:07") || !strings.Contains(s, "goroutine ") {
			t.Fatalf("%s: content %.200q", how, s)
		}
		d.key(key.NameReturn, 0) // OK
		d.settle()
		if u.dlg.IsOpen() {
			t.Fatalf("%s: the dialog is still open", how)
		}
	}
	x := u.toolbarTarget()

	// The command.
	if err := u.runCommandOn(d.gtx(), x, "Diagnostics", nil); err == nil || !strings.Contains(err.Error(), "DUMP") {
		t.Fatalf("Diagnostics without DUMP: %v", err)
	}
	if err := u.runCommandOn(d.gtx(), x, "Diagnostics DUMP", nil); !errors.Is(err, errPending) {
		t.Fatalf("Diagnostics DUMP: %v", err)
	}
	written(1, "command")

	// The button: Tab ×6 from the list of pages (switch, port, log level,
	// Open log, Show folder, the button; Open in browser and Copy link are
	// grey without a server), then Enter.
	k := actionIndex(t, "Diagnostics DUMP")
	d.openSettings()
	if err := u.runCommandOn(d.gtx(), x, "Settings PAGE=diagnostics", nil); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	for range 6 {
		d.key(key.NameTab, 0)
	}
	d.settleFocus()
	if !p.actionFocused[k] {
		t.Fatal("Tab ×6: the dump button has no focus")
	}
	d.key(key.NameReturn, 0)
	written(2, "Enter")
	// A click on the button.
	tag := &p.actions[k].Clickable
	d.clickAction(k)
	written(3, "click")

	// A configuration folder that is a file: the error, no dump.
	bad := filepath.Join(dir, "not-a-folder")
	if err := os.WriteFile(bad, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	config.SetDir(bad)
	u.runReported(d.gtx(), x, "Diagnostics DUMP")
	d.tabDialogIs("Command failed")
	config.SetDir(dir)
	if !strings.HasPrefix(d.tq().Text, "Diagnostics DUMP\n") {
		t.Fatalf("error dialog %q", d.tq().Text)
	}
	d.key(key.NameReturn, 0)
	d.settle()
	if m, _ := filepath.Glob(filepath.Join(dir, dump.Prefix+"*")); len(m) != 3 {
		t.Fatalf("dumps %v, want 3", m)
	}

	// The search finds the button.
	d.search("dump")
	if items := p.formItems(); !slices.Contains(items, actionItem(k)) || p.hits.count() == 0 {
		t.Fatalf("search dump: items %v, count %d", items, p.hits.count())
	}
	if _, ok := p.stopY[tag]; !ok {
		t.Fatal("search dump: the button is not drawn")
	}
}

// logBuffer is a log output the writer goroutine of dlog can use.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

// take returns what was written since the last take, after the queued
// lines are out.
func (b *logBuffer) take() string {
	dlog.Flush(5 * time.Second)
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.b.String()
	b.b.Reset()
	return s
}

// captureLog points the log at a buffer for the test, without time stamps.
func captureLog(t *testing.T) *logBuffer {
	t.Helper()
	dlog.Flush(time.Second)
	out, flags, level := log.Writer(), log.Flags(), dlog.LevelOf()
	b := &logBuffer{}
	log.SetOutput(b)
	log.SetFlags(0)
	t.Cleanup(func() {
		dlog.Flush(time.Second)
		log.SetOutput(out)
		log.SetFlags(flags)
		dlog.SetLevel(level)
	})
	return b
}

// TestDiagnosticsLog: "Log level" sets the level of the log at once; at
// Debug each command line is logged with where it came from, at Errors no
// notes and no commands.
func TestDiagnosticsLog(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	b := captureLog(t)
	u, p := d.u, &d.u.setPanel
	x := u.toolbarTarget()
	li := defIndex(t, "diagnostics.logLevel")
	if dlog.LevelOf() != dlog.Normal || settingDefs[li].get(&u.settings) != app.LogNormal {
		t.Fatalf("start: level %v, setting %q", dlog.LevelOf(), settingDefs[li].get(&u.settings))
	}
	dump := func(x cmdTarget) {
		t.Helper()
		u.runReported(d.gtx(), x, "Diagnostics DUMP")
		d.dialogIs("Goroutine dump")
		d.key(key.NameReturn, 0)
		d.settle()
	}

	// Debug: the commands with their source.
	if err := u.runCommandOn(d.gtx(), x, "Settings diagnostics.logLevel=debug", nil); err != nil {
		t.Fatal(err)
	}
	d.settle()
	s, _ := savedSettings(t, u, file)["diagnostics"].(map[string]any)
	if dlog.LevelOf() != dlog.Debug || s["logLevel"] != "debug" {
		t.Fatalf("debug: level %v, saved %v", dlog.LevelOf(), s["logLevel"])
	}
	b.take()
	dump(x)
	if got := b.take(); got != "command: Diagnostics DUMP\n" {
		t.Fatalf("command: log %q", got)
	}
	u.runReported(d.gtx(), x, "Diagnostics")
	d.tabDialogIs("Command failed")
	d.key(key.NameReturn, 0)
	d.settle()
	if got := b.take(); !strings.HasPrefix(got, "command: Diagnostics: failed: ") {
		t.Fatalf("failed command: log %q", got)
	}
	d.openSettings()
	if err := u.runCommandOn(d.gtx(), x, "Settings PAGE=diagnostics", nil); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if !slices.Contains(p.formItems(), li) {
		t.Fatal("the log level is not on the page")
	}
	b.take()
	d.clickAction(actionIndex(t, "Diagnostics DUMP"))
	d.dialogIs("Goroutine dump")
	d.key(key.NameReturn, 0)
	d.settle()
	if got := b.take(); got != "command: Diagnostics DUMP (button)\n" {
		t.Fatalf("button: log %q", got)
	}

	// Errors: no commands, no notes; errors still.
	if err := u.runCommandOn(d.gtx(), x, "Settings diagnostics.logLevel=errors", nil); err != nil {
		t.Fatal(err)
	}
	d.settle()
	b.take()
	dump(x)
	dlog.Printf("a note")
	dlog.Errorf("an error")
	if got := b.take(); got != "an error\n" {
		t.Fatalf("errors: log %q", got)
	}

	// The search finds it.
	d.search("log level")
	if !slices.Contains(p.formItems(), li) {
		t.Fatalf("search: items %v", p.formItems())
	}
}

// actionIndex returns the index in setActions of the button that runs line.
func actionIndex(t *testing.T, line string) int {
	t.Helper()
	for k, a := range setActions {
		if a.line == line {
			return k
		}
	}
	t.Fatalf("no button runs %q", line)
	return -1
}

// copyLinkIndex is the index in setActions of the button Copy link.
func copyLinkIndex(t *testing.T) int {
	t.Helper()
	for k, a := range setActions {
		if a.button == "Copy link" {
			return k
		}
	}
	t.Fatal("no button Copy link")
	return -1
}

// clickAction clicks button k of setActions in the form.
func (d *uiDriver) clickAction(k int) {
	d.t.Helper()
	th, p := d.u.th, &d.u.setPanel
	tag := &p.actions[k].Clickable
	pt, r := d.formPoint(tag), p.stopY[tag]
	pad, line := float32(th.Pad), float32(th.RowHeight)
	pt.X += float32(p.actionX[k]) - pad - line/2 + 2*pad
	pt.Y += float32(r[1]-r[0]) - line/2 - float32(th.BarHeight)/2
	d.click(pt)
}

// diagnosticsPage opens the panel at the page Diagnostics.
func (d *uiDriver) diagnosticsPage() {
	d.t.Helper()
	d.openSettings()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Settings PAGE=diagnostics", nil); err != nil {
		d.t.Fatal(err)
	}
	d.settleFocus()
}

// TestDiagnosticsLayout: the page Diagnostics in its sections: the port in
// the row of the checkbox, then the buttons of each section; Tab goes
// through them in that order, past the grey ones; a search shows the port
// in a row of its own and finds the buttons.
func TestDiagnosticsLayout(t *testing.T) {
	for k, a := range setActions {
		if a.button == "" || a.page == setPageDiagnostics && a.section == "" || (a.line == "") == (a.run == nil) {
			t.Fatalf("button %d: %+v", k, a)
		}
	}
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	t.Cleanup(u.pprof.srv.Stop)
	d.diagnosticsPage()
	sw, port, level := defIndex(t, "diagnostics.pprof"), defIndex(t, "diagnostics.pprofPort"), defIndex(t, "diagnostics.logLevel")
	browser, copyLink := actionIndex(t, diagnosticsCmd+" PPROF"), copyLinkIndex(t)
	btn := func(line string) event.Tag { return &p.actions[actionIndex(t, line)].Clickable }
	stops := func(server bool) []event.Tag {
		s := []event.Tag{p.pages.Tag(), p.checks[sw].Tag(), p.fields[port].edit.Tag()}
		if server {
			s = append(s, &p.actions[browser].Clickable, &p.actions[copyLink].Clickable)
		}
		return append(s, p.groups[level].Tag(), btn(diagnosticsCmd+" LOG"), btn(diagnosticsCmd+" FOLDER"),
			btn(diagnosticsCmd+" DUMP"), btn(diagnosticsCmd+" FOLDER SHOW=dump"), p.search.Tag())
	}
	if got := p.focusStops(); !slices.Equal(got, stops(false)) {
		t.Fatalf("stops without server: %d, want %d", len(got), len(stops(false)))
	}
	if !p.actionOff[browser] || !p.actionOff[copyLink] {
		t.Fatal("without server: Open in browser or Copy link not grey")
	}
	if p.stopY[p.fields[port].edit.Tag()][0] != p.stopY[p.checks[sw].Tag()][0] || !p.groups[level].Horizontal {
		t.Fatalf("port not in the row of the checkbox (%v, %v) or levels not across", p.stopY[p.fields[port].edit.Tag()], p.stopY[p.checks[sw].Tag()])
	}

	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Settings diagnostics.pprofPort="+strconv.Itoa(freePort(t))+" diagnostics.pprof=on", nil); err != nil {
		t.Fatal(err)
	}
	d.waitFor("server running", func() bool { return u.pprof.addr != "" })
	d.settle()
	if got := p.focusStops(); !slices.Equal(got, stops(true)) {
		t.Fatalf("stops with server: %d, want %d", len(got), len(stops(true)))
	}

	d.search("port of the")
	if items := p.formItems(); !slices.Equal(items, []int{port}) || p.stopY[p.fields[port].edit.Tag()][0] == p.stopY[p.checks[sw].Tag()][0] {
		t.Fatalf("search port: items %v, drawn at %v", items, p.stopY[p.fields[port].edit.Tag()])
	}
	d.u.setSearchText("browser")
	d.settle()
	if items := p.formItems(); !slices.Contains(items, actionItem(browser)) {
		t.Fatalf("search browser: items %v", items)
	}
}

// TestDiagnosticsOpen: Diagnostics PPROF opens the page of the server (grey
// without one), Diagnostics LOG opens the log (an error if there is none),
// Copy link puts the address on the clipboard.
func TestDiagnosticsOpen(t *testing.T) {
	opener := useFakeOpener(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	x := u.toolbarTarget()
	if err := u.runCommandOn(d.gtx(), x, "Diagnostics PPROF", nil); !errors.Is(err, command.ErrDisabled) {
		t.Fatalf("PPROF without server: %v", err)
	}
	old := pprofEnvAddr
	pprofEnvAddr = func() string { return "127.0.0.1:6061" }
	t.Cleanup(func() { pprofEnvAddr = old })
	url := pprofsrv.URL("127.0.0.1:6061")
	if err := u.runCommandOn(d.gtx(), x, "Diagnostics PPROF", nil); !errors.Is(err, errPending) {
		t.Fatalf("PPROF: %v", err)
	}
	d.waitFor("page opened", func() bool { return len(opener.got()) > 0 })
	if o := opener.got(); !slices.Equal(o, []string{url}) {
		t.Fatalf("PPROF opened %v", o)
	}

	// No log yet: an error; then the log.
	u.runReported(d.gtx(), x, "Diagnostics LOG")
	d.tabDialogIs("Command failed")
	d.key(key.NameReturn, 0)
	d.settle()
	log := filepath.Join(filepath.Dir(file), config.LogFile)
	if err := os.WriteFile(log, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.runReported(d.gtx(), x, "Diagnostics LOG")
	d.waitFor("log opened", func() bool { return len(opener.got()) > 1 })
	if o := opener.got(); !slices.Equal(o, []string{url, log}) {
		t.Fatalf("LOG opened %v", o)
	}

	d.diagnosticsPage()
	d.clickAction(copyLinkIndex(t))
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != url {
		t.Fatalf("Copy link: %q %v", data, ok)
	}
}

// TestDiagnosticsFolder: Diagnostics FOLDER closes the panel and shows the
// configuration folder in a new tab, the cursor on the log, with SHOW=dump
// on the newest dump; Show in folder of the dump dialog on that dump.
func TestDiagnosticsFolder(t *testing.T) {
	at := time.Date(2026, 12, 5, 14, 3, 7, 0, time.Local)
	old := dumpNow
	dumpNow = func() time.Time { return at }
	t.Cleanup(func() { dumpNow = old })
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	dir := filepath.Dir(file)
	for _, n := range []string{config.LogFile, dump.Name(at.Add(-time.Hour), 1), dump.Name(at.Add(-time.Minute), 1)} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	shows := func(how, name string, tabs int) {
		t.Helper()
		pane := u.ws.Panes[u.ws.Active]
		d.waitFor(how+": "+name, func() bool {
			e, ok := u.lister().CursorEntry()
			return ok && e.Name == name
		})
		if l := u.lister(); p.show || len(pane.Tabs) != tabs || !app.SamePath(l.Path, dir) {
			t.Fatalf("%s: panel %v, %d tabs, %q", how, p.show, len(pane.Tabs), l.Path)
		}
	}

	d.diagnosticsPage()
	d.clickAction(actionIndex(t, diagnosticsCmd+" FOLDER"))
	shows("Show folder", config.LogFile, 2)

	d.diagnosticsPage()
	d.clickAction(actionIndex(t, diagnosticsCmd+" FOLDER SHOW=dump"))
	shows("Show folder of the dumps", dump.Name(at.Add(-time.Minute), 1), 3)

	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Diagnostics LOG SHOW=dump", nil); err == nil || !strings.Contains(err.Error(), "SHOW needs FOLDER") {
		t.Fatalf("SHOW without FOLDER: %v", err)
	}

	// The dialog after a dump.
	d.diagnosticsPage()
	d.clickAction(actionIndex(t, diagnosticsCmd+" DUMP"))
	d.dialogIs("Goroutine dump")
	if got := strings.Join(u.dlg.Buttons, ","); got != "Show in folder,OK" {
		t.Fatalf("buttons %s", got)
	}
	d.key(key.NameTab, key.ModShift) // to Show in folder
	d.key(key.NameReturn, 0)
	d.settle()
	shows("Show in folder", dump.Name(at, 1), 4)
}

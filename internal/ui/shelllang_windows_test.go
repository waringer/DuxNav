package ui

import (
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform/shell"
)

// TestShellHintGerman: what a menu waits for shows in German in each state,
// also in a submenu, and still follows the state.
func TestShellHintGerman(t *testing.T) {
	d, f := fakeShellDriver(t)
	useLanguage(t, "de")
	f.busy.Store(true)
	m := d.ownMenu()
	last := func() string { return m.Items[len(m.Items)-1].Label }
	if got := last(); got != "Wird geladen…" {
		t.Fatalf("at first %q", got)
	}
	d.waitFor("the command", func() bool { return last() == "Warten auf einen Befehl der Shell…" })
	f.busy.Store(false)
	d.waitFor("the end of the command", func() bool { return last() == "Wird geladen…" })
	d.waitFor("the hint", func() bool { return last() == "Shell-Erweiterungen antworten nicht…" })
	f.next(t).done(&fakeMenu{}, fakeItems, nil)
	d.waitFor("the answer", func() bool { return last() == "More" })
	sub := m.Items[len(m.Items)-1].Sub
	sub.Load(sub)
	d.waitFor("the hint of the submenu", func() bool { return sub.Wait == "Shell-Erweiterungen antworten nicht…" })

	e := shell.Extension{ID: "x", Name: "7-Zip"}
	if got := extHint(e, shellSilent); got != "7-Zip antwortet nicht…" {
		t.Errorf("silent: %q", got)
	}
	if got := extHint(e, shellBusy); got != "Warten auf einen Befehl von 7-Zip…" {
		t.Errorf("busy: %q", got)
	}
	if got := extHint(e, shellLoading); got != "Wird geladen…" {
		t.Errorf("loading: %q", got)
	}
}

// TestShellPartsGerman: so does what late extensions leave open below the
// base menu.
func TestShellPartsGerman(t *testing.T) {
	d, f := fakeShellDriver(t)
	useLanguage(t, "de")
	shellGather = 10 * time.Millisecond
	m := d.ownMenu()
	f.next(t).base(&fakeMenu{}, baseItems, []shell.Extension{extA}, nil)
	last := func() string { return m.Items[len(m.Items)-1].Label }
	d.waitFor("the base menu", func() bool { return len(m.Items) > 3 })
	if got := last(); got != "Wird geladen…" {
		t.Errorf("at first %q", got)
	}
	d.waitFor("the hint", func() bool { return last() == "Ext A antwortet nicht…" })
}

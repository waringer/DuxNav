package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
)

// lister.inexactNames takes effect at once: files like "bar." dropped on a
// program are refused with a dialog that names the setting, or passed with
// their exact path.
func TestInexactNamesSetting(t *testing.T) {
	root := exactRoot(t)
	t.Cleanup(func() { platform.SetStartDirect(false) })
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	u.Open(root)
	d.settle()
	calls := holdStart(t, nil)
	oldArchiver := fromArchiver
	t.Cleanup(func() { fromArchiver = oldArchiver })
	fromArchiver = func([]string) bool { return false } // the folder is in the temp folder
	bar := filepath.Join(root, "bar.")
	if _, err := os.Lstat(`\\?\` + bar); err != nil {
		t.Fatal(err)
	}
	z := dropZone{l: u.pane(0).l, program: programAt(filepath.Join(root, "foo.", "app.exe"))}
	if z.program.dir != root {
		t.Errorf("working folder %q", z.program.dir)
	}
	u.dropOnProgram(z, []string{bar})
	d.waitFor("dialog", func() bool { return d.tq().IsOpen() })
	if len(calls()) != 0 || !strings.Contains(d.tq().Text, "Start directly") {
		t.Errorf("refuse: started %v, dialog %q", calls(), d.tq().Text)
	}
	d.key(key.NameEscape, 0)
	d.settle()

	d.runOK("Settings lister.inexactNames=" + app.InexactDirect)
	d.settle()
	if u.settings.Lister.InexactNames != app.InexactDirect {
		t.Fatalf("setting %q", u.settings.Lister.InexactNames)
	}
	u.dropOnProgram(z, []string{bar})
	d.waitFor("start", func() bool { return len(calls()) == 1 })
	if got, want := calls()[0].params, platform.JoinArgs([]string{`\\?\` + bar}); got != want {
		t.Errorf("direct: %q, want %q", got, want)
	}
}

package shellreg

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

var testN atomic.Int32

// testClasses returns classes below an own key of HKCU that the test
// removes at the end; the real classes are never touched.
func testClasses(t *testing.T) Classes {
	t.Helper()
	root := fmt.Sprintf(`Software\DuxNav-test-%d-%d`, os.Getpid(), testN.Add(1))
	t.Cleanup(func() {
		if err := deleteTree(root); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	return Classes{Root: root}
}

func status(t *testing.T, c Classes) (State, string) {
	t.Helper()
	st, exe, err := c.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st, exe
}

func TestEnableDisable(t *testing.T) {
	c := testClasses(t)
	if st, _ := status(t, c); st != Off {
		t.Fatalf("fresh: %v", st)
	}
	exe := `C:\Tools\DuxNav\duxnav.exe`
	if err := c.Enable(exe, "Open in DuxNav"); err != nil {
		t.Fatal(err)
	}
	if st, got := status(t, c); st != On || got != exe {
		t.Fatalf("enabled: %v %q", st, got)
	}
	if cmd, _ := readString(c.key(`Directory\shell\duxnav\command`), ""); cmd != `"`+exe+`" "%V"` {
		t.Fatalf("command %q", cmd)
	}
	if d, err := readString(c.winEVerb()+`\command`, "DelegateExecute"); err != nil || d != "" {
		t.Fatalf("DelegateExecute %q %v", d, err)
	}
	if err := c.Disable(); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(t, c); st != Off {
		t.Fatalf("disabled: %v", st)
	}
	if _, err := readString(c.key(`Directory\shell`), ""); err == nil {
		t.Fatal("the default verb is still set")
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, c.key(winE), registry.QUERY_VALUE); err == nil {
		t.Fatal("the Win+E key is left over")
	}
}

func TestDisableRestoresOthers(t *testing.T) {
	c := testClasses(t)
	// Another program's default verb for folders and its Win+E command.
	if err := setString(c.key(`Directory\shell`), "", "other"); err != nil {
		t.Fatal(err)
	}
	if err := setString(c.winEVerb()+`\command`, "", `"C:\Other\other.exe"`); err != nil {
		t.Fatal(err)
	}
	if err := c.Enable(`C:\d.exe`, "Open in DuxNav"); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(t, c); st != On {
		t.Fatalf("enabled: %v", st)
	}
	if err := c.Disable(); err != nil {
		t.Fatal(err)
	}
	if def, _ := readString(c.key(`Directory\shell`), ""); def != "other" {
		t.Fatalf("default verb %q, want other", def)
	}
	if cmd, _ := readString(c.winEVerb()+`\command`, ""); cmd != `"C:\Other\other.exe"` {
		t.Fatalf("Win+E command %q", cmd)
	}
	if _, err := readString(c.winEVerb()+`\command`, "DelegateExecute"); err == nil {
		t.Fatal("DelegateExecute was not there before")
	}
}

func TestDisableKeepsForeignWinE(t *testing.T) {
	c := testClasses(t)
	if err := setString(c.winEVerb()+`\command`, "", `"C:\Other\other.exe"`); err != nil {
		t.Fatal(err)
	}
	if err := c.Disable(); err != nil {
		t.Fatal(err)
	}
	if cmd, _ := readString(c.winEVerb()+`\command`, ""); cmd != `"C:\Other\other.exe"` {
		t.Fatalf("foreign Win+E command %q", cmd)
	}
	if st, _ := status(t, c); st != Off {
		t.Fatalf("foreign entry counts as DuxNav: %v", st)
	}
}

func TestPartial(t *testing.T) {
	c := testClasses(t)
	if err := c.Enable(`C:\d.exe`, "Open in DuxNav"); err != nil {
		t.Fatal(err)
	}
	if err := deleteTree(c.key(`Drive\shell\duxnav`)); err != nil {
		t.Fatal(err)
	}
	if st, exe := status(t, c); st != Partial || exe != `C:\d.exe` {
		t.Fatalf("partial: %v %q", st, exe)
	}
	if err := c.Enable(`C:\e.exe`, "Open in DuxNav"); err != nil {
		t.Fatal(err)
	}
	if st, exe := status(t, c); st != On || exe != `C:\e.exe` {
		t.Fatalf("repaired: %v %q", st, exe)
	}
	// Enabling again does not keep its own verb as the one before.
	if p, err := readString(c.key(`Directory\shell\duxnav`), previousDefault); err == nil {
		t.Fatalf("own verb kept as previous: %q", p)
	}
}

func TestExeOf(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\A B\d.exe" "%V"`: `C:\A B\d.exe`,
		`C:\d.exe %1`:         `C:\d.exe`,
		`"C:\d.exe"`:          `C:\d.exe`,
	} {
		if got := exeOf(in); got != want {
			t.Errorf("exeOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func readString(path, name string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	return v, err
}

func setString(path, name, v string) error {
	return Classes{}.put(path, name, value{s: v, set: true})
}

// TestSetLabel: only the text of the verb changes, and only where it runs
// this program and has another text.
func TestSetLabel(t *testing.T) {
	const exe, en, de = `C:\Tools\DuxNav\duxnav.exe`, "Open in DuxNav", "In DuxNav öffnen"
	c := testClasses(t)
	labels := func() string {
		a, _ := readString(c.key(`Directory\shell\duxnav`), "")
		b, _ := readString(c.key(`Drive\shell\duxnav`), "")
		return a + "|" + b
	}
	if err := c.SetLabel(exe, de); err != nil || labels() != "|" {
		t.Fatalf("not registered: %v, %q", err, labels())
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, c.key(`Directory\shell\duxnav`), registry.QUERY_VALUE); err == nil {
		t.Fatal("not registered: a key was made")
	}
	if err := c.Enable(exe, en); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLabel(strings.ToUpper(exe), de); err != nil || labels() != de+"|"+de {
		t.Fatalf("%v, %q", err, labels())
	}
	if st, got := status(t, c); st != On || got != exe {
		t.Fatalf("after it: %v %q", st, got)
	}
	if err := c.SetLabel(`C:\other.exe`, en); err != nil || labels() != de+"|"+de {
		t.Fatalf("another program: %v, %q", err, labels())
	}
	// Without a difference nothing is written: the time of the key stays.
	stamp := func() time.Time {
		k, err := registry.OpenKey(registry.CURRENT_USER, c.key(`Directory\shell\duxnav`), registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		i, err := k.Stat()
		if err != nil {
			t.Fatal(err)
		}
		return i.ModTime()
	}
	old := stamp()
	time.Sleep(30 * time.Millisecond)
	if err := c.SetLabel(exe, de); err != nil || !stamp().Equal(old) {
		t.Errorf("the same text was written again (%v)", err)
	}
	if err := c.Disable(); err != nil {
		t.Fatal(err)
	}
	if st, _ := status(t, c); st != Off || labels() != "|" {
		t.Errorf("disabled: %v, %q", st, labels())
	}
}

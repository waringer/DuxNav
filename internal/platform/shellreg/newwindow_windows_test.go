package shellreg

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/windows/registry"
)

const (
	ownExe     = `C:\Tools\duxnav.exe`
	foreignCmd = `"%ProgramFiles%\Other\other.exe" /e`
	foreignDel = `{11111111-2222-3333-4444-555555555555}`
)

// foreignWinE registers the Win+E command of another program: an expandable
// command, a DelegateExecute, and values and a key DuxNav knows nothing of.
func foreignWinE(t *testing.T, c Classes) {
	t.Helper()
	cmd := c.winEVerb() + `\command`
	must(t, setString(cmd, "DelegateExecute", foreignDel))
	must(t, setString(cmd, "Extra", "kept"))
	must(t, setString(c.winEVerb(), "MUIVerb", "Other"))
	must(t, setString(c.winEVerb()+`\sub`, "", "kept"))
	setExpand(t, cmd, "", foreignCmd)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setExpand(t *testing.T, path, name, v string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	must(t, err)
	defer k.Close()
	must(t, k.SetExpandStringValue(name, v))
}

// dump lists every key and value below path, with types.
func dump(t *testing.T, path string) map[string]string {
	t.Helper()
	out := map[string]string{}
	var walk func(p, rel string)
	walk = func(p, rel string) {
		k, err := registry.OpenKey(registry.CURRENT_USER, p, registry.READ)
		if errors.Is(err, registry.ErrNotExist) {
			return
		}
		must(t, err)
		defer k.Close()
		out[rel] = "key"
		names, err := k.ReadValueNames(-1)
		must(t, err)
		for _, n := range names {
			buf := make([]byte, 1024)
			l, typ, err := k.GetValue(n, buf)
			must(t, err)
			out[rel+"|"+n] = fmt.Sprintf("%d:%x", typ, buf[:l])
		}
		subs, err := k.ReadSubKeyNames(-1)
		must(t, err)
		for _, s := range subs {
			walk(p+`\`+s, rel+`\`+s)
		}
	}
	walk(path, "")
	return out
}

func same(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s = %q, want %q", what, k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: left over %s = %q", what, k, v)
		}
	}
}

var errStep = errors.New("step failed")

// failAt returns c with the n-th change of the registry (from 0) and all
// after it failing; hit tells whether it got that far.
func failAt(c Classes, n int) (_ Classes, hit *bool) {
	hit = new(bool)
	i := 0
	c.step = func() error {
		i++
		if i > n {
			*hit = true
			return errStep
		}
		return nil
	}
	return c, hit
}

// TestWinEKeepsForeign: switching on and off gives back the command of
// another program with its type; what DuxNav did not write stays.
func TestWinEKeepsForeign(t *testing.T) {
	c := testClasses(t)
	foreignWinE(t, c)
	before := dump(t, c.key(winE))
	must(t, c.Enable(ownExe, "Open in DuxNav"))
	if st, exe := status(t, c); st != On || exe != ownExe {
		t.Fatalf("enabled: %v %q", st, exe)
	}
	must(t, c.Enable(`D:\new\duxnav.exe`, "Open in DuxNav")) // another copy
	must(t, c.Disable())
	same(t, "after", dump(t, c.key(winE)), before)
}

// TestWinEInterrupted: whichever change fails, in switching on, in a
// repair or in switching off, the failure is reported and the command of
// the other program comes back when the user switches off, or on and off.
func TestWinEInterrupted(t *testing.T) {
	enable := func(c Classes) error { return c.Enable(ownExe, "Open in DuxNav") }
	repair := func(c Classes) error { return c.Enable(`D:\new\duxnav.exe`, "Open in DuxNav") }
	disable := func(c Classes) error { return c.Disable() }
	for _, foreign := range []bool{true, false} {
		for _, x := range []struct {
			name   string
			on     bool // switched on before
			legacy bool // by a version that did not keep its command
			run    func(Classes) error
		}{
			{"enable", false, false, enable},
			{"repair", true, false, repair},
			{"repair legacy", true, true, repair},
			{"disable", true, false, disable},
			{"disable legacy", true, true, disable},
		} {
			for _, again := range []bool{false, true} {
				name := fmt.Sprintf("%s/foreign=%v/again=%v", x.name, foreign, again)
				t.Run(name, func(t *testing.T) {
					for n := 0; ; n++ {
						c := testClasses(t)
						if foreign {
							foreignWinE(t, c)
							must(t, setString(c.key(`Drive\shell`), "", "other"))
						}
						before := dump(t, c.Root)
						if x.on {
							must(t, c.Enable(ownExe, "Open in DuxNav"))
						}
						if x.legacy {
							must(t, c.del(c.winEVerb(), ownCommand))
						}
						f, hit := failAt(c, n)
						err := x.run(f)
						if !*hit {
							must(t, err)
							if n < 5 {
								t.Fatalf("only %d steps", n)
							}
							return
						}
						if !errors.Is(err, errStep) {
							t.Fatalf("step %d: error %v", n, err)
						}
						if again {
							must(t, c.Enable(ownExe, "Open in DuxNav"))
							if st, exe := status(t, c); st != On || exe != ownExe {
								t.Fatalf("step %d: repaired: %v %q", n, st, exe)
							}
						}
						must(t, c.Disable())
						got := dump(t, c.Root)
						// The keys Directory\shell and Drive\shell may stay, empty.
						for _, k := range []string{``, `\Directory`, `\Directory\shell`, `\Drive`, `\Drive\shell`, `\CLSID`} {
							if _, ok := before[k]; !ok && got[k] == "key" {
								delete(got, k)
							}
						}
						same(t, fmt.Sprintf("step %d", n), got, before)
						if t.Failed() {
							return
						}
					}
				})
			}
		}
	}
}

// TestWinETakenOver: another program registered itself for Win+E after
// DuxNav. Switching off leaves its command, switching on keeps it to give
// it back, not the one before.
func TestWinETakenOver(t *testing.T) {
	c := testClasses(t)
	must(t, setString(c.winEVerb()+`\command`, "", `"C:\Old\old.exe"`))
	must(t, setString(c.winEVerb()+`\command`, "DelegateExecute", foreignDel))
	must(t, c.Enable(ownExe, "Open in DuxNav"))
	cmd := c.winEVerb() + `\command`
	setExpand(t, cmd, "", foreignCmd)
	must(t, c.del(cmd, "DelegateExecute"))
	if st, _ := status(t, c); st != Partial {
		t.Fatalf("taken over: %v, want Partial", st)
	}
	want := map[string]string{}
	for k, v := range dump(t, cmd) {
		want[k] = v
	}

	must(t, c.Enable(ownExe, "Open in DuxNav"))
	if st, _ := status(t, c); st != On {
		t.Fatalf("enabled again: %v", st)
	}
	must(t, c.Disable())
	same(t, "on and off", dump(t, cmd), want)

	must(t, c.Enable(ownExe, "Open in DuxNav"))
	setExpand(t, cmd, "", foreignCmd)
	must(t, c.del(cmd, "DelegateExecute"))
	must(t, c.Disable())
	same(t, "off", dump(t, cmd), want)
	for k := range dump(t, c.winEVerb()) {
		if k != "" && k != `\command` && k != `\command|` {
			t.Errorf("left over %s", k)
		}
	}
}

// TestWinEUnreadable: a command that cannot be kept is not replaced.
func TestWinEUnreadable(t *testing.T) {
	c := testClasses(t)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, c.winEVerb()+`\command`, registry.SET_VALUE)
	must(t, err)
	must(t, k.SetBinaryValue("", []byte{1, 2, 3}))
	k.Close()
	before := dump(t, c.key(winE))
	if err := c.Enable(ownExe, "Open in DuxNav"); err == nil {
		t.Fatal("no error")
	}
	same(t, "after", dump(t, c.key(winE)), before)
}

// TestStatusBroken: entries that do not work or disagree are Partial, and
// what cannot be read is an error.
func TestStatusBroken(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, c Classes){
		"empty verb command":   func(t *testing.T, c Classes) { must(t, setString(c.key(`Drive\shell\duxnav\command`), "", "")) },
		"missing verb command": func(t *testing.T, c Classes) { must(t, deleteTree(c.key(`Drive\shell\duxnav\command`))) },
		"empty Win+E command": func(t *testing.T, c Classes) {
			must(t, setString(c.winEVerb()+`\command`, "", ""))
			must(t, setString(c.winEVerb(), ownCommand, ""))
		},
		"no DelegateExecute": func(t *testing.T, c Classes) { must(t, c.del(c.winEVerb()+`\command`, "DelegateExecute")) },
		"other DelegateExecute": func(t *testing.T, c Classes) {
			must(t, setString(c.winEVerb()+`\command`, "DelegateExecute", foreignDel))
		},
		"another exe": func(t *testing.T, c Classes) {
			must(t, setString(c.key(`Drive\shell\duxnav\command`), "", `"D:\x\duxnav.exe" "%V"`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := testClasses(t)
			must(t, c.Enable(ownExe, "Open in DuxNav"))
			change(t, c)
			if st, exe := status(t, c); st != Partial || exe != ownExe {
				t.Fatalf("%v %q, want Partial", st, exe)
			}
			must(t, c.Enable(ownExe, "Open in DuxNav"))
			if st, _ := status(t, c); st != On {
				t.Fatalf("repaired: %v", st)
			}
		})
	}
	t.Run("all commands empty", func(t *testing.T) {
		c := testClasses(t)
		must(t, c.Enable(ownExe, "Open in DuxNav"))
		for _, s := range shells {
			must(t, setString(c.key(s+`\duxnav\command`), "", ""))
		}
		must(t, setString(c.winECommand(), "", ""))
		must(t, setString(c.winEVerb(), ownCommand, ""))
		if st, exe := status(t, c); st != Partial || exe != "" {
			t.Fatalf("%v %q, want Partial", st, exe)
		}
	})
	t.Run("case", func(t *testing.T) {
		c := testClasses(t)
		must(t, c.Enable(ownExe, "Open in DuxNav"))
		must(t, setString(c.key(`Drive\shell\duxnav\command`), "", `"c:\tools\DUXNAV.exe" "%V"`))
		if st, _ := status(t, c); st != On {
			t.Fatalf("%v, want On", st)
		}
	})
	for _, path := range []string{`Drive\shell`, `Drive\shell\duxnav\command`, winE + `\shell\opennewwindow\command`} {
		t.Run("unreadable "+path, func(t *testing.T) {
			c := testClasses(t)
			must(t, c.Enable(ownExe, "Open in DuxNav"))
			k, err := registry.OpenKey(registry.CURRENT_USER, c.key(path), registry.SET_VALUE)
			must(t, err)
			must(t, k.SetBinaryValue("", []byte{1}))
			k.Close()
			if st, _, err := c.Status(); err == nil {
				t.Fatalf("%v without an error", st)
			}
		})
	}
}

// TestVerbUnreadable: a default verb that cannot be kept is not replaced.
func TestVerbUnreadable(t *testing.T) {
	c := testClasses(t)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, c.key(`Directory\shell`), registry.SET_VALUE)
	must(t, err)
	must(t, k.SetBinaryValue("", []byte{1}))
	k.Close()
	if err := c.Enable(ownExe, "Open in DuxNav"); err == nil {
		t.Fatal("no error")
	}
	if v := dump(t, c.key(`Directory\shell`))["|"]; v != "3:01" {
		t.Fatalf("default %q", v)
	}
}

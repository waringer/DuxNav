package shellreg

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procSHChangeNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")

const (
	shcneAssocChanged = 0x08000000
	shcnfIDList       = 0x0000

	previousDefault = "PreviousDefault" // on the verb: the default verb before
)

var shells = []string{`Directory\shell`, `Drive\shell`}

func (c Classes) key(rel string) string { return c.Root + `\` + rel }

// part is how folders, drives or Win+E are registered.
type part struct {
	there bool   // DuxNav registered it
	works bool   // it is complete
	exe   string // the executable it runs
}

// Status reports what is registered and the executable the entries run
// (the first one found). Entries that are incomplete or run different
// executables are Partial.
func (c Classes) Status() (State, string, error) {
	on, there, exe := true, false, ""
	add := func(p part, err error) error {
		if err != nil {
			return err
		}
		there = there || p.there
		if exe == "" {
			exe = p.exe
		}
		on = on && p.works && strings.EqualFold(filepath.Clean(p.exe), filepath.Clean(exe))
		return nil
	}
	for _, s := range shells {
		if err := add(c.verbPart(s)); err != nil {
			return Off, "", err
		}
	}
	if err := add(c.winEPart()); err != nil {
		return Off, "", err
	}
	switch {
	case !there:
		return Off, "", nil
	case on:
		return On, exe, nil
	}
	return Partial, exe, nil
}

// verbPart reads DuxNav's verb under shell; it counts only as the default.
func (c Classes) verbPart(shell string) (part, error) {
	def, err := readValue(c.key(shell), "")
	if err != nil || !strings.EqualFold(def.s, Verb) {
		return part{}, err
	}
	cmd, err := readValue(c.key(shell+`\`+Verb+`\command`), "")
	if err != nil {
		return part{}, err
	}
	exe := exeOf(cmd.s)
	return part{there: true, works: exe != "", exe: exe}, nil
}

// Enable registers exe for folders, drives and Win+E; parts already there
// are written anew. label is the text of the verb in the context menu.
func (c Classes) Enable(exe, label string) error {
	defer c.notify() // after a failure too: some parts may have changed
	for _, s := range shells {
		if err := c.enableVerb(s, exe, label); err != nil {
			return err
		}
	}
	return c.enableWinE(exe)
}

// SetLabel makes label the text of the verb where it runs exe and has
// another one. It changes nothing else and nothing of another program.
func (c Classes) SetLabel(exe, label string) error {
	changed := false
	defer func() {
		if changed {
			c.notify()
		}
	}()
	for _, s := range shells {
		verb := c.key(s + `\` + Verb)
		cmd, err := readValue(verb+`\command`, "")
		if err != nil {
			return err
		}
		if !cmd.set || !strings.EqualFold(filepath.Clean(exeOf(cmd.s)), filepath.Clean(exe)) {
			continue
		}
		old, err := readValue(verb, "")
		if err != nil {
			return err
		}
		if old.s == label {
			continue
		}
		if err := c.put(verb, "", value{s: label, set: true}); err != nil {
			return err
		}
		changed = true
	}
	return nil
}

func (c Classes) enableVerb(shell, exe, label string) error {
	old, err := readValue(c.key(shell), "")
	if err != nil {
		return err
	}
	verb := c.key(shell + `\` + Verb)
	if old.set && !strings.EqualFold(old.s, Verb) {
		if err := c.put(verb, previousDefault, old); err != nil {
			return err
		}
	}
	for _, v := range []struct{ path, name, s string }{
		{verb, "", label},
		{verb, "Icon", `"` + exe + `",0`},
		{verb + `\command`, "", `"` + exe + `" "%V"`},
		{c.key(shell), "", Verb},
	} {
		if err := c.put(v.path, v.name, value{s: v.s, set: true}); err != nil {
			return err
		}
	}
	return nil
}

// Disable removes what DuxNav registered and gives back the defaults and
// the Win+E command it replaced. Entries of other programs stay.
func (c Classes) Disable() error {
	var errs []error
	for _, s := range shells {
		errs = append(errs, c.disableVerb(s))
	}
	errs = append(errs, c.disableWinE())
	c.notify()
	return errors.Join(errs...)
}

func (c Classes) disableVerb(shell string) error {
	verb := c.key(shell + `\` + Verb)
	prev, err := readValue(verb, previousDefault)
	if err != nil {
		return err
	}
	def, err := readValue(c.key(shell), "")
	if err != nil {
		return err
	}
	if strings.EqualFold(def.s, Verb) {
		prev.set = prev.s != ""
		if err := c.put(c.key(shell), "", prev); err != nil {
			return err
		}
	}
	if err := c.change(); err != nil {
		return err
	}
	return deleteTree(verb)
}

func (c Classes) notify() {
	if c.Notify {
		procSHChangeNotify.Call(shcneAssocChanged, shcnfIDList, 0, 0)
	}
}

// exeOf returns the program of a command line: the quoted first part, or
// up to the first space.
func exeOf(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : 1+i]
		}
		return cmd[1:]
	}
	if i := strings.IndexByte(cmd, ' '); i >= 0 {
		return cmd[:i]
	}
	return cmd
}

// empty reports whether the key at path exists without subkeys or values.
func empty(path string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	st, err := k.Stat()
	return err == nil && st.SubKeyCount == 0 && st.ValueCount == 0
}

// deleteTree removes the key at path with everything below it; a missing
// key is no error.
func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	names, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := deleteTree(path + `\` + n); err != nil {
			return err
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", path, err)
	}
	return nil
}

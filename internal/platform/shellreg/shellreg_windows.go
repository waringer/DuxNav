package shellreg

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procSHChangeNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")

const (
	shcneAssocChanged = 0x08000000
	shcnfIDList       = 0x0000

	// winE is the class of This PC whose verb opennewwindow Win+E runs.
	winE = `CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}`

	marker           = "DuxNav"           // on opennewwindow: the verb is ours
	previousDefault  = "PreviousDefault"  // on the verb: the default verb before
	previousCommand  = "PreviousCommand"  // on opennewwindow: the command before
	previousDelegate = "PreviousDelegate" // on opennewwindow: DelegateExecute before
)

var shells = []string{`Directory\shell`, `Drive\shell`}

func (c Classes) key(rel string) string { return c.Root + `\` + rel }

func (c Classes) winEVerb() string { return c.key(winE + `\shell\opennewwindow`) }

// Status reports what is registered and the executable the entries run
// (the first one found).
func (c Classes) Status() (State, string, error) {
	on, exe := 0, ""
	for _, s := range shells {
		if e, ok := c.verbExe(s); ok {
			on++
			if exe == "" {
				exe = e
			}
		}
	}
	if e, ok := c.winEExe(); ok {
		on++
		if exe == "" {
			exe = e
		}
	}
	switch on {
	case 0:
		return Off, "", nil
	case len(shells) + 1:
		return On, exe, nil
	}
	return Partial, exe, nil
}

// verbExe reports whether DuxNav's verb under shell is there and the
// default, and the executable it runs.
func (c Classes) verbExe(shell string) (string, bool) {
	if def, _ := readString(c.key(shell), ""); !strings.EqualFold(def, Verb) {
		return "", false
	}
	cmd, err := readString(c.key(shell+`\`+Verb+`\command`), "")
	if err != nil {
		return "", false
	}
	return exeOf(cmd), true
}

func (c Classes) winEExe() (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, c.winEVerb(), registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	_, _, err = k.GetIntegerValue(marker)
	k.Close()
	if err != nil {
		return "", false
	}
	cmd, err := readString(c.winEVerb()+`\command`, "")
	if err != nil {
		return "", false
	}
	return exeOf(cmd), true
}

// Enable registers exe for folders, drives and Win+E; parts already there
// are written anew.
func (c Classes) Enable(exe string) error {
	for _, s := range shells {
		if err := c.enableVerb(s, exe); err != nil {
			return err
		}
	}
	if err := c.enableWinE(exe); err != nil {
		return err
	}
	c.notify()
	return nil
}

func (c Classes) enableVerb(shell, exe string) error {
	sk, _, err := registry.CreateKey(registry.CURRENT_USER, c.key(shell), registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer sk.Close()
	vk, _, err := registry.CreateKey(registry.CURRENT_USER, c.key(shell+`\`+Verb), registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer vk.Close()
	if old, _, err := sk.GetStringValue(""); err == nil && !strings.EqualFold(old, Verb) {
		if err := vk.SetStringValue(previousDefault, old); err != nil {
			return err
		}
	}
	if err := vk.SetStringValue("", "Open in DuxNav"); err != nil {
		return err
	}
	if err := vk.SetStringValue("Icon", `"`+exe+`",0`); err != nil {
		return err
	}
	if err := setString(c.key(shell+`\`+Verb+`\command`), "", `"`+exe+`" "%V"`); err != nil {
		return err
	}
	return sk.SetStringValue("", Verb)
}

func (c Classes) enableWinE(exe string) error {
	vk, _, err := registry.CreateKey(registry.CURRENT_USER, c.winEVerb(), registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer vk.Close()
	if _, _, err := vk.GetIntegerValue(marker); err != nil {
		// Someone else's verb: keep what it ran, to give it back.
		if k, err := registry.OpenKey(registry.CURRENT_USER, c.winEVerb()+`\command`, registry.QUERY_VALUE); err == nil {
			if v, _, err := k.GetStringValue(""); err == nil {
				vk.SetStringValue(previousCommand, v)
			}
			if v, _, err := k.GetStringValue("DelegateExecute"); err == nil {
				vk.SetStringValue(previousDelegate, v)
			}
			k.Close()
		}
	}
	ck, _, err := registry.CreateKey(registry.CURRENT_USER, c.winEVerb()+`\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer ck.Close()
	if err := ck.SetStringValue("", `"`+exe+`"`); err != nil {
		return err
	}
	// An empty DelegateExecute makes Windows run the command instead of
	// the Explorer's own handler.
	if err := ck.SetStringValue("DelegateExecute", ""); err != nil {
		return err
	}
	return vk.SetDWordValue(marker, 1)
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
	prev, _ := readString(verb, previousDefault)
	if def, err := readString(c.key(shell), ""); err == nil && strings.EqualFold(def, Verb) {
		k, err := registry.OpenKey(registry.CURRENT_USER, c.key(shell), registry.SET_VALUE)
		if err != nil {
			return err
		}
		if prev != "" {
			err = k.SetStringValue("", prev)
		} else {
			err = k.DeleteValue("")
		}
		k.Close()
		if err != nil {
			return err
		}
	}
	return deleteTree(verb)
}

func (c Classes) disableWinE() error {
	vk, err := registry.OpenKey(registry.CURRENT_USER, c.winEVerb(), registry.QUERY_VALUE)
	if err != nil {
		return nil // nothing there
	}
	_, _, mine := vk.GetIntegerValue(marker)
	prevCmd, _, cmdErr := vk.GetStringValue(previousCommand)
	prevDel, _, delErr := vk.GetStringValue(previousDelegate)
	vk.Close()
	if mine != nil {
		return nil // someone else's
	}
	if err := deleteTree(c.winEVerb()); err != nil {
		return err
	}
	if cmdErr == nil || delErr == nil {
		ck, _, err := registry.CreateKey(registry.CURRENT_USER, c.winEVerb()+`\command`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer ck.Close()
		if cmdErr == nil {
			ck.SetStringValue("", prevCmd)
		}
		if delErr == nil {
			ck.SetStringValue("DelegateExecute", prevDel)
		}
		return nil
	}
	// Empty keys left over from Enable go too.
	for _, k := range []string{c.key(winE + `\shell`), c.key(winE)} {
		if empty(k) {
			registry.DeleteKey(registry.CURRENT_USER, k)
		}
	}
	return nil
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
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, v)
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

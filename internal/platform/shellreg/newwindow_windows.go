package shellreg

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	// winE is the class of This PC whose verb opennewwindow Win+E runs.
	winE = `CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}`

	// Values DuxNav keeps on opennewwindow.
	marker           = "DuxNav"           // DuxNav registered itself
	ownCommand       = "Command"          // the command it wrote; missing in entries of older versions
	previousCommand  = "PreviousCommand"  // the command before
	previousDelegate = "PreviousDelegate" // DelegateExecute before

	delegate = "DelegateExecute" // on the key command
)

func (c Classes) winEVerb() string { return c.key(winE + `\shell\opennewwindow`) }

func (c Classes) winECommand() string { return c.winEVerb() + `\command` }

// winEOwned reports whether Win+E runs what DuxNav registered: its marker
// is there and the command is still the one it wrote. With another command
// a program took Win+E over since. An entry of an older version, which did
// not keep its command, counts as DuxNav's.
func (c Classes) winEOwned() (bool, error) {
	if _, err := readDWord(registry.CURRENT_USER, c.winEVerb(), marker); err != nil {
		return false, ignoreMissing(err)
	}
	own, err := readValue(c.winEVerb(), ownCommand)
	if err != nil {
		return false, err
	}
	if !own.set {
		return true, nil
	}
	cur, err := readValue(c.winECommand(), "")
	if err != nil {
		return false, err
	}
	return cur.set && cur.s == own.s, nil
}

// winEPart reads how Win+E is registered.
func (c Classes) winEPart() (part, error) {
	owned, err := c.winEOwned()
	if err != nil || !owned {
		return part{}, err
	}
	cmd, err := readValue(c.winECommand(), "")
	if err != nil {
		return part{}, err
	}
	del, err := readValue(c.winECommand(), delegate)
	if err != nil {
		return part{}, err
	}
	exe := exeOf(cmd.s)
	return part{there: true, works: exe != "" && del.set && del.s == "", exe: exe}, nil
}

// enableWinE makes Win+E run exe. The order of the steps lets winEOwned
// tell, wherever it stops, whose command is there: DuxNav's command is
// written only after the one of another program is kept, and the kept one is
// never replaced by DuxNav's own.
func (c Classes) enableWinE(exe string) error {
	owned, err := c.winEOwned()
	if err != nil {
		return err
	}
	verb, cmd := c.winEVerb(), c.winECommand()
	own := value{s: `"` + exe + `"`, set: true}
	if owned {
		// Without ownCommand the entry counts as DuxNav's while the command
		// changes.
		if err := c.del(verb, ownCommand); err != nil {
			return err
		}
	} else {
		prevCmd, err := readValue(cmd, "")
		if err != nil {
			return err
		}
		prevDel, err := readValue(cmd, delegate)
		if err != nil {
			return err
		}
		if err := c.put(verb, previousCommand, prevCmd); err != nil {
			return err
		}
		if err := c.put(verb, previousDelegate, prevDel); err != nil {
			return err
		}
		if err := c.put(verb, ownCommand, own); err != nil {
			return err
		}
		if err := c.mark(); err != nil {
			return err
		}
	}
	if err := c.put(cmd, "", own); err != nil {
		return err
	}
	// An empty DelegateExecute makes Windows run the command instead of the
	// Explorer's own handler.
	if err := c.put(cmd, delegate, value{set: true}); err != nil {
		return err
	}
	return c.put(verb, ownCommand, own)
}

// disableWinE gives Win+E back to the command before, or leaves the one of
// a program that took it over since, and removes what DuxNav kept.
func (c Classes) disableWinE() error {
	owned, err := c.winEOwned()
	if err != nil {
		return err
	}
	verb, cmd := c.winEVerb(), c.winECommand()
	if owned {
		prevCmd, err := readValue(verb, previousCommand)
		if err != nil {
			return err
		}
		prevDel, err := readValue(verb, previousDelegate)
		if err != nil {
			return err
		}
		// The command last: until then the entry counts as DuxNav's, and
		// switching off again finishes the work.
		if err := c.put(cmd, delegate, prevDel); err != nil {
			return err
		}
		if err := c.put(cmd, "", prevCmd); err != nil {
			return err
		}
	}
	// The marker first: alone it would claim the command for DuxNav.
	for _, name := range []string{marker, ownCommand, previousCommand, previousDelegate} {
		if err := c.del(verb, name); err != nil {
			return err
		}
	}
	// Empty keys left over from Enable go too.
	for _, k := range []string{cmd, verb, c.key(winE + `\shell`), c.key(winE)} {
		if empty(k) {
			if err := c.delKey(k); err != nil {
				return err
			}
		}
	}
	return nil
}

// mark sets the marker.
func (c Classes) mark() error {
	if err := c.change(); err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, c.winEVerb(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(marker, 1)
}

// value is a string of the registry with its type; set is false if there
// is none.
type value struct {
	s      string
	expand bool // REG_EXPAND_SZ
	set    bool
}

// readValue reads a string; a missing key or value is no error.
func readValue(path, name string) (value, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return value{}, ignoreMissing(err)
	}
	defer k.Close()
	s, typ, err := k.GetStringValue(name)
	if err != nil {
		return value{}, ignoreMissing(err)
	}
	return value{s: s, expand: typ == registry.EXPAND_SZ, set: true}, nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// put writes v, or removes the value if v is none.
func (c Classes) put(path, name string, v value) error {
	if !v.set {
		return c.del(path, name)
	}
	if err := c.change(); err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if v.expand {
		return k.SetExpandStringValue(name, v.s)
	}
	return k.SetStringValue(name, v.s)
}

// del removes a value; a missing key or value is no error.
func (c Classes) del(path, name string) error {
	if err := c.change(); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return ignoreMissing(err)
	}
	defer k.Close()
	return ignoreMissing(k.DeleteValue(name))
}

func (c Classes) delKey(path string) error {
	if err := c.change(); err != nil {
		return err
	}
	return ignoreMissing(registry.DeleteKey(registry.CURRENT_USER, path))
}

// change comes before every change of the registry; tests make it fail.
func (c Classes) change() error {
	if c.step == nil {
		return nil
	}
	return c.step()
}

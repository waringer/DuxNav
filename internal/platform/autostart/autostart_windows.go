package autostart

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func (r Run) run() string      { return r.Root + `\Run` }
func (r Run) approved() string { return r.Root + `\Explorer\StartupApproved\Run` }

// Status reports whether the entry exists and whether the Task Manager has
// disabled it, and the executable it starts. The approval is 12 bytes; an
// odd first byte means disabled, no value means enabled.
func (r Run) Status() (State, string, error) {
	cmd, err := readString(r.run(), Name)
	if errors.Is(err, registry.ErrNotExist) {
		return Off, "", nil
	}
	if err != nil {
		return Off, "", err
	}
	exe := exeOf(cmd)
	b, err := readBinary(r.approved(), Name)
	if errors.Is(err, registry.ErrNotExist) || (err == nil && len(b) == 0) {
		return On, exe, nil
	}
	if err != nil {
		return Off, exe, err
	}
	if b[0]&1 != 0 {
		return Disabled, exe, nil
	}
	return On, exe, nil
}

// Enable writes the entry for exe and enables an approval the Task Manager
// has written before.
func (r Run) Enable(exe string) error {
	if err := setString(r.run(), Name, `"`+exe+`" `+Flag); err != nil {
		return err
	}
	_, err := readBinary(r.approved(), Name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, r.approved(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	v := make([]byte, 12)
	v[0] = 2
	return k.SetBinaryValue(Name, v)
}

// Disable removes the entry and its approval.
func (r Run) Disable() error {
	if err := deleteValue(r.run(), Name); err != nil {
		return err
	}
	return deleteValue(r.approved(), Name)
}

// exeOf returns the executable of a command line: the quoted first part,
// or everything before the first space.
func exeOf(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.IndexByte(cmd[1:], '"'); i >= 0 {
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

func readBinary(path, name string) ([]byte, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	v, _, err := k.GetBinaryValue(name)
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

// deleteValue removes a value; a missing key or value is no error.
func deleteValue(path, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

package shellreg

import (
	"errors"
	"sort"

	"golang.org/x/sys/windows/registry"
)

const (
	hooksKey  = `\Microsoft\Windows\CurrentVersion\Explorer\ShellExecuteHooks`
	policyKey = `\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	hooksOn   = "EnableShellExecuteHooks"
)

// Hooks returns the programs (DLL paths, else class ids) that hook into
// ShellExecute in the Explorer. Such a hook sees Win+E and opened folders
// before the verbs DuxNav registers, so another file manager may keep
// them. Windows only loads the hooks when a policy enables them; without
// it Hooks returns none.
func (c Classes) Hooks() ([]string, error) {
	roots := []registry.Key{registry.CURRENT_USER}
	if c.Machine {
		roots = append(roots, registry.LOCAL_MACHINE)
	}
	enabled := false
	for _, r := range roots {
		if v, err := readDWord(r, c.Software+policyKey, hooksOn); err == nil && v != 0 {
			enabled = true
		}
	}
	if !enabled {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range roots {
		names, err := valueNames(r, c.Software+hooksKey)
		if err != nil {
			return nil, err
		}
		for _, id := range names {
			name := c.hookDLL(roots, id)
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// hookDLL returns the DLL of the class id, or the id when none is found.
func (c Classes) hookDLL(roots []registry.Key, id string) string {
	for _, r := range roots {
		k, err := registry.OpenKey(r, c.Software+`\Classes\CLSID\`+id+`\InprocServer32`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && v != "" {
			if x, err := registry.ExpandString(v); err == nil {
				v = x
			}
			return v
		}
	}
	return id
}

func readDWord(root registry.Key, path, name string) (uint64, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, err
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err
}

// valueNames lists the values of the key at path; a missing key has none.
func valueNames(root registry.Key, path string) ([]string, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer k.Close()
	return k.ReadValueNames(-1)
}

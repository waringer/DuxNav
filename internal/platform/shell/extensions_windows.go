//go:build windows

package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// Extension is a context menu handler of another program.
type Extension struct {
	ID   string // CLSID in braces, upper case
	Name string // for messages
	DLL  string
}

// Extensions lists the context menu handlers of other programs that can be
// asked one by one: in-process ones for a single-threaded apartment, with a
// DLL outside the Windows folder. All others (packaged, .NET, without a
// threading model) stay with the shell. It reads all classes of the registry
// and takes up to a second.
func Extensions() []Extension {
	names := map[string]string{} // by CLSID
	note := func(class string) {
		k, err := registry.OpenKey(registry.CLASSES_ROOT, class+`\shellex\ContextMenuHandlers`, registry.READ)
		if err != nil {
			return
		}
		defer k.Close()
		subs, _ := k.ReadSubKeyNames(-1)
		for _, n := range subs {
			id := handlerID(n, registryDefault(k, n))
			if id != "" && names[id] == "" {
				names[id] = strings.TrimSpace(n)
			}
		}
	}
	under := func(prefix string) {
		k, err := registry.OpenKey(registry.CLASSES_ROOT, prefix, registry.READ)
		if err != nil {
			return
		}
		subs, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, c := range subs {
			if prefix != "" {
				c = prefix + `\` + c
			}
			note(c)
		}
	}
	under("")
	under("SystemFileAssociations")
	note(`Directory\Background`)

	win := os.Getenv("SystemRoot")
	var out []Extension
	for id, name := range names {
		base := `CLSID\` + id
		k, err := registry.OpenKey(registry.CLASSES_ROOT, base+`\InprocServer32`, registry.READ)
		if err != nil {
			continue
		}
		dll, _, _ := k.GetStringValue("")
		model, _, _ := k.GetStringValue("ThreadingModel")
		k.Close()
		dll, _ = registry.ExpandString(dll)
		dll = strings.Trim(dll, `"`)
		if !separable(dll, model, win) {
			continue
		}
		title := registryDefault(registry.CLASSES_ROOT, base)
		out = append(out, Extension{ID: id, Name: extensionName(name, title, dll), DLL: dll})
	}
	slices.SortFunc(out, func(a, b Extension) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// registryDefault is the default value of the key path below k, empty
// without one.
func registryDefault(k registry.Key, path string) string {
	sk, err := registry.OpenKey(k, path, registry.READ)
	if err != nil {
		return ""
	}
	defer sk.Close()
	v, _, _ := sk.GetStringValue("")
	return v
}

// handlerID is the CLSID of a handler: the default value of its key or the
// name of the key; empty if neither is one.
func handlerID(key, value string) string {
	for _, s := range []string{value, key} {
		s = strings.ToUpper(strings.TrimSpace(s))
		if _, err := windows.GUIDFromString(s); err == nil {
			return s
		}
	}
	return ""
}

// separable reports whether an extension in dll can be asked by itself.
func separable(dll, model, winDir string) bool {
	if !filepath.IsAbs(dll) || strings.HasPrefix(strings.ToLower(dll), strings.ToLower(winDir)+`\`) {
		return false
	}
	return strings.EqualFold(model, "Apartment") || strings.EqualFold(model, "Both")
}

// extensionName is the name shown for an extension: the name of its key,
// else the title of its class, else its DLL.
func extensionName(key, title, dll string) string {
	if key != "" && !strings.HasPrefix(key, "{") {
		return key
	}
	if title = strings.TrimSpace(title); title != "" {
		return title
	}
	return filepath.Base(dll)
}

// guidOf parses an Extension.ID.
func guidOf(id string) (com.GUID, error) {
	g, err := windows.GUIDFromString(id)
	return com.GUID{Data1: g.Data1, Data2: g.Data2, Data3: g.Data3, Data4: g.Data4}, err
}

//go:build windows

package platform

import (
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// RealCase returns path (absolute and clean) in the case the system uses:
// the drive letter upper case, the share name as the server lists it and
// each folder below as stored. The server name stays as given; links are
// not resolved. From a part that cannot be read, or whose stored name
// differs in more than the case (a short name like PROGRA~1), on, the path
// stays as given. It reads the disk or the network: not on the UI
// goroutine.
func RealCase(path string) string {
	return realCase(path, findName, Shares)
}

// realCase is RealCase with the lookups given: find returns the stored name
// of the entry path, shares the disk shares of a server.
func realCase(path string, find func(path string) (string, bool), shares func(server string) ([]string, error)) string {
	vol := filepath.VolumeName(path)
	var out string
	switch {
	case len(vol) == 2 && vol[1] == ':':
		out = strings.ToUpper(vol)
	case strings.HasPrefix(vol, `\\`) && !strings.HasPrefix(vol, `\\?\`) && !strings.HasPrefix(vol, `\\.\`):
		server, share, ok := strings.Cut(vol[2:], `\`)
		if !ok {
			return path
		}
		if names, err := shares(server); err == nil {
			if i := slices.IndexFunc(names, func(n string) bool { return winpath.Same(n, share) }); i >= 0 && !slices.Contains(names, share) {
				share = names[i]
			}
		}
		out = `\\` + server + `\` + share
	default:
		return path
	}
	rest := path[len(vol):]
	if strings.HasPrefix(rest, `\`) {
		out += `\`
	}
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' })
	for i, p := range parts {
		name, ok := "", false
		if !strings.ContainsAny(p, "*?") {
			name, ok = find(filepath.Join(out, p))
		}
		if !ok || !winpath.Same(name, p) {
			out = filepath.Join(append([]string{out}, parts[i:]...)...)
			break
		}
		out = filepath.Join(out, name)
	}
	if !winpath.Same(out, path) {
		return path
	}
	return out
}

// findName returns the name of the entry path as stored (not the target of
// a link).
func findName(path string) (string, bool) {
	p, err := winpath.UTF16(path)
	if err != nil {
		return "", false
	}
	var fd windows.Win32finddata
	h, err := windows.FindFirstFile(p, &fd)
	if err != nil {
		return "", false
	}
	windows.FindClose(h)
	return windows.UTF16ToString(fd.FileName[:]), true
}

//go:build windows

package platform

import (
	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
)

// KnownFolders returns the user's standard folders that exist (Desktop,
// Documents, …) in a fixed order.
func KnownFolders() []KnownFolder {
	ids := []struct {
		key  string
		name i18n.Msg
		id   *windows.KNOWNFOLDERID
	}{
		{"desktop", "Desktop", windows.FOLDERID_Desktop},
		{"documents", "Documents", windows.FOLDERID_Documents},
		{"downloads", "Downloads", windows.FOLDERID_Downloads},
		{"pictures", "Pictures", windows.FOLDERID_Pictures},
		{"music", "Music", windows.FOLDERID_Music},
		{"videos", "Videos", windows.FOLDERID_Videos},
		{"home", "place\x04Home", windows.FOLDERID_Profile},
	}
	var out []KnownFolder
	for _, k := range ids {
		if p, err := windows.KnownFolderPath(k.id, windows.KF_FLAG_DEFAULT); err == nil && p != "" {
			out = append(out, KnownFolder{ID: k.key, Name: k.name, Path: p})
		}
	}
	return out
}

// ExpandEnv expands %VAR% references like Explorer's address bar does.
func ExpandEnv(s string) string { return expandEnv(s) }

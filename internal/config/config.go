// Package config reads and writes DuxNav's configuration files.
//
// Files live in the user's configuration directory (%APPDATA%\DuxNav,
// ~/.config/duxnav) or, in portable mode, in a "config" folder next to the
// executable. They are read as JSONC (comments and trailing commas allowed)
// and written as strict, indented JSON. Every file carries a "version"
// field; older files are migrated step by step when loaded.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/tailscale/hujson"
)

// PortableMarker is the file next to the executable that enables portable
// mode.
const PortableMarker = "duxnav.portable"

// Migration upgrades a decoded file by one version (index i: from i to i+1).
type Migration func(m map[string]any) error

var dirOverride string

// SetDir overrides the configuration directory (tests, command line).
func SetDir(dir string) { dirOverride = dir }

// Dir returns the configuration directory. It is not created.
func Dir() (string, error) {
	if dirOverride != "" {
		return dirOverride, nil
	}
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	user, uerr := os.UserConfigDir()
	dir := dirFor(exe, user, runtime.GOOS, fileExists)
	if dir == "" {
		return "", fmt.Errorf("no configuration directory: %w", uerr)
	}
	return dir, nil
}

// dirFor picks the configuration directory: portable next to exe if the
// marker exists, else below the user's configuration directory.
func dirFor(exe, userConfig, goos string, exists func(string) bool) string {
	if exe != "" {
		exeDir := filepath.Dir(exe)
		if exists(filepath.Join(exeDir, PortableMarker)) {
			return filepath.Join(exeDir, "config")
		}
	}
	if userConfig == "" {
		return ""
	}
	name := "duxnav"
	if goos == "windows" || goos == "darwin" {
		name = "DuxNav"
	}
	return filepath.Join(userConfig, name)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Load reads name from the configuration directory into v, applying
// migrations to files older than len(migrations). A missing file returns
// an error matching fs.ErrNotExist.
func Load(name string, v any, migrations []Migration) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return decode(data, v, migrations)
}

// LoadPlain is Load and also reports whether the file is plain JSON: false
// if it has comments or trailing commas, which Save does not keep.
func LoadPlain(name string, v any, migrations []Migration) (plain bool, err error) {
	dir, err := Dir()
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return false, err
	}
	if std, err := hujson.Standardize(bytes.Clone(data)); err == nil {
		plain = bytes.Equal(std, data)
	}
	return plain, decode(data, v, migrations)
}

// Decode reads JSONC data into v like Load, for files that do not come from
// the configuration directory (e.g. embedded defaults).
func Decode(data []byte, v any, migrations []Migration) error {
	return decode(data, v, migrations)
}

func decode(data []byte, v any, migrations []Migration) error {
	std, err := hujson.Standardize(data)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(std, &m); err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	ver := 0
	if f, ok := m["version"].(float64); ok {
		ver = int(f)
	}
	if ver > len(migrations) {
		return fmt.Errorf("version %d is newer than this program (%d)", ver, len(migrations))
	}
	if ver < len(migrations) {
		for ; ver < len(migrations); ver++ {
			if err := migrations[ver](m); err != nil {
				return fmt.Errorf("migrate from version %d: %w", ver, err)
			}
		}
		m["version"] = ver
		if std, err = json.Marshal(m); err != nil {
			return err
		}
	}
	return json.Unmarshal(std, v)
}

// Save writes v as name into the configuration directory, atomically: a
// crash leaves either the old or the new file.
func Save(name string, v any) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Quarantine renames name in the configuration directory to name.bad (an
// older one is replaced), so that a file that cannot be read is kept when
// a new one is written. It returns the new path.
func Quarantine(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	bad := filepath.Join(dir, name+".bad")
	if err := os.Rename(filepath.Join(dir, name), bad); err != nil {
		return "", err
	}
	return bad, nil
}

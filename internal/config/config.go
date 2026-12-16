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
	"sync"
	"testing"

	"github.com/tailscale/hujson"
)

// PortableMarker is the file next to the executable that enables portable
// mode.
const PortableMarker = "duxnav.portable"

// Migration upgrades a decoded file by one version (index i: from i to i+1).
type Migration func(m map[string]any) error

var dirOverride string

// SetDir overrides the configuration directory (tests, command line); ""
// goes back to the default one.
func SetDir(dir string) { dirOverride = dir }

// sandboxPrefix starts the name of the configuration directory of a test
// binary (see Dir).
const sandboxPrefix = "DuxNavConfig-"

var sandbox struct {
	mu  sync.Mutex
	dir string
}

// isTest reports whether the process is a test binary; a variable for the
// test of the default directory.
var isTest = testing.Testing

// Dir returns the configuration directory. It is not created, except in a
// test binary: there the default is a folder in the temp folder, made on
// first use, and never the user's configuration. A test that sets its own
// with SetDir and goes back with SetDir("") cannot let a file saved late
// in the background reach the real one.
func Dir() (string, error) {
	if dirOverride != "" {
		return dirOverride, nil
	}
	if isTest() {
		return sandboxDir()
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

// sandboxDir returns the default configuration directory of a test binary,
// made on first use.
func sandboxDir() (string, error) {
	sandbox.mu.Lock()
	defer sandbox.mu.Unlock()
	if sandbox.dir == "" {
		dir, err := os.MkdirTemp("", sandboxPrefix)
		if err != nil {
			return "", fmt.Errorf("no configuration directory: %w", err)
		}
		sandbox.dir = dir
	}
	return sandbox.dir, nil
}

// RemoveTestDir removes the default configuration directory of a test
// binary, if Dir made one; testtemp's cleanup calls it after the tests.
func RemoveTestDir() {
	sandbox.mu.Lock()
	defer sandbox.mu.Unlock()
	if sandbox.dir != "" {
		os.RemoveAll(sandbox.dir)
		sandbox.dir = ""
	}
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
	return filepath.Join(userConfig, appName(goos))
}

// CacheDir returns the folder for caches that can be made again, such as
// the thumbnails; it is not created. Portable: the folder "cache" next to
// the executable; else below the user's cache folder (Windows:
// %LOCALAPPDATA%\DuxNav). With SetDir and in a test binary: the folder
// "cache" in the configuration directory, never the user's one.
func CacheDir() (string, error) {
	if dirOverride != "" || isTest() {
		dir, err := Dir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "cache"), nil
	}
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	user, uerr := os.UserCacheDir()
	dir := cacheDirFor(exe, user, runtime.GOOS, fileExists)
	if dir == "" {
		return "", fmt.Errorf("no cache directory: %w", uerr)
	}
	return dir, nil
}

// cacheDirFor picks the cache folder as dirFor the configuration
// directory.
func cacheDirFor(exe, userCache, goos string, exists func(string) bool) string {
	if exe != "" {
		exeDir := filepath.Dir(exe)
		if exists(filepath.Join(exeDir, PortableMarker)) {
			return filepath.Join(exeDir, "cache")
		}
	}
	if userCache == "" {
		return ""
	}
	return filepath.Join(userCache, appName(goos))
}

// appName is the name of DuxNav's folders on goos.
func appName(goos string) string {
	if goos == "windows" || goos == "darwin" {
		return "DuxNav"
	}
	return "duxnav"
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

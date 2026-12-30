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
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/tailscale/hujson"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

// PortableMarker is the file next to the executable that enables portable
// mode.
const PortableMarker = "duxnav.portable"

// Migration upgrades a decoded file by one version (index i: from i to i+1).
type Migration func(m map[string]any) error

// dirOverride is the directory of SetDir, nil or "" for none; atomic, as
// goroutines ask for the directory in the background.
var dirOverride atomic.Pointer[string]

// SetDir overrides the configuration directory (tests, command line); ""
// goes back to the default one.
func SetDir(dir string) { dirOverride.Store(&dir) }

// overrideDir returns the directory of SetDir, "" for none.
func overrideDir() string {
	if p := dirOverride.Load(); p != nil {
		return *p
	}
	return ""
}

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
	if dir := overrideDir(); dir != "" {
		return dir, nil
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
	if overrideDir() != "" || isTest() {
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
	_, err := load(name, v, migrations, false)
	return err
}

// LoadPlain is Load and also reports whether the file is plain JSON: false
// if it has comments or trailing commas, which Save does not keep.
func LoadPlain(name string, v any, migrations []Migration) (plain bool, err error) {
	return load(name, v, migrations, true)
}

// maxConfigSize is the largest configuration file Load reads (a variable
// for the tests).
var maxConfigSize int64 = 16 << 20

// load reads name like Load; with plain it also reports whether the file is
// plain JSON. A file that is migrated is first kept as name.v<old>.bak.
func load(name string, v any, migrations []Migration, plain bool) (bool, error) {
	dir, err := Dir()
	if err != nil {
		return false, err
	}
	path := filepath.Join(dir, name)
	data, err := readLimited(path, maxConfigSize)
	if err != nil {
		return false, err
	}
	isPlain := false
	if plain {
		if std, err := hujson.Standardize(bytes.Clone(data)); err == nil {
			isPlain = bytes.Equal(std, data)
		}
	}
	// decode standardizes in place: the copy keeps the bytes as read.
	from, err := decode(bytes.Clone(data), v, migrations)
	if from >= 0 {
		backup(fmt.Sprintf("%s.v%d.bak", path, from), data)
	}
	return isPlain, err
}

// ReadFile reads the configuration file path as it is, failing if it is
// larger than Load takes.
func ReadFile(path string) ([]byte, error) { return readLimited(path, maxConfigSize) }

// readLimited reads the file path, failing if it is larger than limit.
func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file is larger than %d MiB", limit>>20)
	}
	return data, nil
}

// backup writes data to path unless a file is already there: the first
// copy of a version is kept, so path never holds an unfinished one. A failure
// is logged only.
func backup(path string, data []byte) {
	_, err := os.Lstat(path)
	if err == nil {
		return
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = writeAtomic(path, data)
	}
	if err != nil {
		dlog.Errorf("config: backup before migration: %v", err)
	}
}

// Decode reads JSONC data into v like Load, for files that do not come from
// the configuration directory (e.g. embedded defaults).
func Decode(data []byte, v any, migrations []Migration) error {
	_, err := decode(data, v, migrations)
	return err
}

// decode reads JSONC data into v. from is the version the data was migrated
// from, -1 if it was not.
func decode(data []byte, v any, migrations []Migration) (from int, err error) {
	std, err := hujson.Standardize(data)
	if err != nil {
		return -1, &ParseError{err}
	}
	var m map[string]any
	if err := json.Unmarshal(std, &m); err != nil {
		return -1, &ParseError{err}
	}
	if m == nil { // null
		return -1, errNotObject
	}
	ver, err := version(m)
	if err != nil {
		return -1, err
	}
	if ver > len(migrations) {
		return -1, fmt.Errorf("version %d is newer than this program (%d)", ver, len(migrations))
	}
	from = -1
	if ver < len(migrations) {
		from = ver
		for ; ver < len(migrations); ver++ {
			if err := migrations[ver](m); err != nil {
				return -1, fmt.Errorf("migrate from version %d: %w", ver, err)
			}
		}
		m["version"] = ver
		if std, err = json.Marshal(m); err != nil {
			return -1, err
		}
	}
	return from, json.Unmarshal(std, v)
}

// errNotObject: the file holds null or no JSON object.
var errNotObject = errors.New("not an object")

// version reads the "version" field of m: missing is 0; anything but a
// whole number ≥ 0 is an error (a negative one would index the migrations).
func version(m map[string]any) (int, error) {
	v, ok := m["version"]
	if !ok {
		return 0, nil
	}
	f, ok := v.(float64)
	if !ok || f < 0 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, fmt.Errorf("version must be a whole number ≥ 0, not %s", jsonText(v))
	}
	return int(f), nil
}

// jsonText shows v as it was written, for messages.
func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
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
	return writeAtomic(filepath.Join(dir, name), data)
}

// WriteFile writes data as it is to the configuration file path, as Save
// does, creating its folder if need be.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// writeTo writes data to f; replaced in tests.
var writeTo = func(f *os.File, data []byte) error {
	_, err := f.Write(data)
	return err
}

// writeAtomic writes data to path through a temporary file next to it, which
// takes its place once it is complete.
func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	werr := writeTo(f, data)
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Quarantine renames name in the configuration directory to name.bad, or
// name.2.bad and so on if that is taken (older copies are kept), so that a
// file that cannot be read is kept when a new one is written. It returns
// the new path.
func Quarantine(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	for n := 1; n <= maxQuarantined; n++ {
		bad := filepath.Join(dir, name+".bad")
		if n > 1 {
			bad = filepath.Join(dir, fmt.Sprintf("%s.%d.bad", name, n))
		}
		// Rename would replace a file that is there.
		if _, err := os.Lstat(bad); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.Rename(filepath.Join(dir, name), bad); err != nil {
			return "", err
		}
		return bad, nil
	}
	return "", fmt.Errorf("too many quarantined copies of %s", name)
}

// maxQuarantined is the most copies Quarantine keeps of one file.
const maxQuarantined = 99

// ParseError is why the JSON of a file cannot be read. It is shown in
// English in every language, as a whole: the parsers know no other, and
// translating the end of it alone would mix the two.
type ParseError struct{ Err error }

func (e *ParseError) Error() string   { return "parse: " + e.Err.Error() }
func (e *ParseError) ErrText() string { return e.Error() }
func (e *ParseError) Unwrap() error   { return e.Err }

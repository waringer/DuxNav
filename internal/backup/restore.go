package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Limits of a backup that is read, counted while unpacking, whatever the
// ZIP file says about itself; variables for the tests.
var (
	maxFile    int64 = 16 << 20  // one file, as config.ReadFile takes
	maxTotal   int64 = 256 << 20 // the ZIP file, and all files unpacked
	maxEntries       = 10000
)

// Names are the files a backup may hold.
type Names struct {
	Files   []string // the configuration files
	Session string   // the file of the session
	Themes  string   // the folder of the own themes
	Langs   string   // the folder of the own translations
}

// Content is a backup as read, checked whole.
type Content struct {
	Manifest Manifest // Absent holds only names of configuration files
	Files    map[string][]byte
	// Unknown are the files this version has no use for, sorted.
	Unknown []string
}

// ReadZip reads the file at path for Read.
func ReadZip(path string) ([]byte, error) {
	f, err := winpath.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTotal+1))
	if err == nil && int64(len(data)) > maxTotal {
		err = i18n.Errorf("it is larger than %d MiB", maxTotal>>20)
	}
	return data, err
}

// Read unpacks the backup data and checks all of it: that it is one, of a
// format known here, undamaged, and that its names stay in the
// configuration folder. Nothing of a backup that fails is to be used.
func Read(data []byte, names Names) (*Content, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, i18n.Errorf("it is no complete ZIP file: %w", err)
	}
	if len(z.File) > maxEntries {
		return nil, i18n.Errorf("it has more than %d files", maxEntries)
	}
	c := &Content{Files: map[string][]byte{}}
	var manifest []byte
	seen := map[string]bool{}
	left := maxTotal
	for _, f := range z.File {
		name := f.Name
		folder := strings.HasSuffix(name, "/")
		if err := checkName(strings.TrimSuffix(name, "/")); err != nil {
			return nil, err
		}
		if folder {
			continue // of another ZIP program; a backup has none
		}
		if k := strings.ToLower(name); seen[k] {
			return nil, i18n.Errorf("it has %q twice", name)
		} else {
			seen[k] = true
		}
		b, err := unpack(f, min(maxFile, left))
		if err != nil {
			return nil, i18n.Errorf("%q in it is damaged or too large: %w", name, err)
		}
		left -= int64(len(b))
		switch {
		case name == ManifestFile:
			manifest = b
		case slices.Contains(names.Files, name), name == names.Session, isThemeFile(name, names.Themes), isLangFile(name, names.Langs):
			c.Files[name] = b
		default:
			c.Unknown = append(c.Unknown, name)
		}
	}
	if manifest == nil {
		return nil, i18n.Errorf("it is no backup of DuxNav: %s is missing", ManifestFile)
	}
	// The format first: a newer one may have other fields.
	var v struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(manifest, &v); err != nil {
		return nil, i18n.Errorf("%s in it cannot be read: %w", ManifestFile, err)
	}
	switch {
	case v.Format < 1:
		return nil, i18n.Errorf("it is no backup of DuxNav: %s has no format", ManifestFile)
	case v.Format > Format:
		return nil, i18n.Errorf("it was made by a newer version of DuxNav (format %d, this version knows %d)", v.Format, Format)
	}
	if err := json.Unmarshal(manifest, &c.Manifest); err != nil {
		return nil, i18n.Errorf("%s in it cannot be read: %w", ManifestFile, err)
	}
	c.Manifest.Absent = slices.DeleteFunc(c.Manifest.Absent, func(n string) bool {
		return !slices.Contains(names.Files, n) || c.Files[n] != nil
	})
	slices.Sort(c.Unknown)
	return c, nil
}

// unpack returns the content of f, checked against its checksum, failing if
// it is larger than limit.
func unpack(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, i18n.Errorf("more than %d bytes", limit)
	}
	return b, nil
}

// isThemeFile reports whether name is a file themeFiles puts into a backup.
func isThemeFile(name, themes string) bool {
	parts := strings.Split(name, "/")
	if themes == "" || len(parts) < 3 || parts[0] != themes {
		return false
	}
	return len(parts) == 3 && strings.EqualFold(parts[2], "theme.json") || strings.EqualFold(path.Ext(name), ".svg")
}

// isLangFile reports whether name is a file langFiles puts into a backup.
func isLangFile(name, langs string) bool {
	folder, file, ok := strings.Cut(name, "/")
	return langs != "" && ok && folder == langs && !strings.Contains(file, "/") && strings.EqualFold(path.Ext(file), langExt)
}

// checkName checks the name of an entry, a relative path with /: the same on
// every system, as a backup may come from another one.
func checkName(name string) error {
	for _, part := range strings.Split(name, "/") {
		if !validPart(part) {
			return i18n.Errorf("it has a name that is not allowed: %q", name)
		}
	}
	return nil
}

// validPart reports whether part names a file or folder on every system and
// nothing else: no "..", no drive or stream, no device of Windows, no dot or
// space at the end, which Windows drops.
func validPart(part string) bool {
	if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || strings.ContainsAny(part, `<>:"\|?*`) {
		return false
	}
	if strings.ContainsFunc(part, func(r rune) bool { return r < 32 }) {
		return false
	}
	stem, _, _ := strings.Cut(part, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if n, ok := strings.CutPrefix(stem, "COM"); ok && isPort(n) {
		return false
	}
	n, ok := strings.CutPrefix(stem, "LPT")
	return !ok || !isPort(n)
}

// isPort reports whether n is the digit of a device such as COM1.
func isPort(n string) bool {
	return len([]rune(n)) == 1 && strings.Contains("123456789¹²³", n)
}

// writeFile writes a file of the configuration; replaced in tests.
var writeFile = config.WriteFile

// Apply writes files, by name with /, into the configuration folder dir and
// removes those of remove. If something fails, all is put back as it was; the
// error says so if that fails too. Nothing else may write there meanwhile.
func Apply(dir string, files map[string][]byte, remove []string) error {
	at := func(name string) string {
		return winpath.Long(filepath.Join(dir, filepath.FromSlash(name)))
	}
	names := slices.Sorted(maps.Keys(files))
	all := slices.Concat(names, remove)
	old := map[string][]byte{} // nil: there was none
	for _, name := range all {
		b, err := config.ReadFile(at(name))
		switch {
		case err == nil && b == nil:
			b = []byte{}
		case errors.Is(err, fs.ErrNotExist):
			b = nil
		case err != nil:
			return i18n.Errorf("%s cannot be read: %w", name, winpath.Err(err))
		}
		old[name] = b
	}
	drop := func(name string) error {
		err := winpath.Remove(at(name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var done []string
	var err error
	for _, name := range all {
		if data, ok := files[name]; ok {
			err = writeFile(at(name), data)
		} else {
			err = drop(name)
		}
		if err != nil {
			err = i18n.Errorf("%s cannot be replaced: %w", name, winpath.Err(err))
			break
		}
		done = append(done, name) // one that failed is as it was
	}
	if err == nil {
		return nil
	}
	for _, name := range slices.Backward(done) {
		var berr error
		if b := old[name]; b != nil {
			berr = writeFile(at(name), b)
		} else {
			berr = drop(name)
		}
		if berr != nil {
			err = errors.Join(err, i18n.Errorf("%s could not be put back: %w", name, winpath.Err(berr)))
		}
	}
	return err
}

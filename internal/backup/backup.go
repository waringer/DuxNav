// Package backup writes the configuration of DuxNav to a ZIP file (Build)
// and puts it back from one (Read, Apply).
//
// The file holds the configuration files as they are on disk, the own themes
// (theme.json and the SVG files) and backup.json (Manifest), which tells that
// it is a backup and by what it was made.
package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// ManifestFile is the name of the manifest in a backup.
const ManifestFile = "backup.json"

// Format is the version of the format of a backup.
const Format = 1

// Prefix and Ext make up the name of a backup: Prefix, the time as
// YYYYMMDD-hhmmss, a counter from -2 if the name is taken, and Ext.
const (
	Prefix = "duxnav-backup-"
	Ext    = ".zip" //i18n:skip a file name extension

	nameTime = "20060102-150405"
)

// maxTries bounds the counter of names taken in the same second.
const maxTries = 100

// Manifest describes a backup. It names neither the computer nor the user.
type Manifest struct {
	Format   int       `json:"format"`
	Version  string    `json:"version"`  // of DuxNav
	Platform string    `json:"platform"` // version.Target
	Created  time.Time `json:"created"`
	// Absent are the configuration files that did not exist, in a backup
	// made before a restore only (Source.NoteAbsent): restoring it removes
	// them again.
	Absent []string `json:"absent,omitempty"`
}

// BeforeRestore marks the name of the backup made before a restore.
const BeforeRestore = "-before-restore"

// Source is what goes into a backup.
type Source struct {
	Dir    string   // the configuration folder
	Files  []string // names of files in Dir; those that are missing are left out
	Themes string   // name of the folder of the own themes in Dir
	Langs  string   // name of the folder of the own translations in Dir
	// Extra are files by name that are not taken from the disk.
	Extra map[string][]byte
	// NoteAbsent lists the missing Files in the manifest.
	NoteAbsent bool
}

// Name returns the name of the backup made at now, with mark ("" or
// BeforeRestore), n > 1 adding a counter.
func Name(now time.Time, mark string, n int) string {
	name := Prefix + now.Format(nameTime) + mark
	if n > 1 {
		name += fmt.Sprintf("-%d", n)
	}
	return name + Ext
}

// Build returns the ZIP file of src. A file that is there but cannot be read
// is an error: a backup is complete or not made at all.
func Build(src Source, m Manifest) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, data []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: m.Created})
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	for _, name := range src.Files {
		data, err := readFile(filepath.Join(src.Dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			if src.NoteAbsent {
				m.Absent = append(m.Absent, name)
			}
			continue
		}
		if err != nil {
			return nil, i18n.Errorf("%s cannot be read: %w", name, err)
		}
		if err := add(name, data); err != nil {
			return nil, err
		}
	}
	for name, data := range src.Extra {
		if err := add(name, data); err != nil {
			return nil, err
		}
	}
	themes, err := themeFiles(src.Dir, src.Themes)
	if err != nil {
		return nil, err
	}
	langs, err := langFiles(src.Dir, src.Langs)
	if err != nil {
		return nil, err
	}
	for _, name := range append(themes, langs...) {
		data, err := readFile(filepath.Join(src.Dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, i18n.Errorf("%s cannot be read: %w", name, err)
		}
		if err := add(name, data); err != nil {
			return nil, err
		}
	}
	m.Format = Format
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := add(ManifestFile, append(data, '\n')); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// themeFiles lists what belongs to the own themes in the folder themes of
// dir, relative to dir with /: <theme>/theme.json and the SVG files in the
// folder of a theme, also in subfolders. Links are not followed.
func themeFiles(dir, themes string) ([]string, error) {
	if themes == "" {
		return nil, nil
	}
	root := filepath.Join(dir, themes)
	if fi, err := winpath.Lstat(root); errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir() {
		return nil, nil
	}
	var names []string
	var walk func(rel string, depth int) error
	walk = func(rel string, depth int) error {
		es, err := winpath.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		for _, e := range es {
			name := path.Join(rel, e.Name())
			switch {
			case e.IsDir():
				if err := walk(name, depth+1); err != nil {
					return err
				}
			case !e.Type().IsRegular():
			case depth == 1 && strings.EqualFold(e.Name(), "theme.json"),
				depth >= 1 && strings.EqualFold(path.Ext(name), ".svg"):
				names = append(names, themes+"/"+name)
			}
		}
		return nil
	}
	if err := walk("", 0); err != nil {
		return nil, i18n.Errorf("%s cannot be read: %w", themes, err)
	}
	return names, nil
}

// langExt is the extension of a file with translations.
const langExt = ".po"

// langFiles lists the own translations in the folder langs of dir, relative
// to dir with /: <language>.po. Links are not followed.
func langFiles(dir, langs string) ([]string, error) {
	if langs == "" {
		return nil, nil
	}
	root := filepath.Join(dir, langs)
	if fi, err := winpath.Lstat(root); errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir() {
		return nil, nil
	}
	es, err := winpath.ReadDir(root)
	if err != nil {
		return nil, i18n.Errorf("%s cannot be read: %w", langs, err)
	}
	var names []string
	for _, e := range es {
		if e.Type().IsRegular() && strings.EqualFold(path.Ext(e.Name()), langExt) {
			names = append(names, langs+"/"+e.Name())
		}
	}
	return names, nil
}

// readFile reads a file of the configuration, named exactly by path.
func readFile(path string) ([]byte, error) {
	data, err := config.ReadFile(winpath.Long(path))
	return data, winpath.Err(err)
}

// SaveIn writes data to a new file in the folder dir, named by now and
// mark (Name), and returns its path. dir is created if it is missing.
func SaveIn(dir string, now time.Time, mark string, data []byte) (string, error) {
	if err := winpath.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for n := 1; n <= maxTries; n++ {
		path := filepath.Join(dir, Name(now, mark, n))
		err := SaveAs(path, data)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return path, nil
	}
	return "", i18n.Errorf("%s: %d backups in the same second already", dir, maxTries)
}

// writeTo writes data to f; replaced in tests.
var writeTo = func(f io.Writer, data []byte) error {
	_, err := f.Write(data)
	return err
}

// SaveAs writes data to the new file path. A file that is there is never
// replaced (fs.ErrExist); one that could not be written whole is removed.
func SaveAs(path string, data []byte) error {
	f, err := winpath.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	werr := writeTo(f, data)
	if werr == nil {
		werr = f.Sync()
	}
	if err := errors.Join(werr, f.Close()); err != nil {
		winpath.Remove(path)
		return err
	}
	return nil
}

package backup

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Entry is a backup in a folder, as its name says (Name).
type Entry struct {
	Path string
	// Made is the wall clock of the name, in UTC: the name has no time zone.
	Made time.Time
	Mark string // "" or BeforeRestore
	N    int    // the counter, 1 without one
	Size int64
}

// ParseName takes apart a name made by Name; ok is false for any other. made
// is the wall clock of the name, in UTC.
func ParseName(name string) (made time.Time, mark string, n int, ok bool) {
	fail := func() (time.Time, string, int, bool) { return time.Time{}, "", 0, false }
	s, isBackup := strings.CutPrefix(name, Prefix)
	s, isZip := strings.CutSuffix(s, Ext)
	if !isBackup || !isZip || len(s) < len(nameTime) {
		return fail()
	}
	made, err := time.Parse(nameTime, s[:len(nameTime)])
	if err != nil {
		return fail()
	}
	s, marked := strings.CutPrefix(s[len(nameTime):], BeforeRestore)
	if marked {
		mark = BeforeRestore
	}
	if s == "" {
		return made, mark, 1, true
	}
	count, counted := strings.CutPrefix(s, "-")
	n, err = strconv.Atoi(count)
	if !counted || err != nil || n < 2 || strconv.Itoa(n) != count {
		return fail()
	}
	return made, mark, n, true
}

// List returns the backups in the folder dir that are named by Name, the
// newest first; they are not opened. A folder that is not there has none.
func List(dir string) ([]Entry, error) {
	des, err := winpath.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		// Windows says so of a file, too.
		if fi, err := winpath.Stat(dir); err == nil && !fi.IsDir() {
			return nil, i18n.Errorf("it is not a folder")
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Entry
	for _, de := range des {
		made, mark, n, ok := ParseName(de.Name())
		if !ok || !de.Type().IsRegular() {
			continue
		}
		fi, err := de.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed meanwhile
		}
		if err != nil {
			return nil, err
		}
		list = append(list, Entry{Path: filepath.Join(dir, de.Name()), Made: made, Mark: mark, N: n, Size: fi.Size()})
	}
	slices.SortFunc(list, func(a, b Entry) int {
		return cmp.Or(b.Made.Compare(a.Made), cmp.Compare(b.N, a.N), cmp.Compare(a.Path, b.Path))
	})
	return list, nil
}

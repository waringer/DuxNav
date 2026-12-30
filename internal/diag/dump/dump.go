// Package dump writes a goroutine dump of the running program to a file.
package dump

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Prefix and Ext make up the name of a dump: Prefix, the time as
// YYYYMMDD-hhmmss, a counter from -2 if the name is taken, and Ext.
const (
	Prefix = "goroutines-"
	Ext    = ".txt"
)

// maxTries bounds the counter of names taken in the same second.
const maxTries = 100

// Name returns the name of the dump written at now, n > 1 adding a counter.
func Name(now time.Time, n int) string {
	name := Prefix + now.Format("20060102-150405")
	if n > 1 {
		name += fmt.Sprintf("-%d", n)
	}
	return name + Ext
}

// WriteGoroutines writes the stacks of all goroutines (the profile
// "goroutine" with debug=2) to a new file in dir, below the line header,
// and returns its path. It never overwrites a file: if the name for now is
// taken, a counter is added.
func WriteGoroutines(dir string, now time.Time, header string) (string, error) {
	for n := 1; n <= maxTries; n++ {
		path := filepath.Join(dir, Name(now, n))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := write(f, header); err != nil {
			f.Close()
			os.Remove(path)
			return "", err
		}
		if err := f.Close(); err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", i18n.Errorf("%s: %d dumps in the same second already", dir, maxTries)
}

func write(f *os.File, header string) error {
	if header != "" {
		if _, err := fmt.Fprintf(f, "%s\n\n", header); err != nil {
			return err
		}
	}
	return pprof.Lookup("goroutine").WriteTo(f, 2)
}

// Newest returns the path of the newest dump in dir by the time and the
// counter in its name, "" if there is none.
func Newest(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var best string
	var bestAt time.Time
	bestN := 0
	for _, e := range entries {
		at, n, ok := parseName(e.Name())
		if !ok || e.IsDir() {
			continue
		}
		if best == "" || at.After(bestAt) || at.Equal(bestAt) && n > bestN {
			best, bestAt, bestN = e.Name(), at, n
		}
	}
	if best == "" {
		return "", nil
	}
	return filepath.Join(dir, best), nil
}

// parseName returns the time and the counter (1 without one) of the dump
// named name; ok is false if name is not one of Name.
func parseName(name string) (at time.Time, n int, ok bool) {
	rest, found := strings.CutPrefix(name, Prefix)
	if !found {
		return time.Time{}, 0, false
	}
	if rest, found = strings.CutSuffix(rest, Ext); !found {
		return time.Time{}, 0, false
	}
	const layout = "20060102-150405"
	if len(rest) < len(layout) {
		return time.Time{}, 0, false
	}
	at, err := time.Parse(layout, rest[:len(layout)])
	if err != nil {
		return time.Time{}, 0, false
	}
	n = 1
	if c := rest[len(layout):]; c != "" {
		v, err := strconv.Atoi(strings.TrimPrefix(c, "-"))
		if !strings.HasPrefix(c, "-") || err != nil || v < 2 {
			return time.Time{}, 0, false
		}
		n = v
	}
	return at, n, true
}

package stage

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// openPrefix starts the name of a folder in the temp folder with the copy of
// a file that the user cannot read themself, made to open it (OpenCopy). The
// process ID, "-" and a random part follow; up to F18f it was the ID alone,
// and the folder held all copies of the process.
const openPrefix = "DuxNav-open-"

// zoneStream is the stream that marks a file as downloaded.
const zoneStream = ":Zone.Identifier"

// copyBlock is how much OpenCopy copies between two looks at its context.
const copyBlock = 1 << 20

// ErrNoSpace: the temp folder has not enough space for the copy.
var ErrNoSpace = i18n.Errorf("not enough free space in the temp folder")

// randomName is the random part of the name of a folder (replaced in tests).
var randomName = rand.Text

// copies are the folders of the copies of this process, guarded by copiesMu.
var (
	copiesMu sync.Mutex
	copies   []string
)

// diskFree is platform.DiskFree (replaced in tests).
var diskFree = platform.DiskFree

// Source is a file to copy with OpenCopy.
type Source struct {
	Name    string
	Data    io.Reader
	Size    int64 // Data must have as many bytes
	ModTime time.Time
	Zone    []byte // its mark as downloaded (Windows), nil: none
}

// newCopyDir creates the folder of a copy. Only the user, the system and
// administrators have access to it, whatever the temp folder passes on. A
// folder that exists already is an error: another user may have made it.
func newCopyDir() (string, error) {
	dir := filepath.Join(tempDir(), openPrefix+strconv.Itoa(os.Getpid())+"-"+randomName())
	copiesMu.Lock()
	defer copiesMu.Unlock()
	if err := mkdirPrivate(dir); err != nil {
		return "", err
	}
	copies = append(copies, dir)
	return dir, nil
}

// OpenCopy copies src to a read-only file of the same name in a new folder
// of its own, which other users cannot read, and returns its path. It reports the bytes copied to progress. On an error,
// also that of ctx, nothing stays behind. The copies stay until RemoveCopies
// or, after a crash, Sweep.
func OpenCopy(ctx context.Context, src Source, progress func(done int64)) (path string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if free, _, err := diskFree(tempDir()); err == nil && src.Size > 0 && uint64(src.Size) > free {
		return "", ErrNoSpace
	}
	dir, err := newCopyDir()
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			removeCopyDirs(dir)
			path = ""
		}
	}()
	path = filepath.Join(dir, src.Name)
	if err := writeCopy(ctx, path, src, progress); err != nil {
		return "", err
	}
	if len(src.Zone) > 0 {
		if err := writeZone(path, src.Zone); err != nil {
			return "", err
		}
	}
	if err := winpath.Chtimes(path, src.ModTime, src.ModTime); err != nil {
		return "", err
	}
	return path, winpath.Chmod(path, 0o400) // last: nothing can be written after it
}

func writeCopy(ctx context.Context, path string, src Source, progress func(int64)) (err error) {
	f, err := winpath.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	buf := make([]byte, max(min(src.Size, copyBlock), 1))
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := src.Data.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			progress(done)
		}
		switch {
		case rerr == io.EOF && done != src.Size:
			return io.ErrUnexpectedEOF
		case rerr == io.EOF:
			return nil
		case rerr != nil:
			return rerr
		}
	}
}

func writeZone(path string, zone []byte) error {
	f, err := winpath.OpenFile(path+zoneStream, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(zone)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// RemoveCopies removes all copies of this process (on exit). Those that
// another program keeps open stay for the Sweep of a later start.
func RemoveCopies() error {
	copiesMu.Lock()
	dirs := slices.Clone(copies)
	copiesMu.Unlock()
	return removeCopyDirs(dirs...)
}

// removeCopyDirs removes dirs. What cannot be removed stays in copies, for
// the next RemoveCopies.
func removeCopyDirs(dirs ...string) error {
	var errs []error
	for _, dir := range dirs {
		if err := winpath.RemoveAll(dir); err != nil {
			errs = append(errs, err)
			continue
		}
		copiesMu.Lock()
		copies = slices.DeleteFunc(copies, func(d string) bool { return d == dir })
		copiesMu.Unlock()
	}
	return errors.Join(errs...)
}

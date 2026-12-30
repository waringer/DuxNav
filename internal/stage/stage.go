// Package stage keeps dropped files that their source deletes as soon as
// the drop returns. Archivers such as 7-Zip extract into the temp folder,
// offer those paths and remove them when DoDragDrop ends; DuxNav copies
// later, in a job. Stage therefore links the files into a folder of its own
// during the drop: the data stays until that folder is removed.
package stage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// prefix starts the name of a process's staging folder in the temp
// folder; the process ID follows.
const prefix = "DuxNav-drop-"

// tempDir is the temp folder (replaced in tests).
var tempDir = os.TempDir

// link is winpath.Link (replaced in tests).
var link = winpath.Link

var seq atomic.Int64

// rootMu guards creating and removing the process's staging folder.
var rootMu sync.Mutex

// Volatile reports whether paths are worth staging: all lie below the temp
// folder, none in a staging folder already.
func Volatile(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	t := tempDir()
	roots := []string{t, longPath(t)}
	for _, p := range paths {
		in := false
		for _, r := range roots {
			if rel, ok := below(longPath(p), r); ok {
				in = !strings.HasPrefix(strings.ToLower(rel), strings.ToLower(prefix))
				break
			}
		}
		if !in {
			return false
		}
	}
	return true
}

// below reports whether p lies below dir (not dir itself) and returns its
// path relative to dir.
func below(p, dir string) (string, bool) {
	rel, ok := winpath.CutPrefix(p, strings.TrimRight(dir, `\/`)+string(filepath.Separator))
	return rel, ok && rel != ""
}

// ErrSourceDenied: the user may not read a source of Stage. Its cause is in
// the error too. A denied write to the staging folder is not one.
var ErrSourceDenied = errors.New("source not readable")

// readErr marks the error err of reading a source.
func readErr(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w: %w", ErrSourceDenied, err)
	}
	return err
}

// Marks are the stamps of a source and of everything in it, read just before
// each entry was staged, by the path relative to the source ("" is the source
// itself). They tell later whether an original is still what was staged. A
// zero stamp could not be read.
type Marks map[string]platform.FileStamp

// Stage puts paths into a new staging folder dir and returns their staged
// paths and the marks of the originals, in the same order; the staged paths
// have the same names. Files are hard links (copied where that fails), folders
// are created anew with the times and attributes of the originals, links are recreated. On an
// error (ErrSourceDenied if a source may not be read) nothing stays behind.
func Stage(paths []string) (staged []string, marks []Marks, dir string, err error) {
	root := filepath.Join(tempDir(), prefix+strconv.Itoa(os.Getpid()))
	dir = filepath.Join(root, strconv.FormatInt(seq.Add(1), 10))
	rootMu.Lock()
	err = winpath.MkdirAll(dir, 0o755)
	rootMu.Unlock()
	if err != nil {
		return nil, nil, "", err
	}
	defer func() {
		if err != nil {
			Remove(dir)
			staged, marks, dir = nil, nil, ""
		}
	}()
	for i, p := range paths {
		// One folder per source: sources from different folders may share
		// a name.
		sub := filepath.Join(dir, strconv.Itoa(i))
		if err := winpath.Mkdir(sub, 0o755); err != nil {
			return nil, nil, dir, err
		}
		to := filepath.Join(sub, filepath.Base(p))
		m := Marks{}
		if err := put(p, to, "", m); err != nil {
			return nil, nil, dir, i18n.Errorf("stage %s: %w", p, err)
		}
		staged, marks = append(staged, to), append(marks, m)
	}
	return staged, marks, dir, nil
}

// put stages the entry from at to and notes its stamp in marks as rel.
func put(from, to, rel string, marks Marks) error {
	fi, err := winpath.Lstat(from)
	if err != nil {
		return readErr(err)
	}
	// Before its content is linked, read or listed: a change after this makes
	// the original differ from its mark.
	marks[rel], _ = platform.Stamp(from)
	switch {
	case fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		target, err := winpath.Readlink(from)
		if err != nil {
			return readErr(err)
		}
		ti, err := winpath.Stat(from) // fails if the target is gone
		return local.FS{}.Symlink(target, to, err == nil && ti.IsDir())
	case fi.IsDir():
		// Owner rwx is forced on purpose: the folder must be writable to be
		// filled and later removed, so a read-only original (0o555) would
		// break both. Folder permissions are not part of the staged copy,
		// the attributes of Windows are (folderMeta).
		if err := winpath.Mkdir(to, fi.Mode().Perm()|0o700); err != nil {
			return err
		}
		ents, err := winpath.ReadDir(from)
		if err != nil {
			return readErr(err)
		}
		for _, e := range ents {
			if err := put(filepath.Join(from, e.Name()), filepath.Join(to, e.Name()), filepath.Join(rel, e.Name()), marks); err != nil {
				return err
			}
		}
		return folderMeta(from, to, fi)
	default:
		if link(from, to) == nil {
			return nil
		}
		return copyFile(from, to)
	}
}

// copyFile copies the file from to the new file to where a hard link fails, as
// a job copies: with its attributes and other streams (the mark as downloaded).
func copyFile(from, to string) error {
	err := winpath.Err(local.FS{}.CopyFile(context.Background(), from, to, false, nil))
	if errors.Is(err, fs.ErrPermission) { // which side is denied?
		src, rerr := winpath.Open(from)
		if rerr != nil {
			return readErr(rerr)
		}
		src.Close()
	}
	return err
}

// Remove removes the staging folder dir from Stage, and the process's
// staging folder with it once empty.
func Remove(dir string) error {
	if dir == "" {
		return nil
	}
	err := winpath.RemoveAll(dir)
	rootMu.Lock()
	winpath.Remove(filepath.Dir(dir)) // fails while other drops are staged
	rootMu.Unlock()
	return err
}

// copyOwner returns the process ID in the name of a folder from OpenCopy, of
// which rest is what follows openPrefix. false: the name is not ours.
func copyOwner(rest string) (string, bool) {
	id, random, ok := strings.Cut(rest, "-")
	if !ok {
		return id, true // up to F18f
	}
	notOurs := func(r rune) bool { return (r < 'A' || r > 'Z') && (r < '2' || r > '7') } // base32
	return id, random != "" && !strings.ContainsFunc(random, notOurs)
}

// Sweep removes the staging folders and the copies (OpenCopy) of processes
// that no longer run, left behind by a crash or kept open by a program.
func Sweep() error {
	t := tempDir()
	ents, err := winpath.ReadDir(t)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range ents {
		n := e.Name()
		id, ok := strings.CutPrefix(n, prefix)
		if !ok {
			if id, ok = strings.CutPrefix(n, openPrefix); ok {
				id, ok = copyOwner(id)
			}
		}
		if !ok || !e.IsDir() {
			continue
		}
		// A process ID as Windows has them; other names (negative, too large,
		// 0) are not ours and stay.
		pid, err := strconv.ParseUint(id, 10, 32)
		if err != nil || pid == 0 || pid == uint64(os.Getpid()) || running(uint32(pid)) {
			continue
		}
		if err := winpath.RemoveAll(filepath.Join(t, n)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

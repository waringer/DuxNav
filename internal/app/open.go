package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// openPatience limits the steps before something is handed to the system
// (where a shortcut or a link leads): after it nothing is opened any more.
// The call of the system itself cannot be taken back (a variable for tests).
var openPatience = 10 * time.Second

// ErrNotResponding: the steps before opening took longer than openPatience.
//
//lint:ignore ST1005 Windows is a name
var ErrNotResponding = errors.New("Windows is not responding")

// openCall is something the system was asked to open, not answered yet.
type openCall struct {
	path  string
	start time.Time
}

// BeginOpen notes that the system is asked to open path (Unopened) until
// end is called. With once it does nothing and returns false while path is
// being opened already: the system opens everything it was asked to once it
// responds again. It may be called from any goroutine, end too.
func (l *Lister) BeginOpen(path string, once bool) (end func(), ok bool) {
	c := &openCall{path: path, start: time.Now()}
	l.mu.Lock()
	if once && slices.ContainsFunc(l.calls, func(c *openCall) bool { return SamePath(c.path, path) }) {
		l.mu.Unlock()
		return nil, false
	}
	l.calls = append(l.calls, c)
	l.mu.Unlock()
	l.invalidate()
	return func() {
		l.mu.Lock()
		if i := slices.Index(l.calls, c); i >= 0 {
			l.calls = slices.Delete(l.calls, i, i+1)
		}
		l.mu.Unlock()
		l.invalidate()
	}, true
}

// Unopened is what the system was asked to open longest ago and since when,
// false if it answered everything.
func (l *Lister) Unopened() (path string, start time.Time, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) == 0 {
		return "", time.Time{}, false
	}
	return l.calls[0].path, l.calls[0].start, true
}

// patiently returns the results of f, or ErrNotResponding if it takes longer
// than openPatience; what f returns later is dropped.
func patiently(f func() (string, error)) (string, error) {
	type result struct {
		s   string
		err error
	}
	c := make(chan result, 1)
	go func() {
		s, err := f()
		c <- result{s, err}
	}()
	t := time.NewTimer(openPatience)
	defer t.Stop()
	select {
	case r := <-c:
		return r.s, r.err
	case <-t.C:
		return "", ErrNotResponding
	}
}

// Activate opens row pos: folders are entered, files opened with their
// associated application. A file that is being opened already is not opened
// again.
func (l *Lister) Activate(pos int) {
	if pos < 0 || pos >= len(l.view) {
		return
	}
	e := *l.Entry(pos)
	if IsVirtual(l.Path) && !IsSearch(l.Path) {
		return // items of the recycle bin are neither entered nor opened
	}
	full := l.Join(e.Name)
	if e.IsDir() {
		l.Navigate(full)
		return
	}
	end, ok := l.BeginOpen(full, true)
	if !ok {
		return
	}
	gen := l.gen
	go func() {
		defer end()
		dir, err := beforeOpen(full, e.Attr&vfs.AttrLink != 0)
		if err == nil && dir == "" {
			err = openFile(full)
		}
		l.mu.Lock()
		switch {
		case err != nil:
			l.inbox.message = fmt.Sprintf("Cannot open %s: %v", e.Name, err)
		case dir != "" && l.inbox.gen == gen:
			l.inbox.follow = dir
		}
		l.mu.Unlock()
	}()
}

// beforeOpen returns the folder to enter instead of opening the file full,
// "" if there is none; link: it is a symbolic link or junction.
func beforeOpen(full string, link bool) (dir string, err error) {
	lnk := isShortcut(full)
	if !lnk && !link {
		return "", nil
	}
	return patiently(func() (string, error) {
		// A shortcut to a folder is followed in the lister, like Explorer
		// does; everything else (and broken shortcuts) goes to the shell.
		if lnk {
			if dir, err := linkedDir(full); dir != "" || err != nil {
				return dir, err
			}
		}
		// A link whose target is gone is reported here: the shell would
		// open a broken folder link in the system's file manager.
		if link {
			return "", linkTargetMissing(full)
		}
		return "", nil
	})
}

// isShortcut reports whether path is named like a shortcut.
func isShortcut(path string) bool { return strings.EqualFold(filepath.Ext(path), ".lnk") }

// openFile opens a file with its associated application (a variable for
// tests).
var openFile = platform.Open

// SetFileOpener replaces how Activate and OpenPath open files with their
// application: tests of other packages must never start real ones.
func SetFileOpener(open func(path string) error) { openFile = open }

// OpenURL opens url in the browser, the way files are opened (also
// replaced by SetFileOpener). It may block.
func OpenURL(url string) error { return openFile(url) }

// linkTargetMissing returns an error if the target of the symbolic link or
// junction p does not exist (or cannot be reached), naming the target.
func linkTargetMissing(p string) error {
	_, err := winpath.Stat(p)
	if err == nil {
		return nil
	}
	t, rerr := winpath.Readlink(p)
	switch {
	case rerr != nil:
		return fmt.Errorf("the link target cannot be reached: %w", err)
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("the link target %s does not exist", t)
	}
	return fmt.Errorf("the link target %s cannot be reached: %w", t, err)
}

// linkTargetOf is platform.LinkTarget (a variable for tests: a shortcut to a
// name like "foo." cannot be created).
var linkTargetOf = platform.LinkTarget

// linkedDir returns the folder a shortcut (.lnk) points to, or "" if the
// shortcut is one for openFile: to a file, a shell object or something gone.
// An error means that the target is gone and that the shell would open
// another entry instead. It may block.
var linkedDir = func(lnk string) (string, error) {
	t, err := linkTargetOf(lnk)
	if err != nil || t == "" {
		return "", nil
	}
	fi, err := winpath.Stat(t)
	if err == nil && fi.IsDir() {
		return t, nil
	}
	switch {
	case err == nil || !winpath.Inexact(t):
		return "", nil
	case errors.Is(err, fs.ErrNotExist) && !platform.IsNetworkError(err):
		return "", fmt.Errorf("the shortcut target %s does not exist", t)
	}
	return "", fmt.Errorf("the shortcut target cannot be reached: %w", err)
}

// IsProgram reports whether path is a program by its extension (.exe,
// .com, .bat, .cmd).
func IsProgram(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com", ".bat", ".cmd":
		return true
	}
	return false
}

// LinkedTo is what a shortcut points to: a folder (Dir), a program
// (Program) or neither.
type LinkedTo struct {
	Dir     string
	Program *platform.Link // Target is the program
}

// ResolveLink tells what the shortcut lnk points to: an existing folder or
// an existing program file (IsProgram). It may block.
func ResolveLink(lnk string) LinkedTo {
	l, err := platform.ReadLink(lnk)
	if err != nil || l.Target == "" {
		return LinkedTo{}
	}
	fi, err := winpath.Stat(l.Target)
	if err != nil {
		return LinkedTo{}
	}
	switch {
	case fi.IsDir():
		return LinkedTo{Dir: l.Target}
	case IsProgram(l.Target):
		return LinkedTo{Program: &l}
	}
	return LinkedTo{}
}

// OpenPath returns the folder to show for path: path itself if it is a
// folder, the folder a shortcut to a folder points to. Otherwise, with
// open, it opens the file with its associated application and returns "";
// without open it returns "" for a file. It may block; finding out what path
// is takes openPatience at most.
func OpenPath(path string, open bool) (string, error) {
	dir, err := patiently(func() (string, error) {
		fi, err := winpath.Stat(path)
		if err != nil {
			if _, lerr := winpath.Lstat(path); lerr == nil { // a link whose target is gone
				return "", linkTargetMissing(path)
			}
			return "", err
		}
		if fi.IsDir() {
			return path, nil
		}
		if isShortcut(path) {
			return linkedDir(path)
		}
		return "", nil
	})
	if err != nil || dir != "" || !open {
		return dir, err
	}
	return "", openFile(path)
}

package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// openPatience limits the steps before something is handed to the system
// (where a shortcut or a link leads): after it nothing is opened any more.
// The call of the system itself cannot be taken back (a variable for tests).
var openPatience = 10 * time.Second

// ErrNotResponding: the steps before opening took longer than openPatience.
var ErrNotResponding = i18n.Errorf("Windows is not responding")

// openCall is something the system was asked to open, not answered yet.
type openCall struct {
	path  string
	start time.Time

	copying     bool // DuxNav copies it first: done bytes of total
	done, total int64
}

// BeginOpen notes that the system is asked to open path (Unopened) until
// end is called. With once it does nothing and returns false while path is
// being opened already: the system opens everything it was asked to once it
// responds again. It may be called from any goroutine, end too.
func (l *Lister) BeginOpen(path string, once bool) (end func(), ok bool) {
	return l.beginCall(&openCall{path: path, start: time.Now()}, once)
}

func (l *Lister) beginCall(c *openCall, once bool) (end func(), ok bool) {
	l.mu.Lock()
	if once && slices.ContainsFunc(l.calls, func(o *openCall) bool { return SamePath(o.path, c.path) }) {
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

// Copying is how far the copy of what Unopened returns is, false if the
// system was asked to open it already.
func (l *Lister) Copying() (done, total int64, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) == 0 || !l.calls[0].copying {
		return 0, 0, false
	}
	return l.calls[0].done, l.calls[0].total, true
}

// opening reports whether path is being opened.
func (l *Lister) opening(path string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.ContainsFunc(l.calls, func(c *openCall) bool { return SamePath(c.path, path) })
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
	if l.AsAdmin() && l.OpenAdminFile != nil {
		if !l.opening(full) {
			l.OpenAdminFile(AdminFile{Path: full, Entry: e, FS: l.grant.fs, ctx: l.grant.ctx})
		}
		return
	}
	end, ok := l.BeginOpen(full, true)
	if !ok {
		return
	}
	gen := l.gen
	go func() {
		defer end()
		l.open(e.Name, full, e.Attr&vfs.AttrLink != 0, gen)
	}()
}

// open opens the file full, called name, or enters the folder it leads to
// if the lister still shows load gen. It may block.
func (l *Lister) open(name, full string, link bool, gen uint64) {
	dir, err := beforeOpen(full, link)
	if err == nil && dir == "" {
		err = openFile(full)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case err != nil:
		l.inbox.message = cannotOpen(name, err)
	case dir != "" && l.inbox.gen == gen:
		l.inbox.follow = dir
	}
}

func cannotOpen(name string, err error) error { return i18n.Errorf("Cannot open %s: %v", name, err) }

// AdminFile is a file of a folder shown as admin.
type AdminFile struct {
	Path  string
	Entry vfs.Entry
	FS    vfs.Provider    // reads it with administrator rights
	ctx   context.Context // of the grant of the folder
}

// Left reports whether the tab has left the folder opened as admin; not if
// only the rights have ended (ErrAdminEnded).
func (f AdminFile) Left() bool { return errors.Is(context.Cause(f.ctx), context.Canceled) }

// maxShortcut is the largest shortcut OpenShortcut reads.
const maxShortcut = 1 << 20

// Reading and starting what a shortcut points to (variables for tests).
var (
	readLinkData = platform.ReadLinkData
	startLinked  = platform.RunParams
)

// SetLinkStarter replaces how OpenShortcut starts programs and opens files,
// as SetFileOpener does for the other ways.
func SetLinkStarter(start func(file, params, dir string, admin bool, owner uintptr) error) {
	startLinked = start
}

// OpenShortcut follows the shortcut f like Activate, without a copy on the
// disk: a folder is shown in the tab, anything else starts with the rights
// of the user. If the shortcut wants administrator rights, ask is called
// instead, in the background: link is what it starts, with a working folder,
// and start does that, whatever the shortcut says by then (owner is the window
// the UAC prompt belongs to). When the tab leaves the folder opened as admin
// before, nothing is asked, started or reported.
func (l *Lister) OpenShortcut(f AdminFile, owner uintptr, ask func(link platform.Link, start func())) {
	end, ok := l.BeginOpen(f.Path, true)
	if !ok {
		return
	}
	gen := l.gen
	go func() {
		defer end()
		dir, link, err := resolveShortcut(f)
		if f.ctx.Err() != nil {
			dir, err = "", context.Cause(f.ctx)
		}
		if err == nil && dir == "" {
			if link.Dir == "" {
				link.Dir = platform.StartDir(link.Target)
			}
			if link.Admin {
				ask(link, func() { l.startShortcut(f, link, owner) })
				return
			}
			err = startLinked(link.Target, link.Args, link.Dir, false, owner)
		}
		if err != nil {
			l.shortcutFailed(f, err)
			return
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if dir != "" && l.inbox.gen == gen {
			l.inbox.follow = dir
		}
	}()
}

// startShortcut starts link, read from the shortcut f, as administrator, in
// the background; not after the tab left the folder.
func (l *Lister) startShortcut(f AdminFile, link platform.Link, owner uintptr) {
	if f.Left() {
		return
	}
	end, ok := l.BeginOpen(f.Path, true)
	if !ok {
		return
	}
	go func() {
		defer end()
		if err := startLinked(link.Target, link.Args, link.Dir, true, owner); err != nil {
			l.shortcutFailed(f, err)
		}
	}()
}

// shortcutFailed reports why the shortcut f was not followed, unless the user
// gave it up.
func (l *Lister) shortcutFailed(f AdminFile, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, platform.ErrDeclined) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.inbox.message = cannotOpen(f.Entry.Name, err)
}

// resolveShortcut reads the shortcut f and returns the folder it points to,
// or "" and what to start.
func resolveShortcut(f AdminFile) (dir string, link platform.Link, err error) {
	src, ok := f.FS.(vfs.RangeReader)
	zones, ok2 := f.FS.(vfs.ZoneReader)
	if !ok || !ok2 {
		return "", link, vfs.ErrUnsupported
	}
	var found platform.Link // not read after ErrNotResponding
	dir, err = patiently(func() (string, error) {
		r, err := vfs.OpenRange(src, f.Path)
		if err != nil {
			return "", err
		}
		if r.Size() > maxShortcut {
			return "", i18n.Errorf("the file is too large for a shortcut")
		}
		b := make([]byte, r.Size())
		if _, err := r.ReadAt(b, 0); err != nil && err != io.EOF {
			return "", err
		}
		if found, err = readLinkData(b); err != nil {
			return "", err
		}
		if found.Target == "" {
			return "", i18n.Errorf("the shortcut does not point to a file or folder")
		}
		dir, err := linkedFolder(found.Target)
		if err != nil || dir != "" {
			return dir, err
		}
		// Windows warns of a downloaded shortcut, but sees only its target
		// here.
		zone, err := zones.ReadZone(f.Path)
		if err == nil && len(zone.Data) > 0 {
			err = i18n.Errorf("the shortcut was downloaded from the internet; it is not followed from a folder opened as admin")
		}
		return "", err
	})
	if err != nil {
		return "", platform.Link{}, err
	}
	return dir, found, nil
}

// OpenCopy opens a copy of f like Activate opens a file.
// makeCopy copies it, in the background, and tells how far it is. Its ctx
// ends when the tab leaves the folder opened as admin; then nothing is opened
// or reported, as when makeCopy returns context.Canceled. Nothing happens
// while f is being opened already.
func (l *Lister) OpenCopy(f AdminFile, makeCopy func(ctx context.Context, progress func(done int64)) (path string, err error)) {
	c := &openCall{path: f.Path, start: time.Now(), copying: true, total: f.Entry.Size}
	end, ok := l.beginCall(c, true)
	if !ok {
		return
	}
	gen := l.gen
	go func() {
		defer end()
		path, err := makeCopy(f.ctx, func(done int64) {
			l.mu.Lock()
			c.done = done
			l.mu.Unlock()
		})
		if f.ctx.Err() != nil {
			err = context.Cause(f.ctx)
		}
		if errors.Is(err, context.Canceled) {
			return
		}
		l.mu.Lock()
		if err != nil {
			l.inbox.message = cannotOpen(f.Entry.Name, err)
			l.mu.Unlock()
			return
		}
		c.copying, c.start = false, time.Now() // now it is up to the system
		l.mu.Unlock()
		l.open(f.Entry.Name, path, false, gen)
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
		return i18n.Errorf("the link target cannot be reached: %w", err)
	case errors.Is(err, fs.ErrNotExist):
		return i18n.Errorf("the link target %s does not exist", t)
	}
	return i18n.Errorf("the link target %s cannot be reached: %w", t, err)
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
	return linkedFolder(t)
}

// linkedFolder is linkedDir for a shortcut with the target t.
func linkedFolder(t string) (string, error) {
	fi, err := winpath.Stat(t)
	if err == nil && fi.IsDir() {
		return t, nil
	}
	switch {
	case err == nil || !winpath.Inexact(t):
		return "", nil
	case errors.Is(err, fs.ErrNotExist) && !platform.IsNetworkError(err):
		return "", i18n.Errorf("the shortcut target %s does not exist", t)
	}
	return "", i18n.Errorf("the shortcut target cannot be reached: %w", err)
}

// IsProgram reports whether path is a program by its extension (.exe,
// .com, .bat, .cmd).
func IsProgram(path string) bool { return platform.IsProgram(path) }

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

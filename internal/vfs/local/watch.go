package local

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

const (
	// WatchDebounce collects changes before they are reported.
	WatchDebounce = 100 * time.Millisecond
	// watchBuffer is the ReadDirectoryChangesW buffer (Windows only); the
	// fsnotify default of 64 KiB overflows quickly on busy local folders.
	watchBuffer = 256 << 10
	// netWatchBuffer is the largest buffer ReadDirectoryChangesW accepts
	// over SMB; larger ones fail with ERROR_INVALID_PARAMETER.
	netWatchBuffer = 64 << 10
)

var _ vfs.Watcher = FS{}

// WatchActive, if set, is told when a watch of dir is registered with the
// system (on true: changes from now on are reported) and when it ends. For
// tests, which must not change a folder before it is watched; set it
// before any watch starts.
var WatchActive func(dir string, on bool)

// Watch reports changes in dir via fsnotify (ReadDirectoryChangesW on
// Windows, inotify on Linux), debounced and deduplicated by name.
func (FS) Watch(ctx context.Context, dir string, out func(vfs.Changes)) error {
	if _, share, ok := vfs.SplitUNC(dir); ok && share == "" {
		<-ctx.Done() // share lists of a server cannot be watched
		return nil
	}
	buf := watchBuffer
	if platform.IsNetworkPath(dir) {
		buf = netWatchBuffer
	}
	err := watch(ctx, dir, buf, out)
	if errors.Is(err, errEarly) && buf > netWatchBuffer {
		// Unknown network file systems (e.g. via SUBST or links) reject
		// large buffers right away; retry with the SMB limit.
		err = watch(ctx, dir, netWatchBuffer, out)
	}
	if errors.Is(err, errEarly) {
		err = errors.Unwrap(err)
	}
	return err
}

// errEarly wraps a watch error that arrived before any event.
var errEarly = errors.New("watch failed before the first event") //i18n:skip only tells errors apart, the text is that of the error in earlyError

type earlyError struct{ err error }

func (e earlyError) Error() string        { return e.err.Error() }
func (e earlyError) Unwrap() error        { return e.err }
func (e earlyError) Is(target error) bool { return target == errEarly }

func watch(ctx context.Context, dir string, buf int, out func(vfs.Changes)) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := w.AddWith(winpath.Long(dir), fsnotify.WithBufferSize(buf)); err != nil {
		return err
	}
	if h := WatchActive; h != nil {
		h(dir, true)
		defer h(dir, false)
	}
	seen := false // any event received yet

	var (
		changes changeSet
		timer   *time.Timer
		fire    <-chan time.Time
	)
	arm := func() {
		if timer == nil {
			timer = time.NewTimer(WatchDebounce)
			fire = timer.C
		}
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	clean := filepath.Clean(winpath.Long(dir))
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			seen = true
			if filepath.Clean(ev.Name) == clean {
				changes.overflow = true // the folder itself changed (e.g. removed)
			} else {
				changes.add(filepath.Base(ev.Name))
			}
			arm()
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			if !errors.Is(err, fsnotify.ErrEventOverflow) {
				if !seen {
					return earlyError{err}
				}
				return err
			}
			changes.overflow = true
			arm()
		case <-fire:
			timer, fire = nil, nil
			out(changes.take())
		}
	}
}

// changeSet collects changes until they are reported.
type changeSet struct {
	names    map[string]struct{}
	overflow bool // some were lost
}

func (s *changeSet) add(name string) {
	if s.names == nil {
		s.names = map[string]struct{}{}
	}
	s.names[name] = struct{}{}
}

// take returns what was collected and starts anew.
func (s *changeSet) take() vfs.Changes {
	c := vfs.Changes{Overflow: s.overflow}
	if !s.overflow {
		c.Names = slices.Collect(maps.Keys(s.names))
	}
	*s = changeSet{}
	return c
}

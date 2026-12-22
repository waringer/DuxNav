package job

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Recycler is implemented by a file system that also moves entries into
// the recycle bin, as the elevated helper's does (see Config.Recycle).
type Recycler interface {
	Recycle(ctx context.Context, paths []string, done func(orig, bin string)) error
}

// recycler returns how the job moves entries into the recycle bin: the
// helper's way once it runs elevated, else Config.Recycle; nil: not
// supported.
func (j *job) recycler() func(ctx context.Context, paths []string, done func(orig, bin string)) error {
	j.mu.Lock()
	el := j.elevated
	j.mu.Unlock()
	if el == nil {
		return j.q.cfg.Recycle
	}
	// As in linker: not supported is an error of the helper.
	r, ok := el.(elevatedFS).FS.(Recycler)
	if !ok {
		return func(context.Context, []string, func(string, string)) error { return mark(errUnsupported) }
	}
	return func(ctx context.Context, paths []string, done func(orig, bin string)) error {
		return mark(r.Recycle(ctx, paths, done))
	}
}

// sysWaitShown is how long a job waits for the system before
// Info.SystemBusy is reported.
var sysWaitShown = 10 * time.Second

// alive notes that the system answers the job: it is asked something or
// reports progress.
func (j *job) alive() { j.sysSince.Store(time.Now().UnixNano()) }

// systemBusy is Info.SystemBusy.
func (j *job) systemBusy() bool {
	t := j.sysSince.Load()
	return t != 0 && time.Since(time.Unix(0, t)) >= sysWaitShown
}

func (j *job) recycle() {
	j.setState(Running)
	j.recycleList(j.spec.Sources)
}

// cannotRecycle reports whether err says that an entry cannot go to the
// recycle bin, but be deleted permanently.
func cannotRecycle(err error) bool {
	return errors.Is(err, ErrNoBin) || errors.Is(err, winpath.ErrInexact)
}

// recycleList moves srcs into the recycle bin. Those that cannot go there
// are asked about afterwards: the system has no recycle bin for them
// (ErrNoBin), or the shell would take them for another entry
// (winpath.Inexact).
func (j *job) recycleList(srcs []string) {
	var left []Error
	srcs = slices.DeleteFunc(slices.Clone(srcs), func(src string) bool {
		if !winpath.Inexact(src) {
			return false
		}
		left = append(left, Error{Path: src, Err: winpath.ErrInexact})
		return true
	})
	if len(srcs) > 0 {
		left = append(j.recycleExact(srcs), left...)
	}
	j.deleteInstead(left)
}

// deleteInstead asks about each of left, which cannot go to the recycle bin,
// and deletes permanently what the user says; with Spec.DeleteNoBin all of
// them unasked.
func (j *job) deleteInstead(left []Error) {
	left = slices.DeleteFunc(left, func(e Error) bool {
		_, ok := j.exists(e.Path)
		return !ok
	})
	var del []string
	for k, e := range left {
		if j.ctx.Err() != nil {
			return
		}
		j.mu.Lock()
		all := j.delAll || j.spec.DeleteNoBin
		j.delMore = k < len(left)-1
		j.mu.Unlock()
		if !all {
			j.setCurrent(e.Path)
			if j.ask(e.Path, e.Err, false, true, Item{Src: e.Path}) != DeletePermanently {
				j.files.Add(1)
				j.filesDone.Add(1)
				continue
			}
		}
		del = append(del, e.Path)
	}
	if len(del) > 0 && j.ctx.Err() == nil {
		j.deleteList(del)
	}
}

// recycleExact moves srcs, which the shell can address, into the recycle
// bin and returns those that cannot go there.
func (j *job) recycleExact(srcs []string) (noBin []Error) {
	n := int64(len(srcs))
	j.files.Add(n)
	for _, src := range srcs {
		j.touch(filepath.Dir(src))
	}
	if j.recycler() == nil {
		j.fail(strings.Join(srcs, ", "), errUnsupported, Item{})
		return nil
	}
	var counted atomic.Int64
	done := func(orig, bin string) {
		j.alive()
		counted.Add(1)
		j.filesDone.Add(1)
		if bin != "" {
			j.addUndo(UndoStep{Op: UndoRestore, From: orig, To: bin})
		}
	}
	defer func() {
		skipped := int64(len(noBin)) // counted by deleteInstead
		j.files.Add(-skipped)
		j.filesDone.Add(max(0, n-skipped-counted.Load()))
	}()
	call := func(srcs []string) error {
		j.alive()
		defer j.sysSince.Store(0)
		return j.recycler()(j.ctx, srcs, done) // elevated after "Retry as admin"
	}
	err := call(srcs)
	if err != nil && j.ctx.Err() == nil && !errors.Is(err, ErrDeclined) {
		// One by one what is left, for an error (and a Redo) per source.
		for _, src := range srcs {
			if j.ctx.Err() != nil {
				break
			}
			if _, ok := j.exists(src); !ok {
				continue
			}
			for {
				err := call([]string{src})
				if errors.Is(err, ErrNoBin) {
					noBin = append(noBin, Error{Path: src, Err: ErrNoBin})
					break
				}
				if err == nil || errors.Is(err, ErrDeclined) || !j.retry(src, err, Item{Src: src}) {
					break
				}
			}
		}
	}
	return noBin
}

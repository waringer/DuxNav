package job

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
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

// recycleList moves srcs into the recycle bin.
func (j *job) recycleList(srcs []string) {
	n := int64(len(srcs))
	j.files.Add(n)
	for _, src := range srcs {
		j.touch(filepath.Dir(src))
	}
	if j.recycler() == nil {
		j.fail(strings.Join(srcs, ", "), errUnsupported, Item{})
		return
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
	defer func() { j.filesDone.Add(max(0, n-counted.Load())) }()
	call := func(srcs []string) error {
		j.alive()
		defer j.sysSince.Store(0)
		return j.recycler()(j.ctx, srcs, done) // elevated after "Retry as admin"
	}
	err := call(srcs)
	if err != nil && j.ctx.Err() == nil && !errors.Is(err, ErrDeclined) {
		// One by one what is left, for an error (and a Redo) per source.
		for _, src := range srcs {
			if _, ok := j.exists(src); !ok {
				continue
			}
			for {
				err := call([]string{src})
				if err == nil || errors.Is(err, ErrDeclined) || !j.retry(src, err, Item{Src: src}) {
					break
				}
			}
		}
	}
}

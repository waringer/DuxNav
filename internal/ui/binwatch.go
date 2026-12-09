package ui

import (
	"context"
	"sync"
	"time"

	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform"
)

// Watching the recycle bin and telling the shell of own changes; tests
// replace them, so that they neither depend on nor change the real bin.
var (
	watchRecycleBin  = platform.WatchRecycleBin
	notifyBinChanged = platform.NotifyRecycleBinChanged
)

// Notifications of the recycle bin come in bursts (one per item while
// another program deletes many). The bin is read anew once they have been
// quiet for binQuiet, but at least every binMaxWait while they go on.
var (
	binQuiet   = 300 * time.Millisecond
	binMaxWait = 2 * time.Second
)

// debouncer calls f once a burst of pokes has been quiet for quiet, and at
// the latest max after its first poke. f runs on a timer goroutine.
type debouncer struct {
	quiet, max time.Duration
	f          func()

	mu    sync.Mutex
	t     *time.Timer
	first time.Time
}

func (d *debouncer) poke() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.t == nil {
		d.first = now
		d.t = time.AfterFunc(d.quiet, d.fire)
		return
	}
	d.t.Reset(max(0, min(d.quiet, d.max-now.Sub(d.first))))
}

func (d *debouncer) fire() {
	d.mu.Lock()
	d.t = nil
	d.mu.Unlock()
	d.f()
}

func (d *debouncer) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.t != nil {
		d.t.Stop()
		d.t = nil
	}
}

// watchBin follows changes of the recycle bin made by other programs until
// the returned stop is called: listers there read it anew and its icon is
// asked again (full or empty). Without a watcher the bin reads anew on F5
// and after own jobs, as before.
func (u *Window) watchBin() (stop func()) {
	if !hasRecycleBin {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &debouncer{quiet: binQuiet, max: binMaxWait, f: func() { u.post(u.binChanged) }}
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := watchRecycleBin(ctx, d.poke)
		if err != nil && ctx.Err() == nil {
			dlog.Errorf("recycle bin: cannot watch it: %v", err)
		}
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(binStopWait): // hangs in the shell
		}
		d.stop()
	}
}

// binChanged: the content of the recycle bin changed. Listers there read
// it anew (hidden tabs do when shown) and its icon is asked again. While a
// call for its items hangs they wait for that: each try would end in an
// error dialog.
func (u *Window) binChanged() {
	if !u.bin.hangs {
		u.ws.Touched([]string{app.RecycleBin})
	}
	u.bin.changes++
}

// binHangs: reading the recycle bin hangs, or no longer does (what changed
// meanwhile is read then).
func (u *Window) binHangs(hangs bool) {
	u.bin.hangs = hangs
	if !hangs {
		u.binChanged()
	}
}

// binIcon returns the icon of the recycle bin at px. Its key changes with
// each change of the bin, so the shell is asked anew; until that icon has
// loaded, the one before shows instead of none.
func (u *Window) binIcon(px int) (paint.ImageOp, bool) {
	k := icons.LocationKey(app.RecycleBin)
	k.Mod = u.bin.changes
	if op, ok := u.icons.Icon(k, px); ok {
		u.bin.shown = u.bin.changes
		return op, true
	}
	if u.bin.shown == u.bin.changes {
		return paint.ImageOp{}, false
	}
	k.Mod = u.bin.shown
	return u.icons.Icon(k, px)
}

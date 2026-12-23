package ui

import (
	"context"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/update"
)

// stageCloseWait is how long closing the window waits for the stage folder:
// a download that stops and a stage that still has to go.
const stageCloseWait = 2 * time.Second

// updateStage lets one goroutine at a time at the folder of the stage and
// knows whose stage lies in it, so that dropping one never takes that of a
// later download, and a dropped one never stays.
type updateStage struct {
	mu    sync.Mutex      // held while the folder is read or written; never by the UI goroutine
	owner *updateDownload // whose stage lies there; nil: one found at the start, or none

	running sync.WaitGroup // goroutines that use the folder; added to on the UI goroutine
}

// start runs f with the folder on its own goroutine, once no other uses it.
func (s *updateStage) start(f func(dir string, err error)) {
	s.running.Add(1)
	go func() {
		defer s.running.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		f(updateStageDir())
	}()
}

// load runs load, which loads the stage of d into dir, and drops the stage
// if d or the download before was dropped. s.mu is held.
func (s *updateStage) load(d *updateDownload, dir string, load func() (update.Stage, error)) (update.Stage, error) {
	// load may fail before it replaces what is there.
	if s.owner != nil && s.owner.dropped.Load() {
		s.remove(dir)
	}
	st, err := load()
	if err == nil {
		s.owner = d
		if d.dropped.Load() { // too late for load to notice
			s.remove(dir)
			err = context.Canceled
		}
	}
	return st, err
}

// discard removes the stage of d (nil: the one found at the start) in the
// background, unless another took its place.
func (s *updateStage) discard(d *updateDownload) {
	s.start(func(dir string, err error) {
		if err == nil && s.owner == d {
			s.remove(dir)
		}
	})
}

// remove removes the stage in dir. s.mu is held.
func (s *updateStage) remove(dir string) {
	if err := update.Discard(dir); err != nil {
		dlog.Printf("update: %v", err)
		return
	}
	s.owner = nil
}

// wait waits until nothing uses the folder any more, at most for d.
func (s *updateStage) wait(d time.Duration) {
	done := make(chan struct{})
	go func() {
		s.running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		dlog.Printf("update: the stage is still in use after %v", d)
	}
}

// dropDownload cancels the running download, if any; its stage goes, also if
// it is complete already.
func (i *updateInstall) dropDownload() {
	d := i.dl
	if d == nil {
		return
	}
	i.dl = nil
	d.dropped.Store(true)
	d.cancel()
	i.stage.discard(d)
}

// dropStaged drops the release ready to be installed.
func (i *updateInstall) dropStaged() {
	i.staged = ""
	i.stage.discard(i.stagedBy)
	i.stagedBy = nil
}

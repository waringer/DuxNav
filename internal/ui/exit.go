package ui

import "time"

// How long the window waits at its end for work that may hang in the shell;
// what is left ends with the process.
const (
	exitWait     = 3 * time.Second        // all shell workers, from the start of the exit on
	exitJobsWait = 5 * time.Second        // cancelled jobs (they remove what they began)
	exitOpsWait  = 500 * time.Millisecond // file operations of the shell, once the jobs ended
	binStopWait  = time.Second            // the watcher of the recycle bin
)

// stopper is a worker that ends: Stop asks for it without waiting, Wait
// waits for it, for at most d.
type stopper interface {
	Stop()
	Wait(d time.Duration)
}

// stopAll ends workers that may hang: first at once, while jobs (which need
// last) runs, then last. They end side by side; the waiting ends wait after
// the start, for last at the earliest lastWait after jobs.
func stopAll(first []stopper, jobs func(), last func() []stopper, wait, lastWait time.Duration) {
	end := time.Now().Add(wait)
	for _, w := range first {
		w.Stop()
	}
	jobs()
	ws := last()
	for _, w := range ws {
		w.Stop()
	}
	lastEnd := time.Now().Add(lastWait)
	if lastEnd.Before(end) {
		lastEnd = end
	}
	for _, w := range first {
		w.Wait(time.Until(end))
	}
	for _, w := range ws {
		w.Wait(time.Until(lastEnd))
	}
}

// closeWork ends what runs in the background (on exit): the shell workers of
// menus and for reading the recycle bin, the jobs and after them the worker
// they recycle with.
func (u *Window) closeWork() {
	stopAll(u.stopMenus(), u.closeJobs, u.stopOps, exitWait, exitOpsWait)
}

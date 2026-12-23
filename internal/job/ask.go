package job

import (
	"context"
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/vfs"
)

// fail reports an error of an entry that cannot be tried again at once;
// with Spec.AskErrors the job waits until it is answered. redo repeats the
// step in a later job (Error.Redo); the zero Item: it cannot be repeated.
func (j *job) fail(path string, err error, redo Item) {
	j.report(path, err, false, redo)
}

// retry reports an error of an operation that can be repeated and tells
// whether to repeat it.
func (j *job) retry(path string, err error, redo Item) bool {
	return j.report(path, err, true, redo)
}

func (j *job) report(path string, err error, canRetry bool, redo Item) bool {
	return j.ask(path, err, canRetry, false, redo) == Retry
}

// ask reports the error err of path, asking about it if the job asks. It
// returns how to go on with the step: Retry (canRetry; also elevated by now),
// with canForce Force (DeletePermanently for what cannot be recycled), or
// SkipError: not at all.
func (j *job) ask(path string, err error, canRetry, canForce bool, redo Item) ErrorAction {
	if j.ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return SkipError // not an error of the entry
	}
	// Denied before the job ran elevated (a step running in parallel to the
	// one that asked): the helper tries again unasked.
	deniedBefore := func() bool {
		return canRetry && j.isElevated() && errors.Is(err, fs.ErrPermission) && !fromHelper(err)
	}
	again := func() ErrorAction {
		if j.ctx.Err() != nil {
			return SkipError
		}
		return Retry
	}
	if deniedBefore() {
		return again()
	}
	e := Error{Path: path, Err: err}
	if redo.Src != "" {
		e.Redo = &redo
	}
	// Without AskErrors a missing right is asked about all the same: the
	// answer may be to run elevated.
	ask := j.spec.AskErrors || j.canElevate(err, canRetry)
	j.mu.Lock()
	ask = ask && !j.skipErrs
	retries := j.retries
	j.mu.Unlock()
	if ask {
		j.askMu.Lock()
		defer j.askMu.Unlock()
		j.mu.Lock()
		ask = !j.skipErrs // Skip all may have been chosen meanwhile
		// Retry was chosen while this step waited: its error is older than
		// that answer and the cause may be gone. Once per answer, so it ends.
		outdated := canRetry && j.retries != retries
		j.mu.Unlock()
		if outdated || deniedBefore() { // or the question before ours made the job elevated
			return again()
		}
	}
	if !ask {
		j.addError(e)
		return SkipError
	}
	j.mu.Lock()
	noSkip, more := j.noSkip, j.delMore
	j.mu.Unlock()
	f := &Failure{Error: e, CanRetry: canRetry, NoSkip: noSkip, CanElevate: j.canElevate(err, canRetry), CanForce: canForce}
	if canForce && cannotRecycle(err) {
		f.CanForce, f.CanDelete, f.CanDeleteAll = false, true, more
	}
	var a ErrorAction
	for {
		select { // a stale answer
		case <-j.errAnswer:
		default:
		}
		j.mu.Lock()
		j.failure = f
		j.mu.Unlock()
		j.q.changed()
		select {
		case a = <-j.errAnswer:
		case <-j.ctx.Done():
			a = SkipError
		}
		if a != RetryElevated || !f.CanElevate || j.ctx.Err() != nil {
			break
		}
		// The question goes while the UAC prompt is shown.
		j.mu.Lock()
		j.failure = nil
		j.mu.Unlock()
		j.q.changed()
		eerr := j.elevate()
		if eerr == nil {
			return Retry
		}
		g := *f
		g.ElevateErr = eerr
		f = &g // asked again, with the reason
	}
	j.mu.Lock()
	j.failure = nil
	if a == Retry && canRetry {
		j.retries++
	}
	if a == SkipAllErrors {
		j.skipErrs = true
	}
	if a == DeleteAll && f.CanDeleteAll {
		j.delAll = true
		a = DeletePermanently
	}
	j.mu.Unlock()
	if (a == Force && f.CanForce || a == DeletePermanently && f.CanDelete) && j.ctx.Err() == nil {
		j.q.changed()
		return a
	}
	if a == Retry && canRetry && j.ctx.Err() == nil {
		j.q.changed()
		return a
	}
	if j.ctx.Err() == nil {
		e.Asked = true
		j.addError(e)
	} else {
		j.q.changed()
	}
	return SkipError
}

func (j *job) addError(e Error) {
	j.mu.Lock()
	j.errs = append(j.errs, e)
	j.mu.Unlock()
	j.q.changed()
}

// conflictPolicy returns the policy for existing targets. Once it is not Ask
// it never becomes Ask again.
func (j *job) conflictPolicy() Policy {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.policy
}

// askConflict asks about c and returns the answer, never Ask.
func (j *job) askConflict(c *Conflict) Policy {
	j.askMu.Lock()
	defer j.askMu.Unlock()
	if p := j.conflictPolicy(); p != Ask {
		return p // the question before ours was answered for all
	}
	select { // a stale answer from an earlier question
	case <-j.answer:
	default:
	}
	j.mu.Lock()
	j.conflict = c
	j.mu.Unlock()
	j.q.changed()
	var r Resolution
	select {
	case r = <-j.answer:
	case <-j.ctx.Done():
		r = Resolution{Policy: Skip}
	}
	j.mu.Lock()
	j.conflict = nil
	if r.All {
		j.policy = r.Policy
	}
	j.mu.Unlock()
	j.q.changed()
	return r.Policy
}

// resolve decides about an existing target, asking if the policy says so.
// Without a question it does not wait for the one that is open (askMu).
// The result is Overwrite, Skip or KeepBoth.
func (j *job) resolve(src string, se vfs.Entry, dst string, de vfs.Entry) Policy {
	p := j.conflictPolicy()
	if p == Ask {
		p = j.askConflict(&Conflict{Src: src, Dst: dst, SrcEntry: se, DstEntry: de})
	}
	switch p {
	case IfNewer:
		if se.ModTime > de.ModTime {
			return Overwrite
		}
		return Skip
	case IfLarger:
		if se.Size > de.Size {
			return Overwrite
		}
		return Skip
	}
	return p
}

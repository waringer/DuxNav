package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// jobFollow is what the UI does when a job ends.
type jobFollow struct {
	l      *app.Lister // lister that started the job (gets the selection)
	dir    string      // results in this folder are selected in l
	cut    bool        // pasted cut files: empty the clipboard afterwards
	cutSeq uint32      // clipboard sequence number of those files
	// from is the tab that asks the questions of the job when l is not
	// where it was started (F5: l is the target); nil: l. windowAsks: the
	// window asks them, the job has no tab (U3d).
	from       *app.Lister
	windowAsks bool
	// A failed rename of renameFrom to renameTo opens the editor again; the
	// folder treeFrom (renamed in the tree) opens that of the tree.
	renameFrom, renameTo string
	treeFrom             string
	// renamePanel: a bulk rename started from the rename panel, which
	// returns if the job is rolled back.
	renamePanel *renameReturn
	// After a successful rename: select the new name, move the cursor to it.
	renameSel, renameCur bool
	undo                 bool // takes back a job (Strg+Z): not undone itself
	// seq is the button sequence waiting for the job, nil if none.
	seq *cmdSeq
	// Open this folder in l once the job ends without errors (new folders
	// with Ctrl+Enter; one that exists already counts as created).
	enter string
	// New folders: the names asked for and the mode of the dialog. Names
	// that fail bring the dialog back with them (newFoldersFailed).
	folders      []string
	foldersMulti bool
	// ended: the job has ended with errors; kept for a retry of it (forRetry).
	ended bool
}

// forRetry is what is left of f for a job that repeats the failed steps
// (Retry failed): what the end of the first job did is not done again.
func (f jobFollow) forRetry() jobFollow {
	return jobFollow{l: f.l, dir: f.dir, cut: f.cut, cutSeq: f.cutSeq,
		from: f.from, windowAsks: f.windowAsks, undo: f.undo, ended: true}
}

// followOf returns the follow of job i; a retry has that of the job it
// repeats. It goes by the ID as a job window starts the retry on its own
// goroutine, and the new job may end before the UI goroutine hears of it.
func (u *Window) followOf(i job.Info) jobFollow {
	if f, ok := u.jobs.follow[i.ID]; ok || i.RetryOf == 0 {
		return f
	}
	return u.jobs.follow[i.RetryOf].forRetry()
}

// pruneFollow drops the follows kept for a retry that can no longer come:
// neither the job nor a retry of it is in snap.
func (u *Window) pruneFollow(snap []job.Info) {
	for id, f := range u.jobs.follow {
		if f.ended && !slices.ContainsFunc(snap, func(i job.Info) bool { return i.ID == id || i.RetryOf == id }) {
			delete(u.jobs.follow, id)
		}
	}
}

// undoMax is the number of jobs Strg+Z can take back.
const undoMax = 20

// jobsState connects the window to the job queue.
type jobsState struct {
	q       *job.Queue
	follow  map[int]jobFollow
	summary string // status bar text while jobs run
	quitOK  bool   // closing the window with running jobs was confirmed
	// The job question open in the main window (its key) and its job.
	asking   any
	askingID int
	// The job questions asked in tabs (U3d), by job.
	tabAsks   map[int]tabJobAsk
	autoShown map[int]bool      // jobs whose window opened by itself
	quiet     map[int]time.Time // jobs asked in the main window: when they last were
	filesSeen map[int]int64     // files done per running job at the last refreshFreeSpace
	wakeAt    time.Time         // next job due for a window (wake)
	wake      *time.Timer
	undo      [][]job.UndoStep // the steps of the last jobs, newest last (Strg+Z)
	// The elevated helper, started by the first job that runs elevated or
	// the first folder opened as admin; elevMu guards it (they ask for it from
	// their goroutines).
	elevMu sync.Mutex
	elev   *elevation.Manager
	// elevIdle is jobs.elevatedIdle (applyElevatedIdle), read by the
	// manager from job goroutines.
	elevIdle atomic.Int64
}

// queuedDialog is a dialog waiting for the open one to close.
type queuedDialog struct {
	d    widget.Dialog
	def  int
	done func(widget.DialogResult)
	init func() // after showing, e.g. to fill the input
	key  any    // in a tab: the job question it is (askTabKey), nil if none
}

// queue returns the job queue, starting it on first use.
func (u *Window) queue() *job.Queue {
	if u.jobs.q == nil {
		u.jobs.follow = map[int]jobFollow{}
		cfg := job.Config{
			FS:       local.FS{},
			Recycle:  u.recycler(),
			Link:     platform.CreateLink,
			OnChange: func() { u.post(u.jobsChanged) },
			OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
		}
		if elevation.Supported {
			cfg.Elevate = u.elevate
		}
		u.jobs.q = job.New(cfg)
	}
	return u.jobs.q
}

// closeJobs cancels running jobs and stops the queue (on exit).
func (u *Window) closeJobs() {
	if u.jobs.q != nil {
		u.jobs.q.Close(exitJobsWait)
	}
	u.jobs.elevMu.Lock()
	if m := u.jobs.elev; m != nil {
		m.Close() // the helper ends
	}
	u.jobs.elevMu.Unlock()
}

// elevatedIdle is how long the elevated helper lives after the last job.
func (u *Window) elevatedIdle() time.Duration {
	return time.Duration(u.jobs.elevIdle.Load())
}

// elevate is job.Config.Elevate: the elevated helper of this window,
// started on first use (from a job goroutine).
func (u *Window) elevate(ctx context.Context, roots elevate.Roots) (job.FS, func(), error) {
	fsys, release, err := u.elevManager().Get(ctx, roots)
	if err != nil {
		return nil, nil, elevateErr(err)
	}
	return fsys, release, nil
}

// elevateErr is err of the manager as the jobs know it.
func elevateErr(err error) error {
	if errors.Is(err, elevation.ErrDeclined) {
		return job.ErrElevationDeclined
	}
	return err
}

// elevManager returns the manager of the elevated helper of this window,
// for jobs and "Open as admin"; from any goroutine.
func (u *Window) elevManager() *elevation.Manager {
	u.jobs.elevMu.Lock()
	defer u.jobs.elevMu.Unlock()
	if u.jobs.elev == nil {
		u.jobs.elev = elevation.NewManager(u.hwnd, u.elevatedIdle)
	}
	return u.jobs.elev
}

func (u *Window) addJob(s job.Spec, f jobFollow) int {
	switch s.Kind {
	case job.Copy, job.Move, job.Delete, job.Recycle, job.Link, job.Undo, job.BulkRename, job.Restore, job.Grant:
		s.AskErrors = true // ask at once; the rest of the job goes on meanwhile
	}
	if s.Kind == job.Copy || s.Kind == job.Move {
		s.KeepHardLinks = u.settings.Jobs.KeepHardLinks
	}
	if s.Kind == job.Recycle || s.Kind == job.Undo {
		s.DeleteNoBin = !u.settings.Lister.AskNoBin()
	}
	id := u.queue().Add(s)
	if id == 0 {
		return 0 // the queue is closed (on exit)
	}
	if seq := u.seqForJob(); seq != nil {
		seq.jobAdded(id)
		f.seq = seq
	}
	u.jobs.follow[id] = f
	return id
}

// jobsChanged updates the status text and asks pending questions.
func (u *Window) jobsChanged() {
	if u.jobs.q == nil {
		return
	}
	last := u.jobs.q.LastID() // before the snapshot, see jobWindows.sync
	snap := u.jobs.q.Snapshot()
	u.pruneFollow(snap)
	u.jobs.summary = summarize(snap)
	u.refreshFreeSpace(snap)
	u.jobMarks.sync(u.jobs.q) // the window is redrawn after every change anyway
	u.syncJobWindows(snap, last)
	u.askJobs(snap)
}

// refreshFreeSpace rereads the free space shown in the visible lists when a
// running job has finished another file since the last call (the lister
// reads in the background and at most once a second). A job that ends
// does so in jobDone.
func (u *Window) refreshFreeSpace(snap []job.Info) {
	if u.jobs.filesSeen == nil {
		u.jobs.filesSeen = map[int]int64{}
	}
	changed := false
	live := map[int]bool{}
	for _, i := range snap {
		if i.State.Finished() {
			continue
		}
		live[i.ID] = true
		if i.FilesDone != u.jobs.filesSeen[i.ID] {
			u.jobs.filesSeen[i.ID] = i.FilesDone
			changed = true
		}
	}
	for id := range u.jobs.filesSeen {
		if !live[id] {
			delete(u.jobs.filesSeen, id)
		}
	}
	if changed {
		u.refreshFreeAll()
	}
}

// refreshFreeAll asks the visible lists to reread their free space.
func (u *Window) refreshFreeAll() {
	for i, p := range u.ws.Panes {
		if u.ws.Visible(i) {
			p.Lister().RefreshFree()
		}
	}
}

// summarize describes the unfinished jobs in snap in one line, e.g.
// "2 jobs · 40 % · 12 MB/s · 1 failed"; failed counts finished jobs kept for
// their errors. Empty if there is nothing.
func summarize(snap []job.Info) string {
	active, nfailed := 0, 0
	var done, total, rate float64
	for _, i := range snap {
		if failed(i) {
			nfailed++
		}
		if i.State.Finished() {
			continue
		}
		active++
		rate += i.Rate
		if i.Bytes > 0 {
			done += float64(i.BytesDone)
			total += float64(i.Bytes)
		} else if i.Files > 0 {
			done += float64(i.FilesDone)
			total += float64(i.Files)
		}
	}
	var parts []string
	if active > 0 {
		parts = append(parts, i18n.N(active, "%d job", "%d jobs", active))
		if total > 0 {
			parts = append(parts, fmt.Sprintf("%d %%", int(100*done/total)))
		}
		if rate > 0 {
			parts = append(parts, app.FormatSize(int64(rate))+"/s")
		}
	}
	if nfailed > 0 {
		parts = append(parts, i18n.N(nfailed, "%d failed", "%d failed", nfailed))
	}
	return strings.Join(parts, " · ")
}

// jobETA is the time left of i, if known.
func jobETA(i job.Info) (time.Duration, bool) {
	if i.Rate <= 0 || i.Bytes <= 0 || i.State != job.Running {
		return 0, false
	}
	return time.Duration(float64(max(i.Bytes-i.BytesDone, 0)) / i.Rate * float64(time.Second)), true
}

// failureTitle is the title of a question about a job of kind k that
// failed.
func failureTitle(k job.Kind) string {
	switch k {
	case job.Copy:
		return i18n.T("Cannot copy")
	case job.Move:
		return i18n.T("Cannot move")
	case job.Delete:
		return i18n.T("Cannot delete")
	case job.Recycle:
		return i18n.T("Cannot move to the recycle bin")
	case job.Mkdir:
		return i18n.T("Cannot create the folder")
	case job.Rename, job.BulkRename:
		return i18n.T("Cannot rename")
	case job.Create:
		return i18n.T("Cannot create the file")
	case job.Link:
		return linkFailureTitle(job.LinkShortcut)
	case job.Undo:
		return i18n.T("Cannot undo")
	case job.Restore:
		return i18n.T("Cannot restore")
	case job.Grant:
		return i18n.T("Cannot grant access")
	}
	return i18n.T("Error")
}

// linkFailureTitle is failureTitle for a job that creates links of type t.
func linkFailureTitle(t job.LinkType) string {
	switch t {
	case job.LinkHard:
		return i18n.T("Cannot create the hard link")
	case job.LinkSymbolic:
		return i18n.T("Cannot create the symbolic link")
	case job.LinkJunction:
		return i18n.T("Cannot create the junction")
	}
	return i18n.T("Cannot create the shortcut")
}

// tabJobAsk is a job question asked in tab l.
type tabJobAsk struct {
	l   *app.Lister
	key any
}

// askTabOf is the tab that asks the questions of a job with follow f; nil
// if none (the window asks).
func askTabOf(f jobFollow) *app.Lister {
	if f.windowAsks {
		return nil
	}
	if f.from != nil {
		return f.from
	}
	return f.l
}

// askJobs asks the pending questions of jobs (a conflict or a failure)
// that have no job window; a job window asks its own questions. A job
// started in an open tab asks there (U3d), each tab for itself; the others
// ask one by one in the window, unless a dialog is open. A question is
// dropped once its job no longer waits for it (cancelled, ended, answered
// elsewhere) or a window took it.
func (u *Window) askJobs(snap []job.Info) {
	u.jw.pruneAnswered(snap)
	u.askJobsInTabs(snap)
	if a := u.jobs.asking; a != nil {
		if q, ok := questionIn(snap, u.jobs.askingID); !ok || q.key != a || u.jw.byJob(u.jobs.askingID) != nil {
			u.jobs.asking = nil
			u.dlg.Close()
			u.dlgDone = nil
			u.nextDialog()
		}
	}
	if u.dlg.IsOpen() {
		return
	}
	for _, i := range snap {
		q, ok := questionOf(i)
		if _, inTab := u.jobs.tabAsks[i.ID]; !ok || inTab || u.jw.isAnswered(q.key) || u.jw.byJob(i.ID) != nil {
			continue
		}
		u.jobs.asking, u.jobs.askingID = q.key, i.ID
		u.ask(q.dlg, q.def, func(r widget.DialogResult) {
			u.jobs.asking = nil
			u.answerJob(q, r)
		})
		return
	}
}

// answerJob passes answer r to the job of question q.
func (u *Window) answerJob(q jobQuestion, r widget.DialogResult) {
	if u.jobs.quiet == nil {
		u.jobs.quiet = map[int]time.Time{}
	}
	u.jobs.quiet[q.id] = time.Now() // its window waits again (autoShowJobs)
	u.jw.markAnswered(q.key)
	q.answer(u.jobs.q, r)
}

// askJobsInTabs withdraws the questions in tabs that their jobs no longer
// wait for, then asks the new questions of jobs started in an open tab in
// that tab (U3d).
func (u *Window) askJobsInTabs(snap []job.Info) {
	for id, a := range u.jobs.tabAsks {
		if q, ok := questionIn(snap, id); !ok || q.key != a.key || u.jw.isAnswered(a.key) ||
			u.jw.byJob(id) != nil || !u.tabOpen(a.l) {
			delete(u.jobs.tabAsks, id)
			u.withdrawTab(a.l, a.key)
		}
	}
	for _, i := range snap {
		q, ok := questionOf(i)
		if !ok || u.jw.isAnswered(q.key) || u.jw.byJob(i.ID) != nil {
			continue
		}
		if _, asked := u.jobs.tabAsks[i.ID]; asked || i.ID == u.jobs.askingID && u.jobs.asking != nil {
			continue
		}
		l := askTabOf(u.followOf(i))
		if l == nil || !u.tabOpen(l) {
			continue
		}
		if u.jobs.tabAsks == nil {
			u.jobs.tabAsks = map[int]tabJobAsk{}
		}
		u.jobs.tabAsks[i.ID] = tabJobAsk{l: l, key: q.key}
		u.askTabKey(l, q.key, q.dlg, q.def, func(r widget.DialogResult) {
			if a, ok := u.jobs.tabAsks[q.id]; ok && a.key == q.key {
				delete(u.jobs.tabAsks, q.id)
			}
			u.answerJob(q, r)
		})
	}
}

// jobQuestion is the pending question of a job as a dialog.
type jobQuestion struct {
	id     int
	key    any // the *job.Conflict or *job.Failure; it identifies the question
	dlg    widget.Dialog
	def    int                                       // the button selected first
	answer func(q *job.Queue, r widget.DialogResult) // passes the choice to the job
	// actions are those of the buttons of a failure, without the last, which
	// cancels the job.
	actions []job.ErrorAction
}

// questionOf returns the question job i waits for, if any.
func questionOf(i job.Info) (jobQuestion, bool) {
	switch {
	case i.State.Finished():
	case i.Conflict != nil:
		return conflictQuestion(i.ID, i.Conflict), true
	case i.Failure != nil:
		q := failureQuestion(i.ID, i.Spec.Kind, i.Failure)
		if i.Spec.Kind == job.Link {
			q.dlg.Title = linkFailureTitle(i.Spec.LinkType)
		}
		return q, true
	}
	return jobQuestion{}, false
}

// questionKey identifies the question job i waits for; nil if none.
func questionKey(i job.Info) any {
	switch {
	case i.State.Finished():
	case i.Conflict != nil:
		return i.Conflict
	case i.Failure != nil:
		return i.Failure
	}
	return nil
}

// questionIn returns the question job id in snap waits for, if any.
func questionIn(snap []job.Info, id int) (jobQuestion, bool) {
	for _, i := range snap {
		if i.ID == id {
			return questionOf(i)
		}
	}
	return jobQuestion{}, false
}

// conflictQuestion asks what to do about an existing target.
func conflictQuestion(id int, c *job.Conflict) jobQuestion {
	// more is what e is compared with o, behind its line.
	more := func(e, o vfs.Entry) string {
		switch newer, larger := e.ModTime > o.ModTime, e.Size > o.Size; {
		case newer && larger:
			return " (" + i18n.T("newer, larger") + ")"
		case newer:
			return " (" + i18n.T("newer") + ")"
		case larger:
			return " (" + i18n.T("larger") + ")"
		}
		return ""
	}
	se, de := c.SrcEntry, c.DstEntry
	text := i18n.Tf("%s already exists in %s.", filepath.Base(c.Dst), filepath.Dir(c.Dst)) + "\n\n" +
		i18n.Tf("Existing: %s, %s", app.FormatSize(de.Size), app.FormatTime(de.ModTime)) + more(de, se) + "\n" +
		i18n.Tf("New: %s, %s", app.FormatSize(se.Size), app.FormatTime(se.ModTime)) + more(se, de)
	return jobQuestion{id: id, key: c, def: 3,
		dlg: widget.Dialog{
			Title: i18n.T("File already exists"),
			Text:  text,
			Buttons: []string{i18n.T("Overwrite"), i18n.T("If newer"), i18n.T("If larger"),
				i18n.T("Skip"), i18n.T("Keep both"), i18n.T("Cancel job")},
			Cancel:    5,
			Option:    i18n.T("Do this for all further conflicts of this job (Shift+click or Ctrl+Enter)"),
			OptionKey: "A",
			AllMods:   true,
		},
		answer: func(q *job.Queue, r widget.DialogResult) {
			policies := [...]job.Policy{job.Overwrite, job.IfNewer, job.IfLarger, job.Skip, job.KeepBoth}
			if r.Button >= 0 && r.Button < len(policies) {
				q.Resolve(id, job.Resolution{Policy: policies[r.Button], All: r.Checked || r.Shift || r.Ctrl})
			} else {
				q.Cancel(id)
			}
		},
	}
}

// failureQuestion asks what to do about an error while the job waits for it.
func failureQuestion(id int, k job.Kind, f *job.Failure) jobQuestion {
	buttons := []string{i18n.T("Skip"), i18n.T("Skip all"), i18n.T("Cancel job")}
	actions := []job.ErrorAction{job.SkipError, job.SkipAllErrors}
	if f.NoSkip {
		// A bulk rename is all or nothing: not retrying rolls it back.
		// Not a cancel: the error is kept (the rename panel shows it).
		buttons, actions = []string{i18n.T("Roll back")}, []job.ErrorAction{job.SkipError}
	}
	def := 0
	if f.CanElevate {
		// A plain retry of a missing right fails again: running as
		// administrator is what the user most likely wants.
		buttons = append([]string{i18n.T("Retry as admin")}, buttons...)
		actions = append([]job.ErrorAction{job.RetryElevated}, actions...)
	}
	if f.CanRetry {
		buttons = append([]string{i18n.T("Retry")}, buttons...)
		actions = append([]job.ErrorAction{job.Retry}, actions...)
		if f.CanElevate {
			def = 1
		}
	}
	maybeSame := errors.Is(f.Err, job.ErrMaybeSame)
	if f.CanForce {
		// Taking back what changed since, or replacing what may be the source
		// itself, is not the default: Skip is.
		force := i18n.T("Undo anyway")
		if maybeSame {
			force = i18n.T("Replace anyway")
		}
		buttons = append([]string{force}, buttons...)
		actions = append([]job.ErrorAction{job.Force}, actions...)
		def = slices.Index(actions, job.SkipError)
	}
	text := i18n.ErrText(f.Error)
	if maybeSame {
		text += "\n\n" + i18n.T("If they are the same file, replacing it loses the file.")
	}
	if f.CanDelete {
		// Skip is the default here too: Delete meant the recycle bin.
		del, act := []string{i18n.T("Delete permanently")}, []job.ErrorAction{job.DeletePermanently}
		if f.CanDeleteAll {
			del, act = append(del, i18n.T("Delete all permanently")), append(act, job.DeleteAll)
		}
		def += len(del)
		buttons, actions = append(del, buttons...), append(act, actions...)
		why := i18n.T("Windows has no recycle bin for this entry. It can only be deleted permanently. This cannot be undone.")
		var in *job.InsideError
		if errors.As(f.Err, &in) {
			why = i18n.Tf("The folder contains \"%s\". Windows cannot move entries whose name ends with a dot or a space to the recycle bin. The folder can only be deleted permanently. This cannot be undone.", in.Name)
		} else if errors.Is(f.Err, winpath.ErrInexact) {
			why = i18n.T("The name ends with a dot or a space. Windows cannot move such entries to the recycle bin. It can only be deleted permanently. This cannot be undone.")
		}
		text = f.Path + "\n\n" + why
	}
	if f.ElevateErr != nil {
		why := strings.TrimSuffix(i18n.ErrText(f.ElevateErr), ".") // texts of Windows end with one
		text += "\n\n" + i18n.Tf("Running as administrator failed: %s.", why)
	}
	return jobQuestion{id: id, key: f, def: def, actions: actions,
		dlg: widget.Dialog{
			Title:   failureTitle(k),
			Text:    text,
			Buttons: buttons,
			Cancel:  len(buttons) - 1,
		},
		answer: func(q *job.Queue, r widget.DialogResult) {
			if r.Button >= 0 && r.Button < len(actions) {
				q.Answer(id, actions[r.Button])
			} else {
				q.Cancel(id)
			}
		},
	}
}

// jobDone reports errors and selects the results of a finished job.
func (u *Window) jobDone(i job.Info) {
	f := u.followOf(i)
	delete(u.jobs.follow, i.ID)
	if f.seq != nil {
		u.seqJobDone(f.seq, i) // its next line runs in the next frame, after what follows
	}
	// Tabs in a moved or renamed folder follow it (also after an error or
	// cancel: what was moved is moved). The undo steps hold old and new
	// place of each moved entry.
	// The renames of a bulk rename happened at once (a→b, b→c).
	// Search results look again at their hits in what was moved away or
	// removed; renamed hits keep their place with the new name.
	var moves, renames, hitRenames []app.Move
	var gone []string
	for _, s := range i.Undo {
		switch s.Op {
		case job.UndoMove:
			moves = append(moves, app.Move{From: s.From, To: s.To})
		case job.UndoRename:
			renames = append(renames, app.Move{From: s.From, To: s.To})
		default:
			continue
		}
		if s.Op == job.UndoRename || app.SamePath(filepath.Dir(s.From), filepath.Dir(s.To)) { // also one taken back
			hitRenames = append(hitRenames, app.Move{From: s.From, To: s.To})
		} else {
			gone = append(gone, s.From)
		}
	}
	if len(moves) > 0 {
		u.ws.MovedInOrder(moves)
	}
	if len(renames) > 0 {
		u.ws.MovedAll(renames)
	}
	// Favorites follow only folders that are gone from the old place.
	moved := make([]app.Move, len(i.Moved))
	for k, m := range i.Moved {
		moved[k] = app.Move{From: m.Src, To: m.Dst}
	}
	u.favoritesMoved(folderMoves{inOrder: moved, atOnce: renames})
	// Tabs in a deleted folder go to the nearest one that still exists.
	if removed := removedPaths(i.Spec); len(removed) > 0 {
		u.ws.RemovedAll(removed)
		gone = append(gone, removed...)
	}
	u.ws.RecheckHits(gone, hitRenames)
	u.ws.Touched(i.Touched)
	u.accessChanged(i)
	if touchesBin(i.Spec) {
		// At once, also without a watcher; the shell (Explorer, the desktop
		// icon) learns it from us, as the job went past it. It may wait for
		// other windows, so not on the UI goroutine.
		u.binChanged()
		go notifyBinChanged()
	}
	u.refreshFreeAll()
	u.tree.model.Touched(i.Touched)  // folders no lister shows have no watcher
	u.sizes.InvalidateAll(i.Touched) // the folders, those below and above

	if !f.undo && i.Spec.Kind != job.Undo && len(i.Undo) > 0 { // also an Undo retried
		u.jobs.undo = append(u.jobs.undo, i.Undo)
		if n := len(u.jobs.undo); n > undoMax {
			u.jobs.undo = u.jobs.undo[n-undoMax:]
		}
	}
	// A job with errors stays until its window is closed; the window shows
	// them. A failed rename opens the editor again instead; if it cannot (the
	// editor went on to the next entry), an error skipped in the question
	// needs no window: the user has seen it.
	hold := len(i.Errors) > 0 && !((f.renameFrom != "" || f.treeFrom != "") &&
		(u.renameAgain(f, i.Errors[0]) || i.Errors[0].Asked))
	// A Grant is about one folder: its error was the question.
	if hold && i.Spec.Kind == job.Grant && i.Errors[0].Asked {
		hold = false
	}
	// A bulk rename rolled back after the question needs no window either:
	// the names are back. From the rename panel, the panel returns with
	// the reason.
	if hold && i.Spec.Kind == job.BulkRename && rolledBack(i.Errors) {
		hold = false
		if f.renamePanel != nil {
			u.renamePanelAgain(f, i.Errors[0])
		}
	}
	// New folders that failed: the dialog asks again for them instead,
	// while the list is still where they were to be created.
	firstOK := len(i.Errors) == 0
	var again *folderFailure
	if len(f.folders) > 0 && hold && i.State == job.Done && f.l != nil && app.SamePath(f.l.Path, f.dir) {
		if ff, ok := failedFolders(f.dir, f.folders, i.Errors); ok {
			hold, firstOK = false, !ff.first
			if len(ff.names) > 0 {
				again = &ff
			}
		}
	}
	if f.renameFrom != "" && len(i.Errors) == 0 && f.l != nil {
		f.l.ShowRenamed(renamedName(f.l, f.renameFrom, f.renameTo), f.renameSel, f.renameCur)
	}
	if f.l != nil && f.dir != "" && app.SamePath(f.l.Path, f.dir) {
		var names []string
		if app.IsSearch(f.dir) {
			// The renamed hits; the list still shows their old names.
			old := make([]string, len(renames))
			for k, m := range renames {
				old[k] = m.From
			}
			for k, pos := range f.l.IndexesOf(old) {
				if pos >= 0 {
					names = append(names, renames[k].To)
				}
			}
		} else {
			for _, r := range i.Results {
				if app.SamePath(filepath.Dir(r), f.dir) {
					names = append(names, filepath.Base(r))
				}
			}
		}
		if len(names) > 0 {
			f.l.SelectWhenAppears(names)
		}
	}
	if f.enter != "" && f.l != nil && i.State == job.Done && firstOK &&
		app.SamePath(f.l.Path, f.dir) {
		f.l.Navigate(f.enter) // still where the folders were created
		if again != nil {
			again.msg = i18n.Tf("%s (in %s)", again.msg, f.dir) // the list is elsewhere now
		}
	}
	if again != nil {
		text := strings.Join(again.names, "\n")
		u.newFoldersAsk(f.l, f.dir, f.foldersMulti, text, again.msg)
	}
	// A retry without errors is not enough if the first job left more.
	if f.cut && i.State == job.Done && len(i.Errors) == 0 && (i.RetryOf == 0 || i.RetryAll) {
		clearClip(f.cutSeq)
	}
	if !hold {
		u.jobs.q.Forget(i.ID)
	} else if i.RetryOf == 0 && canRetry(i) { // a retry still has that of the first job
		u.jobs.follow[i.ID] = f.forRetry()
	}
	u.jobsChanged()
	if hold {
		u.showJob(i, false)
	}
}

// forgetJob drops job id if it has ended and no window shows it.
func (u *Window) forgetJob(id int) {
	if u.jobs.q == nil || u.jw.byJob(id) != nil {
		return
	}
	u.jobs.q.Forget(id)
	u.jobsChanged()
}

// failed reports whether i is a finished job kept for its errors.
func failed(i job.Info) bool { return i.State.Finished() && len(i.Errors) > 0 }

// removedPaths returns the entries job s deletes: the sources of a delete
// or recycle job, the new entries an undo recycles or removes. Whether
// they are really gone is up to the listers' reload.
func removedPaths(s job.Spec) []string {
	switch s.Kind {
	case job.Delete, job.Recycle:
		return s.Sources
	case job.Undo:
		var out []string
		for _, u := range s.Undo {
			if u.Op == job.UndoRecycle || u.Op == job.UndoRmdir {
				out = append(out, u.To)
			}
		}
		return out
	}
	return nil
}

// showError shows a message with an OK button, after the open dialog if
// there is one.
func (u *Window) showError(title, text string) {
	u.ask(widget.Dialog{Title: title, Text: text, Buttons: []string{i18n.T("OK")}}, 0, nil)
}

// takeMessages shows the messages of the listers (failed navigation or
// opening) as dialogs in their tabs.
func (u *Window) takeMessages() {
	for _, p := range u.ws.Panes {
		for _, l := range p.Tabs {
			if l.Message != "" {
				u.tabError(l, i18n.T("Error"), l.Message)
				l.Message = ""
			}
		}
	}
}

// ask opens d as modal dialog with button def selected; done (may be nil)
// gets the result. While another dialog is open, d waits for it.
func (u *Window) ask(d widget.Dialog, def int, done func(widget.DialogResult)) {
	u.askInit(d, def, done, nil)
}

// askInit is ask with init run once d is shown.
func (u *Window) askInit(d widget.Dialog, def int, done func(widget.DialogResult), init func()) {
	if u.dlg.IsOpen() {
		u.dlgQueue = append(u.dlgQueue, queuedDialog{d: d, def: def, done: done, init: init})
		return
	}
	copyDialog(&u.dlg, d)
	u.dlgDone = done
	u.dlg.Show(def)
	if init != nil {
		init()
	}
}

// dialogUpdate delivers the result of the dialog and shows the next one:
// questions of jobs first, they hold their job.
func (u *Window) dialogUpdate(gtx layout.Context) {
	r, ok := u.dlg.Update(gtx)
	if !ok {
		return
	}
	done := u.dlgDone
	u.dlgDone = nil
	u.focusList = true
	if done != nil {
		done(r)
	}
	if u.clipNext != "" { // done has no gtx to write with
		writeClipboard(gtx, u.clipNext)
		u.clipNext = ""
	}
	u.jobsChanged()
	u.nextDialog()
}

// nextDialog shows the next waiting dialog unless one is open.
func (u *Window) nextDialog() {
	u.focusList = true
	if !u.dlg.IsOpen() && len(u.dlgQueue) > 0 {
		q := u.dlgQueue[0]
		u.dlgQueue = u.dlgQueue[1:]
		u.askInit(q.d, q.def, q.done, q.init)
	}
}

// confirmQuit asks whether to cancel running jobs and close the window.
func (u *Window) confirmQuit(close func()) {
	if u.dlg.IsOpen() {
		return
	}
	u.askQuit(u.queue().Active(), close)
}

// askQuit is the question of confirmQuit for n running jobs.
func (u *Window) askQuit(n int, close func()) {
	text := i18n.T("A job is still running. Cancel and quit?")
	if n > 1 {
		text = i18n.N(n, "%d job is still running. Cancel and quit?", "%d jobs are still running. Cancel and quit?", n)
	}
	u.ask(widget.Dialog{
		Title:   i18n.T("Jobs are running"),
		Text:    text,
		Buttons: []string{i18n.T("Cancel jobs and quit"), i18n.T("Keep running")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button != 0 {
			return
		}
		u.jobs.quitOK = true
		q := u.jobs.q
		q.CancelAll()
		go func() {
			q.Wait(5 * time.Second)
			close()
		}()
	})
}

// undoLast takes back the last job not taken back yet (Strg+Z); what it
// restores in the folder of l gets selected there.
func (u *Window) undoLast(l *app.Lister) {
	n := len(u.jobs.undo)
	if n == 0 {
		return
	}
	steps := u.jobs.undo[n-1]
	u.jobs.undo = u.jobs.undo[:n-1]
	if s, ok := job.UndoSpec(steps); ok {
		u.addJob(s, jobFollow{undo: true, l: l, dir: l.Path})
	}
}

// touchesBin reports whether a job of spec changes the recycle bin: a
// recycle, restore or delete of bin items, or an undo that recycles or
// restores entries.
func touchesBin(spec job.Spec) bool {
	if spec.Kind == job.Recycle || spec.Kind == job.Restore || spec.Bin {
		return true
	}
	if spec.Kind != job.Undo {
		return false
	}
	return slices.ContainsFunc(spec.Undo, func(s job.UndoStep) bool {
		return s.Op == job.UndoRecycle || s.Op == job.UndoRestore
	})
}

package job

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Kind is the operation of a job.
type Kind uint8

const (
	Copy    Kind = iota // Sources into folder Dest
	Move                // Sources into folder Dest
	Delete              // Sources, permanently
	Recycle             // Sources into the recycle bin
	Mkdir               // folders Names (may be nested, `a\b`) in Dest
	Rename              // Sources[0] to the name Names[0]
	Create              // new file Names[0] with Data in Dest (pasted text or image)
	Link                // shortcuts to Sources in Dest
	Undo                // takes back a job: the steps Spec.Undo (UndoSpec)
	// BulkRename renames Sources to the Names (same order, same folder), all
	// or nothing: chains and rings work, a failure or cancel restores the
	// old names.
	BulkRename
	// Restore moves entries out of the recycle bin back to their original
	// places: Items {$R…, original path} (RestoreSpec).
	Restore
	// Grant gives the current user permanent access to read the folder Dest
	// (also Sources[0]) and what inherits from it (GrantSpec).
	Grant
)

var kindNames = [...]string{"Copy", "Move", "Delete", "Recycle", "New folder", "Rename", "New file", "Shortcut", "Undo", "Rename", "Restore", "Grant access"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "Job"
}

// LinkType is what a Link job creates.
type LinkType uint8

const (
	LinkShortcut LinkType = iota // a .lnk file "<name> - Shortcut.lnk"
	LinkHard                     // a further name of the file, same name as the source
	LinkSymbolic                 // a symbolic link to a file or folder, same name
	LinkJunction                 // a junction to a local folder, same name
)

// String names what a Link of type t creates, for the job window.
func (t LinkType) String() string {
	switch t {
	case LinkHard:
		return "Hard link"
	case LinkSymbolic:
		return "Symbolic link"
	case LinkJunction:
		return "Junction"
	}
	return "Shortcut"
}

// Policy decides what happens when a target already exists.
type Policy uint8

const (
	Ask       Policy = iota // ask through Info.Conflict and Queue.Resolve
	Overwrite               // replace the target
	Skip                    // keep the target, leave the source
	KeepBoth                // copy under a numbered name, "a (2).txt"
	IfNewer                 // overwrite if the source is newer, else skip
	IfLarger                // overwrite if the source is larger, else skip
)

// Item is one entry of a Copy or Move with its full target path; an
// existing target folder is merged. For a Move, an empty Dst only removes
// Src: its copy exists already. In Error.Redo of other kinds only Src is
// set.
type Item struct{ Src, Dst string }

// Spec describes a job.
type Spec struct {
	Kind    Kind
	Sources []string // absolute paths
	Dest    string   // target folder
	// Place is the folder that Dest of a Grant really was when the user was
	// asked, and where it lay; only its rights are changed, and only there.
	Place platform.Folder
	// Items are the entries of a Copy or Move with explicit targets
	// (Queue.RetryFailed); Sources are then only shown, Dest gives the
	// target volume.
	Items  []Item
	Names  []string // Mkdir, Rename, Create, BulkRename: see Kind
	Data   []byte   // Create: file content
	Policy Policy   // for existing targets (Copy, Move)
	// AskErrors stops at each failed entry until Queue.Answer (Info.Failure)
	// instead of only collecting the error.
	AskErrors bool
	Undo      []UndoStep // Undo: the steps to take back; Items are the moves among them
	// Staged is the staging folder the Sources lie in (stage.Stage, a drop
	// from an archiver); it is removed once no job in the queue uses it.
	Staged string
	// Origins are the original paths of staged Sources (same order). A
	// Move removes the original of each source it moved completely; the
	// staged entries are hard links, so the data stays in the target. They
	// are given as they lay when they were staged (elevate.Places).
	Origins []string
	// OriginMarks are the marks of the Origins (same order) from staging them:
	// only what is still the same is removed. An original without marks stays.
	OriginMarks []stage.Marks
	// Bin marks a Delete of recycle bin items ($R…): the record ($I…) of
	// each item that is gone goes too.
	Bin bool
	// LinkType is what a Link creates: shortcuts (the default), hard or
	// symbolic links, junctions.
	LinkType LinkType
	// Relative: symbolic links point to their source by a relative path
	// where one exists (same drive).
	Relative bool
	// KeepHardLinks (Copy, Move): further names of a file copied by the
	// job become hard links to its first copy (local sources only).
	KeepHardLinks bool
	// DeleteNoBin (Recycle, Undo): what cannot go to the recycle bin is
	// deleted permanently without asking (Failure.CanDelete).
	DeleteNoBin bool
	// left has what is known of the Items without Dst (Queue.RetryFailed),
	// by pathKey.
	left map[string]leftSource
}

// State is the state of a job.
type State uint8

const (
	Waiting State = iota // queued behind a job on the same target volume
	Running
	Paused
	Done // finished; Errors tells whether everything went well
	Cancelled
)

var stateNames = [...]string{"waiting", "running", "paused", "done", "cancelled"}

func (s State) String() string { return stateNames[s] }

// Finished reports whether the job has ended.
func (s State) Finished() bool { return s >= Done }

// Error is a failed entry of a job; the job goes on with the next one.
// Asked errors were shown to the user, who chose to skip them.
type Error struct {
	Path  string
	Err   error
	Asked bool
	// Redo repeats the failed step in a new job (Queue.RetryFailed); nil:
	// it cannot be repeated.
	Redo *Item
}

// notedError is err with a note the user is to see besides it. What can be
// done about it (retry, run elevated) only depends on err.
type notedError struct {
	err, note error
}

func (e *notedError) Error() string   { return fmt.Sprintf("%v (%v)", e.err, e.note) }
func (e *notedError) ErrText() string { return i18n.Tf("%v (%v)", e.err, e.note) }
func (e *notedError) Unwrap() error   { return e.err }

// What an Error says of the common reasons, whatever the system calls them.
var (
	errDenied = i18n.Errorf("Access denied")
	errGone   = i18n.Errorf("Not found")
	errExists = i18n.Errorf("Already exists")
	errInBin  = i18n.Errorf("in the recycle bin") // a note
)

func (e Error) Error() string { return e.whole().Error() }

// ErrText is the error in the language of the interface (i18n.ErrText).
func (e Error) ErrText() string { return i18n.ErrText(e.whole()) }

// whole is the reason with the path. It is for its text only and wraps
// nothing.
func (e Error) whole() error {
	var ne *notedError
	switch {
	case errors.Is(e.Err, ErrMaybeSame): // whatever the reason in it is
		return i18n.Errorf("%s: %v", e.Path, e.Err)
	case errors.Is(e.Err, fs.ErrPermission), missing(e.Err), errors.Is(e.Err, fs.ErrExist):
		return i18n.Errorf("%v: %s", e.Reason(), e.Path)
	case errors.As(e.Err, &ne):
		return i18n.Errorf("%s: %v", e.Path, e.Reason())
	}
	if pe, ok := e.Err.(*fs.PathError); ok && pe.Path == e.Path {
		return i18n.Errorf("%s: %v", e.Path, pe.Err) // the path once
	}
	return i18n.Errorf("%s: %v", e.Path, e.Err)
}

// Reason describes the error without the path. It is for showing it
// (i18n.ErrText); what the error is, only Err tells.
func (e Error) Reason() error {
	var ne *notedError
	if errors.As(e.Err, &ne) {
		return i18n.Errorf("%v (%v)", Error{Path: e.Path, Err: ne.err}.Reason(), ne.note)
	}
	switch {
	case errors.Is(e.Err, ErrMaybeSame):
		return e.Err
	case errors.Is(e.Err, fs.ErrPermission):
		return errDenied
	case missing(e.Err):
		return errGone
	case errors.Is(e.Err, fs.ErrExist):
		return errExists
	}
	// The path is shown apart; a PathError would repeat it.
	var pe *fs.PathError
	if errors.As(e.Err, &pe) {
		return pe.Err
	}
	return e.Err
}

// Conflict is a target that exists already, waiting for Queue.Resolve.
type Conflict struct {
	Src, Dst           string
	SrcEntry, DstEntry vfs.Entry
}

// Resolution answers a Conflict. Policy must not be Ask; All applies it to
// all further conflicts of the job.
type Resolution struct {
	Policy Policy
	All    bool
}

// Failure is an error waiting for Queue.Answer (Spec.AskErrors).
type Failure struct {
	Error
	CanRetry bool // the operation can be repeated
	// NoSkip: the entry cannot be skipped (a bulk rename is all or
	// nothing); not retrying means cancelling, which restores the names.
	NoSkip bool
	// CanElevate: the error is a missing right and the rest of the job can
	// run elevated (RetryElevated).
	CanElevate bool
	// CanForce: the step can be done all the same (Force): an Undo of
	// an entry changed since the job, replacing a target that may be the
	// source itself (ErrMaybeSame).
	CanForce bool
	// CanDelete: the entry cannot go to the recycle bin (ErrNoBin,
	// winpath.ErrInexact, InsideError), but be deleted permanently (DeletePermanently);
	// CanDeleteAll: more such entries follow (DeleteAll).
	CanDelete, CanDeleteAll bool
	// ElevateErr is why the last RetryElevated failed (the UAC prompt was
	// declined, say); nil if it was not tried.
	ElevateErr error
}

// ErrorAction answers a Failure.
type ErrorAction uint8

const (
	Retry         ErrorAction = iota // try again (only if CanRetry)
	SkipError                        // go on with the next entry
	SkipAllErrors                    // and collect further errors without asking
	// RetryElevated runs the rest of the job elevated, beginning with the
	// failed step (only if CanElevate).
	RetryElevated
	Force             // do the step all the same (only if CanForce)
	DeletePermanently // instead of recycling (only if CanDelete)
	DeleteAll         // and all further ones without asking (only if CanDeleteAll)
)

// Info is a snapshot of a job.
type Info struct {
	ID       int
	Spec     Spec
	State    State
	Scanning bool // the sources are still being counted

	Files, FilesDone int64 // files and links; folders are not counted
	Bytes, BytesDone int64
	Current          string // entry being worked on
	// CurrentDone of CurrentSize bytes of Current are done (files only).
	CurrentSize, CurrentDone int64
	Rate                     float64 // bytes per second, smoothed

	Errors   []Error // shared by the snapshots: read only
	Conflict *Conflict
	Failure  *Failure
	// Results are the new top-level entries, e.g. to select them; Touched
	// the folders whose contents changed; Undo takes back what the job did
	// (UndoSpec); Moved the folders (and folder links) that are gone from Src
	// and now at Dst, in the order they went. Unlike a step of Undo, Moved
	// has no folder whose source stayed, and has those merged into another
	// one; a bulk rename has only the steps (UndoRename). They are empty
	// until the job ended, and then shared by all snapshots: read only.
	Results []string
	Touched []string
	Undo    []UndoStep
	Moved   []Item
	Started time.Time // queued
	Running time.Time // began to run (zero while waiting)
	// Lane is the target volume a copy waits for or runs on; jobs of one
	// lane run one after another.
	Lane string
	// Queued is the place (1 first) on the waiting list of the lane; 0
	// while not waiting there.
	Queued int
	// DriveBusy: the job runs but waits for a volume that other jobs use
	// (the parallel operations per volume are limited, Config.Slots).
	DriveBusy bool
	// SystemBusy: the job has been waiting for the system for a while (a
	// move into the recycle bin without progress, a shortcut).
	SystemBusy bool
	// Paused: Queue.Pause holds the job. One that waits for its lane stays
	// Waiting and holds as soon as it begins (State Paused).
	Paused bool
	// Cancelling: the job was cancelled but has not ended yet; the file
	// system may take a while to give up the file being copied.
	Cancelling bool
	Ended      time.Time
	// History is the rate in bytes per second while running, one value per
	// HistoryStep, oldest first: the last HistoryMax values.
	History []float32
	// Elevated: the job runs elevated since a RetryElevated.
	Elevated bool
	// RetryOf is the job whose failed steps this one repeats
	// (Queue.RetryFailed), the first one if that was a retry itself; 0: none.
	// RetryAll: nothing else is left of it. It was not cancelled, nor was a
	// retry before this one, and each of their errors could be repeated.
	RetryOf  int
	RetryAll bool
}

// Progress is the share done in [0, 1], by bytes where known.
func (i *Info) Progress() float64 {
	switch {
	case i.State == Done:
		return 1
	case i.Bytes > 0:
		return min(float64(i.BytesDone)/float64(i.Bytes), 1)
	case i.Files > 0:
		return min(float64(i.FilesDone)/float64(i.Files), 1)
	}
	return 0
}

// roots are the folders the elevated helper may touch for the job. A Copy,
// Move or Delete gives its sources themselves (and the $I records of
// recycle bin items deleted), the target folder and the staging folder, a
// Move also its Origins themselves; a Grant and its Undo only the Place of the
// folder.
// Every other path of the spec comes with its folder (renames in place,
// temporary names next to a target, "Keep both" names, the $I records of
// a restore). The root of a drive or share is not added as such a folder,
// so that an entry right below it does not open the whole drive; only a
// Rename or BulkRename, whose new names lie next to the old ones, gets it.
// See also helperRoots.
//
// dirs are the folders the job works in, which may be links to them; entries are
// touched themselves (elevate.FixRoots).
func (s Spec) roots() (entries, dirs []string) {
	adder := func(out *[]string) func(string) {
		seen := map[string]bool{}
		return func(p string) {
			if p != "" && !seen[winpath.Key(p)] {
				seen[winpath.Key(p)] = true
				*out = append(*out, p)
			}
		}
	}
	add, addDir := adder(&entries), adder(&dirs)
	inFolder := func(p string) {
		if p == "" {
			return
		}
		add(p)
		dir := filepath.Dir(p)
		if dir == p {
			return // a root itself
		}
		if filepath.Dir(dir) != dir || s.Kind == Rename || s.Kind == BulkRename {
			addDir(dir)
		}
	}
	if s.Kind == Grant || s.Kind == Undo && len(s.Undo) > 0 && s.Undo[0].Op == UndoGrant {
		// Only where the folders really lay, not what their names lead to now.
		add(s.Place.Path)
		for _, u := range s.Undo {
			add(u.Rights.Place.Path)
		}
		return entries, nil
	}
	addDir(s.Dest)
	addDir(s.Staged)
	source := inFolder
	switch s.Kind {
	case Copy, Move, Delete:
		source = add
	case Undo:
		source = add // the steps below tell which folders above are needed
	}
	for _, p := range s.Sources {
		source(p)
		if s.Bin {
			add(binInfo(p))
		}
	}
	if s.Kind == Move {
		for _, p := range s.Origins {
			add(p) // removeOrigins
		}
	}
	for _, it := range s.Items {
		source(it.Src)
		inFolder(it.Dst)
	}
	for _, u := range s.Undo {
		inFolder(u.From)
		inFolder(u.To)
	}
	return entries, dirs
}

package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// jobTitle is the window title for job i, e.g. "PAUSED: (2%) Copying".
func jobTitle(i job.Info) string {
	//i18n:skip the name of the program
	return jobSummary(i) + " – DuxNav"
}

// jobSummary says what job i does and how far it is, e.g. "PAUSED: (2%) Copying".
func jobSummary(i job.Info) string {
	what, percent := jobGerund(i), int(100*i.Progress())
	switch {
	case failed(i):
		return i18n.Tf("ERRORS: %s", what)
	case i.Cancelling:
		return i18n.Tf("CANCELLING: (%d%%) %s", percent, what)
	case i.Conflict != nil || i.Failure != nil:
		return i18n.Tf("QUESTION: (%d%%) %s", percent, what)
	case i.Paused:
		return i18n.Tf("PAUSED: (%d%%) %s", percent, what)
	case i.State == job.Waiting:
		return i18n.Tf("QUEUED: (%d%%) %s", percent, what)
	}
	return i18n.Tf("percent\x04(%d%%) %s", percent, what) // some languages have a space before %
}

// jobGerund names what job i does, marked if it runs elevated.
func jobGerund(i job.Info) string {
	if i.Elevated {
		return i18n.Tf("%s (admin)", specGerund(i.Spec))
	}
	return specGerund(i.Spec)
}

// specGerund names what a job s does while it does it, or what it creates
// (jobKindName).
func specGerund(s job.Spec) string {
	switch s.Kind {
	case job.Copy:
		return i18n.T("Copying")
	case job.Move:
		return i18n.T("Moving")
	case job.Delete:
		return i18n.T("Deleting")
	case job.Recycle:
		return i18n.T("Recycling")
	case job.Undo:
		return i18n.T("Undoing")
	case job.Restore:
		return i18n.T("Restoring")
	case job.BulkRename:
		return i18n.T("Renaming")
	case job.Grant:
		return i18n.T("Granting access")
	}
	return jobKindName(s)
}

// jobFromTo describes the sources and the target of s; to is empty for
// jobs without a target.
func jobFromTo(s job.Spec) (from, to string) {
	switch n := len(s.Sources); {
	case n == 0:
	case s.Bin: // the $R names mean nothing to the user
		from = i18n.N(n, "%d item in Recycle Bin", "%d items in Recycle Bin", n)
	case n == 1:
		from = s.Sources[0]
	default:
		from = i18n.N(n, "%d item in %s", "%d items in %s", n, filepath.Dir(s.Sources[0]))
	}
	if changesAccess(s) {
		return from, "" // the folder itself
	}
	return from, s.Dest
}

// jobCount is the size of a queued job, e.g. "1 file (name)", "3 items";
// without the $R name of a recycle bin item.
func jobCount(s job.Spec) string {
	n := len(s.Sources)
	if n == 1 && !s.Bin {
		return i18n.Tf("1 item (%s)", filepath.Base(s.Sources[0]))
	}
	return i18n.N(n, "%d item", "%d items", n)
}

// queueCount is jobCount for a row of the Queue page, which also says that
// the job is paused.
func queueCount(i job.Info) string {
	if i.Paused {
		return i18n.Tf("%s · Paused", jobCount(i.Spec))
	}
	return jobCount(i.Spec)
}

// jobItems is the counter left of the overall bar, e.g. "3 / 40 items".
func jobItems(i job.Info) string {
	if i.Scanning {
		return i18n.N(int(i.Files), "%d / %d item…", "%d / %d items…", i.FilesDone, i.Files)
	}
	return i18n.N(int(i.Files), "%d / %d item", "%d / %d items", i.FilesDone, i.Files)
}

// jobTimes is "00:31 elapsed   05:56 remaining" (parts left out while
// unknown).
func jobTimes(i job.Info, now time.Time) string {
	var parts []string
	if !i.Running.IsZero() {
		parts = append(parts, i18n.Tf("%s elapsed", formatClock(jobEnd(i, now).Sub(i.Running))))
	}
	if d, ok := jobETA(i); ok && !i.Scanning && !i.DriveBusy && !i.Cancelling {
		parts = append(parts, i18n.Tf("%s remaining", formatClock(d)))
	}
	return strings.Join(parts, "     ")
}

// jobEnd is when job i ended, or now while it runs.
func jobEnd(i job.Info, now time.Time) time.Time {
	if i.State.Finished() && !i.Ended.IsZero() {
		return i.Ended
	}
	return now
}

// jobStateLine says what the job waits for, if anything, or how it ended.
func jobStateLine(i job.Info) string {
	errs := len(i.Errors)
	switch {
	case i.State == job.Cancelled && errs == 0:
		return i18n.T("Cancelled")
	case i.State == job.Cancelled:
		return i18n.N(errs, "Cancelled · %d error", "Cancelled · %d errors", errs)
	case i.State.Finished() && errs == 0:
		return i18n.T("Done")
	case i.State.Finished():
		return i18n.N(errs, "Finished with %d error", "Finished with %d errors", errs)
	case i.Cancelling:
		return i18n.T("Cancelling…")
	case i.Conflict != nil || i.Failure != nil:
		return i18n.T("Waiting for your answer")
	case i.Paused:
		return i18n.T("Paused")
	case i.State == job.Waiting && i.Lane != "":
		return i18n.T("Queued behind another job on the target drive")
	case i.State == job.Waiting:
		return i18n.T("Queued")
	case i.Scanning:
		return i18n.T("Counting files…")
	case i.DriveBusy:
		return i18n.T("Waiting for a drive another job is using")
	case i.SystemBusy:
		return i18n.T("Waiting for Windows…")
	}
	return "" // the rate is in the graph
}

// formatClock writes d as "mm:ss" or "h:mm:ss".
func formatClock(d time.Duration) string {
	s := max(int64(d.Round(time.Second)/time.Second), 0)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// textsWidth is the width of the widest of texts, e.g. of the labels in one
// column.
func textsWidth(gtx layout.Context, th *theme.Theme, texts ...string) int {
	w := 0
	for _, s := range texts {
		w = max(w, th.TextWidth(gtx, s))
	}
	return w
}

// canSkip reports whether Skip applies to job i: a copy or move with a
// file being copied.
func canSkip(i job.Info) bool {
	return (i.Spec.Kind == job.Copy || i.Spec.Kind == job.Move) &&
		(i.State == job.Running || i.State == job.Paused) && i.CurrentSize > 0 && !i.Cancelling
}

// canRetry reports whether job i has ended with errors that Retry failed
// can repeat.
func canRetry(i job.Info) bool {
	return i.State.Finished() && slices.ContainsFunc(i.Errors, func(e job.Error) bool { return e.Redo != nil })
}

// errorLine is the message of e in the error list.
func errorLine(e job.Error) string { return i18n.ErrText(e.Reason()) + errorNote(e) }

// errorNote is the addition to the message of e in the error list: whether
// it was skipped after asking and whether Retry failed leaves it out.
func errorNote(e job.Error) string {
	switch {
	case e.Asked && e.Redo == nil:
		return " " + i18n.T("(skipped, cannot retry)")
	case e.Asked:
		return " " + i18n.T("(skipped)")
	case e.Redo == nil:
		return " " + i18n.T("(cannot retry)")
	}
	return ""
}

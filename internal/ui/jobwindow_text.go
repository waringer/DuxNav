package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// jobTitle is the window title for job i, e.g. "PAUSED: (2%) Copying".
func jobTitle(i job.Info) string { return jobSummary(i) + " – DuxNav" }

// jobSummary says what job i does and how far it is, e.g. "PAUSED: (2%) Copying".
func jobSummary(i job.Info) string {
	prefix := ""
	switch {
	case failed(i):
		return "ERRORS: " + jobGerund(i)
	case i.Cancelling:
		prefix = "CANCELLING: "
	case i.Conflict != nil || i.Failure != nil:
		prefix = "QUESTION: "
	case i.Paused:
		prefix = "PAUSED: "
	case i.State == job.Waiting:
		prefix = "QUEUED: "
	}
	return fmt.Sprintf("%s(%d%%) %s", prefix, int(100*i.Progress()), jobGerund(i))
}

// jobGerund names what job i does, marked if it runs elevated.
func jobGerund(i job.Info) string {
	if i.Elevated {
		return kindGerund(i.Spec.Kind) + " (admin)"
	}
	return kindGerund(i.Spec.Kind)
}

func kindGerund(k job.Kind) string {
	switch k {
	case job.Copy:
		return "Copying"
	case job.Move:
		return "Moving"
	case job.Delete:
		return "Deleting"
	case job.Recycle:
		return "Recycling"
	case job.Undo:
		return "Undoing"
	case job.Restore:
		return "Restoring"
	case job.BulkRename:
		return "Renaming"
	case job.Grant:
		return "Granting access"
	}
	return k.String()
}

// jobFromTo describes the sources and the target of s; to is empty for
// jobs without a target.
func jobFromTo(s job.Spec) (from, to string) {
	switch len(s.Sources) {
	case 0:
	case 1:
		if s.Bin { // the $R names mean nothing to the user
			from = "1 item in " + app.RecycleBinLabel
		} else {
			from = s.Sources[0]
		}
	default:
		if s.Bin {
			from = fmt.Sprintf("%d items in %s", len(s.Sources), app.RecycleBinLabel)
		} else {
			from = fmt.Sprintf("%d items in %s", len(s.Sources), filepath.Dir(s.Sources[0]))
		}
	}
	if changesAccess(s) {
		return from, "" // the folder itself
	}
	return from, s.Dest
}

// jobCount is the size of a queued job, e.g. "1 file (name)", "3 items";
// without the $R name of a recycle bin item.
func jobCount(s job.Spec) string {
	switch {
	case len(s.Sources) == 1 && s.Bin:
		return "1 item"
	case len(s.Sources) == 1:
		return "1 item (" + filepath.Base(s.Sources[0]) + ")"
	}
	return fmt.Sprintf("%d items", len(s.Sources))
}

// queueCount is jobCount for a row of the Queue page, which also says that
// the job is paused.
func queueCount(i job.Info) string {
	if i.Paused {
		return jobCount(i.Spec) + " · Paused"
	}
	return jobCount(i.Spec)
}

// jobItems is the counter left of the overall bar, e.g. "3 / 40 items".
func jobItems(i job.Info) string {
	if i.Scanning {
		return fmt.Sprintf("%d / %d items…", i.FilesDone, i.Files)
	}
	return fmt.Sprintf("%d / %d items", i.FilesDone, i.Files)
}

// jobTimes is "00:31 elapsed   05:56 remaining" (parts left out while
// unknown).
func jobTimes(i job.Info, now time.Time) string {
	var parts []string
	if !i.Running.IsZero() {
		parts = append(parts, formatClock(jobEnd(i, now).Sub(i.Running))+" elapsed")
	}
	if d, ok := jobETA(i); ok && !i.Scanning && !i.DriveBusy && !i.Cancelling {
		parts = append(parts, formatClock(d)+" remaining")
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
	switch {
	case i.State.Finished() && len(i.Errors) == 0:
		return strings.ToUpper(i.State.String()[:1]) + i.State.String()[1:]
	case i.State.Finished():
		errs := "1 error"
		if len(i.Errors) != 1 {
			errs = fmt.Sprintf("%d errors", len(i.Errors))
		}
		if i.State == job.Cancelled {
			return "Cancelled · " + errs
		}
		return "Finished with " + errs
	case i.Cancelling:
		return "Cancelling…"
	case i.Conflict != nil || i.Failure != nil:
		return "Waiting for your answer"
	case i.Paused:
		return "Paused"
	case i.State == job.Waiting && i.Lane != "":
		return "Queued behind another job on the target drive"
	case i.State == job.Waiting:
		return "Queued"
	case i.Scanning:
		return "Counting files…"
	case i.DriveBusy:
		return "Waiting for a drive another job is using"
	case i.SystemBusy:
		return "Waiting for Windows…"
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

// jobLabelWidth is the width of the label column ("From:", "Recycle:").
func jobLabelWidth(gtx layout.Context, th *theme.Theme) int {
	return th.TextWidth(gtx, "Recycle:")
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

// errorNote is the addition to the message of e in the error list: whether
// it was skipped after asking and whether Retry failed leaves it out.
func errorNote(e job.Error) string {
	var notes []string
	if e.Asked {
		notes = append(notes, "skipped")
	}
	if e.Redo == nil {
		notes = append(notes, "cannot retry")
	}
	if len(notes) == 0 {
		return ""
	}
	return " (" + strings.Join(notes, ", ") + ")"
}

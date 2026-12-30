package app

import (
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The groups by date, newest first: calendar days, weeks from Monday on,
// months and years. An entry is in the first one that holds it.
const (
	stepFuture = iota // from tomorrow on
	stepToday
	stepYesterday
	stepThisWeek
	stepLastWeek
	stepThisMonth
	stepLastMonth
	stepThisYear
	stepLastYear
	stepOlder
	stepNoDate
)

var dateLabels = [...]i18n.Msg{
	stepFuture:    "Future",
	stepToday:     "Today",
	stepYesterday: "Yesterday",
	stepThisWeek:  "Earlier this week",
	stepLastWeek:  "Last week",
	stepThisMonth: "Earlier this month",
	stepLastMonth: "Last month",
	stepThisYear:  "Earlier this year",
	stepLastYear:  "Last year",
	stepOlder:     "Older",
	stepNoDate:    "No date",
}

// dateSteps are the groups by date as of one day: from when on (unix
// seconds) each one up to stepLastYear is.
type dateSteps [stepOlder]int64

// newDateSteps returns the groups as of the day of now, in its time zone.
func newDateSteps(now time.Time) *dateSteps {
	today := startOfDay(now)
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	y, m, _ := today.Date()
	first := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, today.Location()) }
	var d dateSteps
	for i, t := range [...]time.Time{
		stepFuture:    today.AddDate(0, 0, 1),
		stepToday:     today,
		stepYesterday: today.AddDate(0, 0, -1),
		stepThisWeek:  monday,
		stepLastWeek:  monday.AddDate(0, 0, -7),
		stepThisMonth: first(y, m),
		stepLastMonth: first(y, m-1),
		stepThisYear:  first(y, time.January),
		stepLastYear:  first(y-1, time.January),
	} {
		d[i] = t.Unix()
	}
	return &d
}

// of returns the group of a time.
func (d *dateSteps) of(unix int64) int {
	if unix <= 0 {
		return stepNoDate // as FormatTime
	}
	for i, from := range d {
		if unix >= from {
			return i
		}
	}
	return stepOlder
}

// hold reports whether now is on the day of d.
func (d *dateSteps) hold(now int64) bool { return d[stepToday] <= now && now < d[stepFuture] }

// isDate reports whether the column of k holds times.
func isDate(k SortKey) bool { return k == ByModified || k == ByCreated || k == ByDeleted }

// dateOf is the time of e in the date column of k.
func dateOf(e *vfs.Entry, k SortKey) int64 {
	switch k {
	case ByCreated:
		return e.Created
	case ByDeleted:
		return Deleted(e)
	}
	return e.ModTime
}

// GroupedByDate reports whether the rows are grouped by date, so that the
// groups change at midnight (Update sorts anew then).
func (l *Lister) GroupedByDate() bool { return l.orderSpec().dates != nil }

// updateDates sorts anew if the groups by date are those of another day.
func (l *Lister) updateDates() {
	if l.dates == nil || l.dates.hold(filterNow()) || l.Banding() { // not under a rubber band
		return
	}
	l.dates = nil
	if l.GroupedByDate() {
		l.setSortSpec(l.Sort)
	}
}

package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestDateSteps (L1b2): the groups by date are calendar days, weeks from
// Monday on, months and years; the narrowest one holds a date.
func TestDateSteps(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ now, date, want string }{
		// A Wednesday.
		{"2026-06-17 15:00:00", "2026-06-18 00:00:00", "Future"},
		{"2026-06-17 15:00:00", "2026-06-17 23:59:59", "Today"}, // later today
		{"2026-06-17 15:00:00", "2026-06-17 00:00:00", "Today"},
		{"2026-06-17 15:00:00", "2026-06-16 23:59:59", "Yesterday"},
		{"2026-06-17 15:00:00", "2026-06-15 00:00:00", "Earlier this week"},
		{"2026-06-17 15:00:00", "2026-06-14 23:59:59", "Last week"},
		{"2026-06-17 15:00:00", "2026-06-08 00:00:00", "Last week"},
		{"2026-06-17 15:00:00", "2026-06-07 23:59:59", "Earlier this month"},
		{"2026-06-17 15:00:00", "2026-06-01 00:00:00", "Earlier this month"},
		{"2026-06-17 15:00:00", "2026-05-31 23:59:59", "Last month"},
		{"2026-06-17 15:00:00", "2026-04-30 23:59:59", "Earlier this year"},
		{"2026-06-17 15:00:00", "2026-01-01 00:00:00", "Earlier this year"},
		{"2026-06-17 15:00:00", "2025-12-31 23:59:59", "Last year"},
		{"2026-06-17 15:00:00", "2024-12-31 23:59:59", "Older"},
		// A Monday: yesterday is in the last week, a Sunday in this one.
		{"2026-06-15 00:00:00", "2026-06-14 12:00:00", "Yesterday"},
		{"2026-06-15 00:00:00", "2026-06-13 12:00:00", "Last week"},
		{"2026-06-14 12:00:00", "2026-06-08 12:00:00", "Earlier this week"},
		// The first day of a year: a Thursday.
		{"2026-01-01 08:00:00", "2025-12-31 12:00:00", "Yesterday"},
		{"2026-01-01 08:00:00", "2025-12-29 12:00:00", "Earlier this week"},
		{"2026-01-01 08:00:00", "2025-12-22 12:00:00", "Last week"},
		{"2026-01-01 08:00:00", "2025-12-21 12:00:00", "Last month"},
		{"2026-01-01 08:00:00", "2025-11-30 12:00:00", "Last year"},
		// The end of a month longer than the one before.
		{"2026-03-31 12:00:00", "2026-02-28 12:00:00", "Last month"},
		{"2026-03-31 12:00:00", "2026-01-31 12:00:00", "Earlier this year"},
	} {
		if got := dateLabels[newDateSteps(at(c.now)).of(at(c.date).Unix())]; string(got) != c.want {
			t.Errorf("%s on %s: %s, want %s", c.date, c.now, got, c.want)
		}
	}
	if got := dateLabels[newDateSteps(at("2026-06-17 15:00:00")).of(0)]; got != "No date" {
		t.Errorf("no date: %s", got)
	}
}

// TestGroupsByDate: the newest group is first unless the first sort level
// is the column grouped by; folders are in the group of their date, before
// the files.
func TestGroupsByDate(t *testing.T) {
	now := time.Date(2026, 6, 17, 15, 0, 0, 0, time.Local)
	fixNow(t, now)
	days := func(n int) int64 { return now.AddDate(0, 0, -n).Unix() }
	es := []vfs.Entry{
		{Name: "a", ModTime: days(1), Created: days(400)}, {Name: "b", ModTime: days(0), Created: days(0)},
		{Name: "z", Attr: vfs.AttrDir, ModTime: days(1), Created: days(1)}, {Name: "c", ModTime: days(1) + 60}, {Name: "d"},
	}
	for i := range es {
		es[i].Ext = &vfs.EntryExt{Deleted: days(i)}
	}
	for _, c := range []struct {
		by   SortKey
		sort SortSpec
		want string
	}{
		{ByModified, SortSpec{}, "Today: b | Yesterday: z a c | No date: d"},
		{ByModified, SortSpec{Desc: true}, "Today: b | Yesterday: z c a | No date: d"},
		{ByModified, SortSpec{Key: ByModified, Desc: true}, "Today: b | Yesterday: z c a | No date: d"},
		{ByModified, SortSpec{Key: ByModified}, "No date: d | Yesterday: z a c | Today: b"},
		{ByCreated, SortSpec{}, "Today: b | Yesterday: z | Last year: a | No date: c d"},
		{ByDeleted, SortSpec{}, "Today: a | Yesterday: b | Earlier this week: z | Last week: c d"},
	} {
		l := newMemLister(append([]vfs.Entry(nil), es...))
		l.SetGroup(GroupBy(c.by))
		l.SetSortSpec(c.sort)
		if got := groupText(l); got != c.want {
			t.Errorf("group %d, sort %+v:\n%s\nwant\n%s", c.by, c.sort, got, c.want)
		}
	}
}

// TestGroupsMidnight: the groups by date follow the day, in small listings
// at once, in large ones by one sort in the background; the rest of the
// day nothing sorts again. Not grouped by date, midnight changes nothing.
func TestGroupsMidnight(t *testing.T) {
	now := time.Date(2026, 6, 17, 23, 59, 59, 0, time.Local)
	for _, n := range []int{10, syncSortLimit * 2} {
		fixNow(t, now)
		es := make([]vfs.Entry, n)
		for i := range es {
			es[i] = vfs.Entry{Name: fmt.Sprintf("%06d", i), ModTime: now.AddDate(0, 0, -i%2).Unix()}
		}
		l := newMemLister(es)
		waitView(t, l)
		l.SetGroup(GroupBy(ByModified))
		waitView(t, l)
		labels := func() string {
			var s string
			for _, g := range l.Groups() {
				s += fmt.Sprintf("%s %d;", g.Label, g.N)
			}
			return s
		}
		if want := fmt.Sprintf("Today %d;Yesterday %d;", n/2, n/2); labels() != want {
			t.Fatalf("before: %s, want %s", labels(), want)
		}
		seq := l.viewGen
		l.Update()
		if l.viewGen != seq {
			t.Fatal("sorted anew on the same day")
		}

		fixNow(t, now.Add(time.Second))
		l.Update()
		if l.viewGen != seq+1 || l.Sorting != (n > syncSortLimit) {
			t.Fatalf("after midnight: %d sorts, sorting %v", l.viewGen-seq, l.Sorting)
		}
		l.Update() // does not start over
		if l.viewGen != seq+1 {
			t.Fatal("sorted twice")
		}
		// Until the sort is done, new entries go into the groups shown.
		l.applyChanges([]watchItem{{name: "new", entry: vfs.Entry{Name: "new", ModTime: now.Unix() + 1}, exists: true}})
		if l.Sorting {
			checkGroups(t, "sorting", l, 3) // Future, Today, Yesterday of the old day
		}
		waitView(t, l)
		checkGroups(t, "after midnight", l, 3)
		if want := fmt.Sprintf("Today 1;Yesterday %d;Earlier this week %d;", n/2, n/2); labels() != want {
			t.Fatalf("after: %s, want %s", labels(), want)
		}

		// List shows no groups, and so does not care.
		l.SetView(ViewList)
		waitView(t, l)
		seq = l.viewGen
		fixNow(t, now.AddDate(0, 0, 2))
		l.Update()
		if l.viewGen != seq || l.GroupedByDate() {
			t.Fatal("List sorted anew at midnight")
		}
		l.SetView(ViewDetails)
		waitView(t, l)
		if want := fmt.Sprintf("Yesterday 1;Earlier this week %d;", n); labels() != want {
			t.Fatalf("Details two days later: %s, want %s", labels(), want)
		}
	}
}

package app

import (
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin also where the system has no zone data
)

// FormatTimeAt counts calendar days in the zone of now, also across the
// change to and from daylight saving time; future times and older ones show
// the date.
func TestFormatTimeAt(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, loc) }
	for _, tc := range []struct {
		t, now time.Time
		want   string
	}{
		{at(2026, 12, 4, 0, 0), at(2026, 12, 4, 14, 3), "Today 00:00"},
		{at(2026, 12, 4, 14, 3), at(2026, 12, 4, 14, 3), "Today 14:03"},
		{at(2026, 12, 3, 23, 59), at(2026, 12, 4, 0, 1), "Yesterday 23:59"},
		{at(2026, 12, 3, 0, 0), at(2026, 12, 4, 23, 59), "Yesterday 00:00"},
		{at(2026, 12, 2, 18, 40), at(2026, 12, 4, 0, 0), "2 days ago 18:40"},
		{at(2026, 12, 1, 23, 59), at(2026, 12, 4, 0, 0), "01.12.2026 23:59"},
		{at(2026, 12, 4, 14, 4), at(2026, 12, 4, 14, 3), "04.12.2026 14:04"}, // future
		{at(2027, 1, 1, 0, 0), at(2026, 12, 31, 23, 0), "01.01.2027 00:00"},
		{at(2026, 12, 31, 22, 0), at(2027, 1, 1, 0, 30), "Yesterday 22:00"},
		// Summer time starts on 29 March 2026: 23 hours that day.
		{at(2026, 3, 28, 0, 30), at(2026, 3, 30, 0, 10), "2 days ago 00:30"},
		{at(2026, 3, 29, 0, 30), at(2026, 3, 30, 0, 10), "Yesterday 00:30"},
		// It ends on 25 October 2026: 25 hours that day.
		{at(2026, 10, 25, 0, 30), at(2026, 10, 26, 23, 50), "Yesterday 00:30"},
		{at(2026, 10, 24, 23, 30), at(2026, 10, 26, 23, 50), "2 days ago 23:30"},
		{at(2026, 10, 25, 23, 30), at(2026, 10, 26, 0, 10), "Yesterday 23:30"},
	} {
		if got := FormatTimeAt(tc.t.Unix(), tc.now, true); got != tc.want {
			t.Errorf("%v at %v: %q, want %q", tc.t, tc.now, got, tc.want)
		}
		if got, want := FormatTimeAt(tc.t.Unix(), tc.now, false), tc.t.Format("02.01.2006 15:04"); got != want {
			t.Errorf("%v not relative: %q, want %q", tc.t, got, want)
		}
	}
	now := at(2026, 12, 4, 12, 0)
	if FormatTimeAt(0, now, true) != "" || FormatTimeAt(-1, now, false) != "" {
		t.Error("no time")
	}
	// Without relative it is FormatTime (local time).
	if u := now.Unix(); FormatTimeAt(u, time.Now(), false) != FormatTime(u) {
		t.Errorf("local: %q, %q", FormatTimeAt(u, time.Now(), false), FormatTime(u))
	}
}

func TestNextMidnight(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ now, want time.Time }{
		{time.Date(2026, 12, 4, 14, 3, 0, 0, loc), time.Date(2026, 12, 5, 0, 0, 0, 0, loc)},
		{time.Date(2026, 12, 31, 23, 59, 59, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc)},
		{time.Date(2026, 3, 29, 1, 0, 0, 0, loc), time.Date(2026, 3, 30, 0, 0, 0, 0, loc)},
		{time.Date(2026, 10, 25, 0, 0, 0, 0, loc), time.Date(2026, 10, 26, 0, 0, 0, 0, loc)},
	} {
		if got := NextMidnight(tc.now); !got.Equal(tc.want) {
			t.Errorf("after %v: %v, want %v", tc.now, got, tc.want)
		}
	}
}

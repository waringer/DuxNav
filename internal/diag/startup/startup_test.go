package startup

import (
	"testing"
	"time"
)

// Each mark shows the time since the one before, the first since the
// start, in the order recorded; the total runs to the last mark.
func TestReport(t *testing.T) {
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	ms := []mark{
		{"main", start.Add(420 * time.Millisecond)},
		{"ui.New", start.Add(800 * time.Millisecond)},
		{"window", start.Add(1500*time.Millisecond + 400*time.Microsecond)},
	}
	want := "startup: main 420ms, ui.New 380ms, window 700ms; total 1.5s"
	if got := report(start, ms); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := report(start, nil); got != "startup: no marks" {
		t.Fatalf("no marks: %q", got)
	}
}

// Report gives the line once; later marks and calls add nothing.
func TestReportOnce(t *testing.T) {
	mu.Lock()
	marks, reported = nil, false
	mu.Unlock()
	Mark("a")
	if r := Report(); r == "" || r == "startup: no marks" {
		t.Fatalf("first: %q", r)
	}
	Mark("b")
	if r := Report(); r != "" {
		t.Fatalf("second: %q", r)
	}
	if len(marks) != 1 {
		t.Fatalf("marks %v", marks)
	}
}

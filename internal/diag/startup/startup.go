// Package startup measures how long DuxNav takes from the start of the
// process to its first frame: Mark records points in time, Report makes
// one line of them for the log.
package startup

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// mark is a point of the start, named after what ended there.
type mark struct {
	name string
	at   time.Time
}

var (
	mu       sync.Mutex
	marks    []mark
	reported bool
)

// maxMarks bounds the marks: tests create many windows and never report.
const maxMarks = 32

// Mark records that the step name ended now. Once Report was called,
// marks are ignored.
func Mark(name string) {
	now := time.Now()
	mu.Lock()
	defer mu.Unlock()
	if !reported && len(marks) < maxMarks {
		marks = append(marks, mark{name, now})
	}
}

// Report returns the line of the marks, each with the time since the one
// before (the first since the process started), and the total; "" after
// the first call, so the start is reported once.
func Report() string {
	mu.Lock()
	defer mu.Unlock()
	if reported {
		return ""
	}
	reported = true
	return report(processStart(), marks)
}

// report formats marks after start.
func report(start time.Time, ms []mark) string {
	if len(ms) == 0 {
		return "startup: no marks"
	}
	var b strings.Builder
	b.WriteString("startup: ")
	prev := start
	for i, m := range ms {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %s", m.name, round(m.at.Sub(prev)))
		prev = m.at
	}
	fmt.Fprintf(&b, "; total %s", round(prev.Sub(start)))
	return b.String()
}

// round keeps a duration readable: milliseconds.
func round(d time.Duration) time.Duration {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Millisecond)
}

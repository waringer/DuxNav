// Package dlog writes the log of DuxNav at three levels: errors, notes
// (Normal) and debug lines. Lines are queued and written by a goroutine
// through the standard log package, so callers (also the UI thread) never
// wait for the disk; cmd/duxnav points log at duxnav.log.
package dlog

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Level says which lines are written.
type Level int32

const (
	// Errors: only errors.
	Errors Level = iota
	// Normal: errors, notes about what DuxNav set right itself, start and
	// end. The default.
	Normal
	// Debug: also traces (drag and drop, commands, jobs).
	Debug
)

// Levels are the names of the levels, by Level, as settings.json has them.
var Levels = [...]string{"errors", "normal", "debug"}

func (l Level) String() string {
	if l >= Errors && l <= Debug {
		return Levels[l]
	}
	return fmt.Sprintf("Level(%d)", int32(l))
}

// ParseLevel returns the level named s (Levels, any case); ok is false for
// an unknown name, the level is then Normal.
func ParseLevel(s string) (Level, bool) {
	for i, n := range Levels {
		if strings.EqualFold(s, n) {
			return Level(i), true
		}
	}
	return Normal, false
}

var level atomic.Int32

func init() {
	level.Store(int32(Normal))
	start() // the writer runs from the start: tests count goroutines
}

// SetLevel sets the level; it applies at once.
func SetLevel(l Level) { level.Store(int32(l)) }

// LevelOf returns the level set.
func LevelOf() Level { return Level(level.Load()) }

// Enabled reports whether lines of level l are written.
func Enabled(l Level) bool { return l <= LevelOf() }

// Errorf writes an error line; always.
func Errorf(format string, args ...any) { put(fmt.Sprintf(format, args...)) }

// Printf writes a note from level Normal on.
func Printf(format string, args ...any) {
	if Enabled(Normal) {
		put(fmt.Sprintf(format, args...))
	}
}

// Debugf writes a line at level Debug.
func Debugf(format string, args ...any) {
	if Enabled(Debug) {
		put(fmt.Sprintf(format, args...))
	}
}

// Tracef is Debugf for traces that repeat themselves, such as the states
// of a drag: a direct repeat of the last line of Tracef is left out.
func Tracef(format string, args ...any) {
	if !Enabled(Debug) {
		return
	}
	line := fmt.Sprintf(format, args...)
	lastMu.Lock()
	same := line == lastTrace
	lastTrace = line
	lastMu.Unlock()
	if !same {
		put(line)
	}
}

var (
	lastMu    sync.Mutex
	lastTrace string
)

// queueLen is how many lines wait at most; more are dropped.
const queueLen = 1024

var (
	queue   chan string
	dropped atomic.Int64
	queued  atomic.Int64 // lines put into the queue
	written atomic.Int64 // lines of the queue written
)

// put queues line for the writer; if the queue is full, it is dropped and
// counted.
func put(line string) {
	select {
	case queue <- line:
		queued.Add(1)
	default:
		dropped.Add(1)
	}
}

func start() {
	queue = make(chan string, queueLen)
	go func() {
		for line := range queue {
			log.Print(line)
			if len(queue) == 0 { // the lines dropped came after those queued
				if n := dropped.Swap(0); n > 0 {
					log.Printf("%d log lines dropped", n)
				}
			}
			written.Add(1)
		}
	}()
}

// Flush waits until the lines queued so far are written, at most timeout;
// it reports whether they are.
func Flush(timeout time.Duration) bool {
	target := queued.Load()
	end := time.Now().Add(timeout)
	for written.Load() < target {
		if time.Now().After(end) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
	return true
}

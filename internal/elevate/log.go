package elevate

import (
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

const (
	// maxLogMessage is the most bytes of one message, enough for a stack.
	maxLogMessage = 8 << 10
	// maxLogBytes is the most bytes of messages per logWindow, and of those
	// waiting to be sent.
	maxLogBytes = 64 << 10
	logWindow   = time.Minute
	// logFlushTimeout bounds the wait for queued lines before a lease ends.
	logFlushTimeout = 250 * time.Millisecond
)

// Log is the output of the standard log in the helper process: it carries the
// messages over the connection of ServeLog into the log of the main process,
// since an elevated process must not write files in a folder of the user.
// Write never waits; messages beyond the limits are dropped and counted.
type Log struct {
	wake chan struct{} // messages wait

	mu      sync.Mutex
	waiting []string
	bytes   int       // of waiting
	since   time.Time // begin of the window
	used    int       // bytes taken in the window
	dropped int       // not reported yet

	sendMu sync.Mutex // keeps the messages in order
}

// NewLog returns an empty log.
func NewLog() *Log { return &Log{wake: make(chan struct{}, 1)} }

// Write takes p as one message.
func (l *Log) Write(p []byte) (int, error) {
	msg := cutMessage(strings.TrimRight(string(p[:min(len(p), maxLogMessage+utf8.UTFMax)]), "\n"))
	size := len(msg) + 1
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.Sub(l.since) >= logWindow {
		l.since, l.used = now, 0
	}
	if l.used+size > maxLogBytes || l.bytes+size > maxLogBytes {
		l.dropped++
		return len(p), nil
	}
	l.noteDropped()
	l.waiting = append(l.waiting, msg)
	l.used += size
	l.bytes += size
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return len(p), nil
}

// noteDropped adds a message with the number of dropped ones; l.mu is held.
func (l *Log) noteDropped() {
	if l.dropped > 0 {
		l.waiting = append(l.waiting, fmt.Sprintf("%d log lines dropped", l.dropped))
		l.dropped = 0
	}
}

// send passes the waiting messages to reply; with all also the number of
// dropped ones not reported yet.
func (l *Log) send(reply func(response), all bool) {
	l.sendMu.Lock()
	defer l.sendMu.Unlock()
	l.mu.Lock()
	if all {
		l.noteDropped()
	}
	msgs := l.waiting
	l.waiting, l.bytes = nil, 0
	l.mu.Unlock()
	for _, m := range msgs {
		reply(response{Log: m})
	}
}

// run sends messages as they come until stop is closed.
func (l *Log) run(reply func(response), stop <-chan struct{}) {
	for {
		select {
		case <-l.wake:
			l.send(reply, false)
		case <-stop:
			return
		}
	}
}

// flush sends what was logged so far, also through dlog.
func (l *Log) flush(reply func(response)) {
	dlog.Flush(logFlushTimeout)
	l.send(reply, true)
}

// cutMessage shortens s to maxLogMessage bytes, at a rune.
func cutMessage(s string) string {
	if len(s) <= maxLogMessage {
		return s
	}
	const more = "…"
	n := maxLogMessage - len(more)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + more
}

// logPrefix marks the lines of the helper in the log of the main process.
const logPrefix = "helper: "

// logMessage writes a message of the helper into the log of this process. It
// does not wait. Each line gets the prefix, so that none looks like a line of
// this process.
func logMessage(msg string) {
	lines := strings.Split(cutMessage(msg), "\n")
	for i, s := range lines {
		lines[i] = logPrefix + strings.Map(func(r rune) rune {
			if r != '\t' && unicode.IsControl(r) {
				return '?'
			}
			return r
		}, s)
	}
	dlog.Errorf("%s", strings.Join(lines, "\n"))
}

package elevate

import (
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

// logBuffer is a log output that is safe for the writer of dlog.
type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

// text returns what was logged so far.
func (b *logBuffer) text(t *testing.T) string {
	t.Helper()
	if !dlog.Flush(5 * time.Second) {
		t.Error("the log was not written")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func captureLog(t *testing.T) *logBuffer {
	t.Helper()
	dlog.Flush(time.Second)
	b := &logBuffer{}
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(b)
	log.SetFlags(0)
	t.Cleanup(func() {
		dlog.Flush(time.Second)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return b
}

// sent returns the messages l sends now.
func sent(l *Log, all bool) (msgs []string) {
	l.send(func(r response) { msgs = append(msgs, r.Log) }, all)
	return msgs
}

// logPair is a client of ServeLog with the log lines.
func logPair(t *testing.T, lines *Log) *Client {
	t.Helper()
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() { defer close(served); serve(b, &recordFS{}, "", asNamed, lines); b.Close() }()
	c := NewClient(a)
	t.Cleanup(func() { c.Close(); <-served })
	return c
}

func TestLogLongMessage(t *testing.T) {
	l := NewLog()
	long := "x" + strings.Repeat("ä", maxLogMessage)
	if n, err := l.Write([]byte(long + "\n")); n != len(long)+1 || err != nil {
		t.Errorf("Write = %d, %v", n, err)
	}
	l.Write([]byte("short\n"))
	got := sent(l, false)
	if len(got) != 2 || got[1] != "short" {
		t.Fatalf("%d messages, want 2", len(got))
	}
	if m := got[0]; len(m) > maxLogMessage || len(m) < maxLogMessage-8 || !utf8.ValidString(m) || !strings.HasSuffix(m, "ä…") {
		t.Errorf("cut to %d bytes, end %q", len(m), m[len(m)-8:])
	}
}

// TestLogTooMany: beyond the limit messages are dropped, and their number is
// reported with the next one that has room or when a lease ends.
func TestLogTooMany(t *testing.T) {
	l := NewLog()
	line := []byte(strings.Repeat("x", 1023) + "\n")
	const fit = maxLogBytes / 1024
	for range fit + 5 {
		l.Write(line)
	}
	if got := sent(l, false); len(got) != fit {
		t.Errorf("%d messages, want %d", len(got), fit)
	}
	l.Write(line) // sent, but the window is still full
	if got := sent(l, false); len(got) != 0 {
		t.Errorf("%d messages in a full window", len(got))
	}
	if got := sent(l, true); len(got) != 1 || got[0] != "6 log lines dropped" {
		t.Errorf("at the end %q", got)
	}
	l.Write(line)
	l.since = time.Now().Add(-logWindow)
	l.Write([]byte("next\n"))
	if got := sent(l, true); len(got) != 2 || got[0] != "1 log lines dropped" || got[1] != "next" {
		t.Errorf("in the next window %q", got)
	}
	// Nobody takes them: also over many windows no more than the limit waits.
	for range 3 * fit {
		l.since = time.Time{}
		l.Write(line)
	}
	if got := sent(l, false); len(got) != fit {
		t.Errorf("%d messages waited, want %d", len(got), fit)
	}
}

// TestLogPrefix: no line of a message looks like one of the main process.
func TestLogPrefix(t *testing.T) {
	b := captureLog(t)
	logMessage("panic: x\n\tat y\r\x1b[1m\nDuxNav exits")
	if got, want := b.text(t), "helper: panic: x\nhelper: \tat y??[1m\nhelper: DuxNav exits\n"; got != want {
		t.Errorf("logged %q, want %q", got, want)
	}
}

// TestLogBeforeUnlease: what was logged before a lease ends is there once
// Close returned; the connection may end right after it.
func TestLogBeforeUnlease(t *testing.T) {
	b := captureLog(t)
	for i := range 50 {
		lines := NewLog()
		c := logPair(t, lines)
		l, err := c.Lease(FixRoots(nil, []string{testRoot}))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(lines, "last %d\n", i)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		c.Close()
		if want := fmt.Sprintf("helper: last %d\n", i); !strings.Contains(b.text(t), want) {
			t.Fatalf("%q is missing", want)
		}
	}
}

// TestLogDoesNotBlock: Write returns while nobody reads the connection, and
// calls are answered while messages keep coming.
func TestLogDoesNotBlock(t *testing.T) {
	captureLog(t)
	lines := NewLog()
	a, b := net.Pipe() // without a buffer: the first message blocks its sender
	served := make(chan struct{})
	go func() { defer close(served); serve(b, &recordFS{}, "", asNamed, lines) }()
	wrote := make(chan struct{})
	go func() {
		defer close(wrote)
		for range 10000 {
			io.WriteString(lines, "line\n")
		}
	}()
	select {
	case <-wrote:
	case <-time.After(5 * time.Second):
		t.Error("Write waits for the reader")
	}
	a.Close()
	b.Close()
	<-served

	lines = NewLog()
	c := logPair(t, lines)
	l, err := c.Lease(FixRoots(nil, []string{testRoot}))
	if err != nil {
		t.Fatal(err)
	}
	stop, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-stop:
				return
			default:
				io.WriteString(lines, "line\n")
			}
		}
	}()
	done := make(chan error, 1)
	go func() {
		for range 200 {
			if err := l.Mkdir(tp("d")); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the messages hold up the calls")
	}
	close(stop)
	<-ended
}

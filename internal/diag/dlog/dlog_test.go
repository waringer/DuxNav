package dlog

import (
	"bytes"
	"log"
	"strings"
	"sync"
	"testing"
	"time"
)

// buffer is a log output that is safe for the writer goroutine.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// capture points log at a buffer for the test, without time stamps.
func capture(t *testing.T) *buffer {
	t.Helper()
	Flush(time.Second)
	lastMu.Lock()
	lastTrace = "" // of an earlier run (-count)
	lastMu.Unlock()
	b := &buffer{}
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(b)
	log.SetFlags(0)
	old := LevelOf()
	t.Cleanup(func() {
		Flush(time.Second)
		log.SetOutput(out)
		log.SetFlags(flags)
		SetLevel(old)
	})
	return b
}

func TestLevels(t *testing.T) {
	for _, tc := range []struct {
		l    Level
		want string
	}{
		{Errors, "E\n"},
		{Normal, "E\nN\n"},
		{Debug, "E\nN\nD\n"},
	} {
		b := capture(t)
		SetLevel(tc.l)
		Errorf("E")
		Printf("N")
		Debugf("D")
		if !Flush(5 * time.Second) {
			t.Fatal("Flush timed out")
		}
		if got := b.String(); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.l, got, tc.want)
		}
	}
}

// TestTraceRepeats: Tracef leaves out a direct repeat, Debugf does not.
func TestTraceRepeats(t *testing.T) {
	b := capture(t)
	SetLevel(Debug)
	Tracef("a %d", 1)
	Tracef("a %d", 1)
	Tracef("b")
	Tracef("a %d", 1)
	Debugf("c")
	Debugf("c")
	Flush(5 * time.Second)
	if got := b.String(); got != "a 1\nb\na 1\nc\nc\n" {
		t.Fatalf("got %q", got)
	}
}

// blocker is a log output that waits until it is released.
type blocker struct {
	buffer
	release chan struct{}
	once    sync.Once
	started chan struct{}
}

func (b *blocker) Write(p []byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return b.buffer.Write(p)
}

// TestQueueFull: while the output hangs, callers do not wait; lines beyond
// the queue are dropped and counted.
func TestQueueFull(t *testing.T) {
	capture(t)
	b := &blocker{release: make(chan struct{}), started: make(chan struct{})}
	log.SetOutput(b)
	Errorf("first")
	<-b.started // the writer hangs in the first line
	done := make(chan struct{})
	go func() {
		for i := range queueLen + 10 {
			Errorf("line %d", i)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		close(b.release)
		t.Fatal("Errorf waits for the output")
	}
	if Flush(50 * time.Millisecond) {
		t.Fatal("Flush did not wait for the hanging output")
	}
	close(b.release)
	if !Flush(5 * time.Second) {
		t.Fatal("Flush timed out")
	}
	Errorf("after")
	Flush(5 * time.Second)
	s := b.String()
	if !strings.Contains(s, "10 log lines dropped\nafter\n") || strings.Count(s, "\n") != 1+queueLen+2 {
		t.Fatalf("lines %d, tail %q", strings.Count(s, "\n"), s[max(0, len(s)-80):])
	}
}

func TestParseLevel(t *testing.T) {
	for s, want := range map[string]Level{"errors": Errors, "Normal": Normal, "DEBUG": Debug} {
		if l, ok := ParseLevel(s); !ok || l != want {
			t.Errorf("ParseLevel(%q) = %v, %v", s, l, ok)
		}
	}
	if l, ok := ParseLevel("verbose"); ok || l != Normal {
		t.Errorf("ParseLevel(verbose) = %v, %v", l, ok)
	}
	if Debug.String() != "debug" {
		t.Errorf("Debug.String() = %q", Debug.String())
	}
}

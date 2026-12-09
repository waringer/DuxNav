package job

import (
	"bytes"
	"log"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

// syncBuffer is a log output the writer goroutine of dlog can use.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// TestJobLog: at log level Debug the start and the end of a job are in the
// log, at Normal neither.
func TestJobLog(t *testing.T) {
	dlog.Flush(time.Second)
	out, flags, level := log.Writer(), log.Flags(), dlog.LevelOf()
	t.Cleanup(func() {
		dlog.Flush(time.Second)
		log.SetOutput(out)
		log.SetFlags(flags)
		dlog.SetLevel(level)
	})
	b := &syncBuffer{}
	log.SetOutput(b)
	log.SetFlags(0)
	root := t.TempDir()
	q := newQueue(t, Config{})

	dlog.SetLevel(dlog.Normal)
	run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"quiet"}})
	time.Sleep(50 * time.Millisecond) // the end is logged after the state
	dlog.Flush(5 * time.Second)
	if s := b.String(); s != "" {
		t.Fatalf("Normal: %q", s)
	}

	dlog.SetLevel(dlog.Debug)
	i := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"one", "two"}})
	start := regexp.MustCompile(`(?m)^job \d+: ` + Mkdir.String() + `, 0 sources, 2 names -> ` + regexp.QuoteMeta(root) + `$`)
	end := regexp.MustCompile(`(?m)^job \d+: ` + i.State.String() + ` after \d+(\.\d+)?m?s, \d+ of \d+ files, 0 errors$`)
	deadline := time.Now().Add(5 * time.Second)
	for {
		dlog.Flush(5 * time.Second)
		s := b.String()
		if start.MatchString(s) && end.MatchString(s) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Debug: %q", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

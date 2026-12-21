//go:build windows

package instance

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStartForwards(t *testing.T) {
	key := fmt.Sprintf("test-%d", time.Now().UnixNano())
	got := make(chan Message, 4)
	s, fwd, err := Start(key, Message{}, func(m Message) { got <- m })
	if err != nil || fwd || s == nil {
		t.Fatalf("primary: %v %v %v", s, fwd, err)
	}
	// Later starts hand their paths over, also several in a row and as many
	// as a command line holds (F11e).
	long := `C:\` + strings.Repeat("&", 32000)
	for i, paths := range [][]string{{`C:\a`, `D:\b`}, nil, {`E:\c`}, {long}} {
		s2, fwd, err := Start(key, Message{Paths: paths}, func(Message) { t.Error("second primary") })
		if err != nil || !fwd || s2 != nil {
			t.Fatalf("start %d: %v %v %v", i, s2, fwd, err)
		}
		select {
		case m := <-got:
			if !slices.Equal(m.Paths, paths) {
				t.Fatalf("start %d: paths %v", i, m.Paths)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("start %d: message lost", i)
		}
	}
	// A quiet start (Windows at sign-in) arrives as quiet (W1c).
	if _, fwd, err := Start(key, Message{Quiet: true}, nil); err != nil || !fwd {
		t.Fatalf("quiet start: %v %v", fwd, err)
	}
	select {
	case m := <-got:
		if !m.Quiet || len(m.Paths) != 0 {
			t.Fatalf("quiet start: %+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("quiet start: message lost")
	}
	// Another key is independent (portable copy).
	other, fwd, err := Start(key+"-other", Message{}, func(Message) {})
	if err != nil || fwd {
		t.Fatalf("other key: %v %v", fwd, err)
	}
	other.Close()

	// After Close the next start is primary again.
	s.Close()
	s3, fwd, err := Start(key, Message{}, func(Message) {})
	if err != nil || fwd || s3 == nil {
		t.Fatalf("after close: %v %v", fwd, err)
	}
	s3.Close()
}

func TestStartUnreachable(t *testing.T) {
	key := fmt.Sprintf("test-busy-%d", time.Now().UnixNano())
	block := make(chan struct{})
	s, _, err := Start(key, Message{}, func(Message) { <-block })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	defer close(block)
	old := Timeout
	Timeout = 300 * time.Millisecond
	defer func() { Timeout = old }()
	if _, fwd, err := Start(key, Message{}, nil); fwd || err != ErrUnreachable {
		t.Fatalf("hung primary: %v %v", fwd, err)
	}
}

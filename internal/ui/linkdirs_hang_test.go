package ui

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// heldLinks replaces resolveLink: shortcuts in hold wait until released,
// the others point to the folder "dir of …" at once.
type heldLinks struct {
	mu    sync.Mutex
	hold  map[string]chan struct{}
	calls []string
	posts []func()
}

func holdLinks(t *testing.T, names ...string) *heldLinks {
	t.Helper()
	h := &heldLinks{hold: map[string]chan struct{}{}}
	for _, n := range names {
		h.hold[n] = make(chan struct{})
	}
	old, oldPatience := resolveLink, linkPatience
	if oldPatience != 5*time.Second {
		t.Errorf("patience %v", oldPatience)
	}
	t.Cleanup(func() {
		for n := range h.hold {
			h.release(n)
		}
		time.Sleep(20 * time.Millisecond)
		resolveLink, linkPatience = old, oldPatience
	})
	resolveLink = func(lnk string) app.LinkedTo {
		h.mu.Lock()
		h.calls = append(h.calls, lnk)
		c := h.hold[lnk]
		h.mu.Unlock()
		if c != nil {
			<-c
		}
		return app.LinkedTo{Dir: "dir of " + lnk}
	}
	return h
}

func (h *heldLinks) release(n string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.hold[n]; c != nil {
		close(c)
		delete(h.hold, n)
	}
}

func (h *heldLinks) called() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

func (h *heldLinks) post(f func()) {
	h.mu.Lock()
	h.posts = append(h.posts, f)
	h.mu.Unlock()
}

// until asks c for the shortcuts lnks, as frames of a drag do, until ok.
func (h *heldLinks) until(t *testing.T, c *linkDirs, lnks []string, what string, ok func(dirs []string) bool) {
	t.Helper()
	for t0 := time.Now(); ; time.Sleep(5 * time.Millisecond) {
		h.mu.Lock()
		fs := h.posts
		h.posts = nil
		h.mu.Unlock()
		for _, f := range fs {
			f()
		}
		dirs := make([]string, len(lnks))
		for i, l := range lnks {
			dirs[i] = c.dir(l, h.post)
		}
		if ok(dirs) {
			return
		}
		if time.Since(t0) > 3*time.Second {
			t.Fatalf("%s: %q, calls %q", what, dirs, h.called())
		}
	}
}

func (c *linkDirs) workers() int {
	c.pool.mu.Lock()
	defer c.pool.mu.Unlock()
	return c.pool.workers
}

// A shortcut that hangs holds up the others of its drag only for a while,
// and the next drag not at all; it is not asked again before it ended.
func TestLinkDirsHang(t *testing.T) {
	h := holdLinks(t, "bad")
	linkPatience = 200 * time.Millisecond
	var c linkDirs
	all := []string{"bad", "a", "b"}
	t0 := time.Now()
	h.until(t, &c, all, "replaced", func(d []string) bool { return d[1] == "dir of a" && d[2] == "dir of b" })
	if d := time.Since(t0); d < linkPatience {
		t.Errorf("another worker after %v", d)
	}
	linkPatience = time.Minute
	c.reset()
	h.until(t, &c, all, "next drag", func(d []string) bool { return d[1] != "" && d[2] != "" })
	if got := h.called(); !slices.Equal(got, []string{"bad", "a", "b", "a", "b"}) {
		t.Fatalf("calls %q", got)
	}
	// Once it ended, it is asked again and known.
	h.release("bad")
	h.until(t, &c, all, "recovered", func(d []string) bool { return d[0] == "dir of bad" })
	c.reset()
	h.until(t, &c, nil, "workers", func([]string) bool { return c.workers() == 0 })
}

// At the end of a drag its worker ends: nothing more of it is resolved.
func TestLinkDirsReset(t *testing.T) {
	h := holdLinks(t, "slow")
	linkPatience = time.Minute
	var c linkDirs
	h.until(t, &c, []string{"slow", "a"}, "asked", func([]string) bool { return len(h.called()) == 1 })
	c.reset()
	// The next drag has a worker of its own at once.
	h.until(t, &c, []string{"b"}, "next drag", func(d []string) bool { return d[0] == "dir of b" })
	h.release("slow")
	h.until(t, &c, nil, "workers", func([]string) bool { return c.workers() == 0 })
	if got := h.called(); !slices.Equal(got, []string{"slow", "b"}) {
		t.Fatalf("calls %q", got)
	}
}

// There are at most maxLinkWorkers; the rest goes on as soon as one ends,
// also in a later drag.
func TestLinkDirsLimit(t *testing.T) {
	var bad []string
	for i := range maxLinkWorkers {
		bad = append(bad, fmt.Sprint("bad", i))
	}
	h := holdLinks(t, bad...)
	linkPatience = 50 * time.Millisecond
	var c linkDirs
	all := append(slices.Clone(bad), "a")
	h.until(t, &c, all, "all hang", func([]string) bool { return len(h.called()) == maxLinkWorkers })
	if maxLinkWorkers != 4 {
		t.Errorf("limit %d", maxLinkWorkers)
	}
	time.Sleep(5 * linkPatience)
	h.until(t, &c, all, "", func([]string) bool { return true })
	if got := h.called(); !slices.Equal(got, bad) || c.workers() != maxLinkWorkers {
		t.Fatalf("calls %q, %d workers", got, c.workers())
	}
	h.release("bad0")
	h.until(t, &c, all, "goes on", func(d []string) bool { return d[0] == "dir of bad0" && d[len(d)-1] == "dir of a" })
	c.reset()
	h.until(t, &c, []string{"b"}, "next drag", func(d []string) bool { return d[0] == "dir of b" })
	for _, b := range bad {
		h.release(b)
	}
	h.until(t, &c, nil, "workers", func([]string) bool { return c.workers() == 0 })
}

// All workers hang in an earlier drag: the next one starts when one ends.
func TestLinkDirsLimitNextDrag(t *testing.T) {
	var bad []string
	for i := range maxLinkWorkers {
		bad = append(bad, fmt.Sprint("bad", i))
	}
	h := holdLinks(t, bad...)
	linkPatience = 50 * time.Millisecond
	var c linkDirs
	h.until(t, &c, bad, "all hang", func([]string) bool { return len(h.called()) == maxLinkWorkers })
	c.reset()
	h.until(t, &c, []string{"b"}, "asked", func([]string) bool { return true })
	time.Sleep(3 * linkPatience)
	if n := len(h.called()); n != maxLinkWorkers {
		t.Fatalf("%d calls", n)
	}
	h.release("bad2")
	h.until(t, &c, []string{"b"}, "next drag", func(d []string) bool { return d[0] == "dir of b" })
}

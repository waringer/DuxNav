package app

import (
	"strings"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// fakeRealCase answers RealCase from a table and records its calls.
type fakeRealCase struct {
	mu    sync.Mutex
	paths map[string]string // lower case path → answer
	calls []string
}

func (f *fakeRealCase) realCase(p string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, p)
	if r, ok := f.paths[strings.ToLower(p)]; ok {
		return r
	}
	return p
}

func (f *fakeRealCase) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// After loading, the lister shows the path in the case of the system;
// cursor and selection stay.
func TestRealCasePath(t *testing.T) {
	if !foldsCase {
		t.Skip("names differing in case are the same entry on Windows only")
	}
	root := makeTree(t, 3)
	h := newHarness(t)
	l := h.l
	shown := strings.ToUpper(root) // stands for the stored case
	f := &fakeRealCase{paths: map[string]string{strings.ToLower(root): shown}}
	l.realCase = f.realCase
	l.Navigate(strings.ToLower(root))
	h.settle(t)
	if l.Path != shown {
		t.Fatalf("path %q, want %q", l.Path, shown)
	}

	// A reload that corrects the case again keeps cursor and selection.
	f.paths[strings.ToLower(root)] = root
	l.Click(1, false, false)
	l.Refresh()
	h.settle(t)
	if l.Path != root || !l.IsSelected(1) || l.Cursor != 1 {
		t.Errorf("after refresh: path %q, cursor %d, selected %v", l.Path, l.Cursor, l.IsSelected(1))
	}
}

// An answer that differs in more than the case is ignored, and pseudo
// locations are not asked.
func TestRealCaseOnlyCase(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	f := &fakeRealCase{paths: map[string]string{strings.ToLower(root): root + "-other"}}
	l.realCase = f.realCase
	l.Navigate(strings.ToLower(root))
	h.settle(t)
	if l.Path != strings.ToLower(root) {
		t.Errorf("path %q, want it as typed", l.Path)
	}
	l.drivesFor = func() []platform.Drive { return nil }
	l.Navigate(ThisPC)
	h.settle(t)
	for _, c := range f.called() {
		if c == ThisPC {
			t.Errorf("RealCase asked for %q", c)
		}
	}
}

package app

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
)

// blockReadLink replaces readLink by one that waits until the returned
// release is called and then names target. release is also called at the
// end of the test.
func blockReadLink(t *testing.T, target string) (release func()) {
	t.Helper()
	ch := make(chan struct{})
	var once sync.Once
	release = func() { once.Do(func() { close(ch) }) }
	old := readLink
	readLink = func(string) (string, error) {
		<-ch
		return target, nil
	}
	t.Cleanup(func() {
		release()
		readLink = old
	})
	return release
}

// returnsWhile runs f (the UI goroutine's work) and fails if it does not
// return in time: it waited for the disk.
func returnsWhile(t *testing.T, what string, release func(), f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		release()
		<-done
		t.Fatalf("%s waited for the disk on the UI goroutine", what)
	}
}

// The message of a folder that cannot be listed is made by the loader:
// Update does not wait for readLink (a broken link on a slow drive).
func TestListerErrorMessageInBackground(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	missing := filepath.Join(root, "missing")
	release := blockReadLink(t, `X:\target`)
	l.Navigate(missing)
	returnsWhile(t, "Lister.Update", release, func() {
		for range 20 {
			l.Update()
			time.Sleep(5 * time.Millisecond)
		}
	})
	if !l.Loading {
		t.Fatal("the load finished without the message")
	}
	release()
	h.settle(t)
	if !l.Missing || l.Path != missing || l.BrokenLink != `X:\target` || l.Message != "" {
		t.Fatalf("missing %v, path %q, broken link %q, message %q", l.Missing, l.Path, l.BrokenLink, l.Message)
	}
}

// Likewise for a folder of the tree.
func TestTreeErrorMessageInBackground(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	tr, wait := newTestTree(t, []string{GroupKnown}, []platform.KnownFolder{{Name: "Gone", Path: missing}})
	n := tr.Node(1)
	release := blockReadLink(t, `X:\target`)
	tr.Expand(n)
	returnsWhile(t, "Tree.Update", release, func() {
		for range 20 {
			tr.Update()
			time.Sleep(5 * time.Millisecond)
		}
	})
	if n.Loaded {
		t.Fatal("the listing finished without the message")
	}
	release()
	wait("listing", func() bool { return n.Loaded })
	if !strings.Contains(n.Err, missing) || !strings.Contains(n.Err, `X:\target`) {
		t.Fatalf("message %q", n.Err)
	}
}

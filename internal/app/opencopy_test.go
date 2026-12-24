package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// adminFiles is adminTree opened as admin; got gets the files opened there.
func adminFiles(t *testing.T) (h *harness, home, sub string, got *[]AdminFile) {
	t.Helper()
	h, _, home, sub, _ = adminTree(t)
	got = new([]AdminFile)
	h.l.OpenAdminFile = func(f AdminFile) { *got = append(*got, f) }
	h.l.RetryAsAdmin()
	h.settle(t)
	wantAdmin(t, h.l, sub, 2)
	return h, home, sub, got
}

// Files of a folder opened as admin go to OpenAdminFile, its folders are
// entered and files elsewhere opened as ever.
func TestActivateAdmin(t *testing.T) {
	r := recordOpens(t)
	h, home, sub, got := adminFiles(t)
	l := h.l
	l.Activate(l.IndexOf("y.txt"))
	if len(*got) != 1 || (*got)[0].Path != filepath.Join(sub, "y.txt") || (*got)[0].Entry.Name != "y.txt" || (*got)[0].FS == nil {
		t.Fatalf("got %+v", *got)
	}
	l.Activate(l.IndexOf("deep"))
	h.settle(t)
	wantAdmin(t, l, filepath.Join(sub, "deep"), 1)
	l.Navigate(home)
	h.settle(t)
	l.Activate(l.IndexOf("x.txt"))
	r.answer <- nil
	h.waitFor(t, "opened", l.noneOpening)
	if len(*got) != 1 || !slices.Equal(r.opened(), []string{filepath.Join(home, "x.txt")}) {
		t.Errorf("%d as admin, opened %q", len(*got), r.opened())
	}
}

// OpenCopy opens what makeCopy made, tells how far it is and takes a file
// once.
func TestOpenCopyOpens(t *testing.T) {
	r := recordOpens(t)
	h, _, _, got := adminFiles(t)
	l := h.l
	y := l.IndexOf("y.txt")
	l.Activate(y)
	f := (*got)[0]
	f.Entry.Size = 100
	at, finish := make(chan struct{}), make(chan struct{})
	l.OpenCopy(f, func(_ context.Context, progress func(int64)) (string, error) {
		progress(40)
		close(at)
		<-finish
		return "copy.txt", nil
	})
	<-at
	if done, total, ok := l.Copying(); done != 40 || total != 100 || !ok {
		t.Errorf("copying %d of %d, %v", done, total, ok)
	}
	if p, _, ok := l.Unopened(); !ok || p != f.Path {
		t.Errorf("unopened %q", p)
	}
	l.Activate(y) // again, meanwhile
	l.OpenCopy(f, func(context.Context, func(int64)) (string, error) { t.Error("copied twice"); return "", nil })
	if len(*got) != 1 {
		t.Error("asked twice")
	}
	close(finish)
	h.waitFor(t, "the system", func() bool { return len(r.opened()) == 1 })
	if _, _, ok := l.Copying(); ok || l.noneOpening() {
		t.Error("still copying, or opened already")
	}
	r.answer <- nil
	h.waitFor(t, "opened", l.noneOpening)
	if !slices.Equal(r.opened(), []string{"copy.txt"}) || l.Message != "" {
		t.Errorf("opened %q, message %q", r.opened(), l.Message)
	}
}

// Errors are reported; a copy given up because the tab left is not, nor
// opened.
func TestOpenCopyEnds(t *testing.T) {
	r := recordOpens(t)
	run := func(t *testing.T, end func(h *harness, home string), ret error) (*Lister, error) {
		h, home, _, got := adminFiles(t)
		h.l.Activate(h.l.IndexOf("y.txt"))
		at := make(chan error, 1)
		h.l.OpenCopy((*got)[0], func(ctx context.Context, _ func(int64)) (string, error) {
			if end != nil {
				<-ctx.Done()
			}
			at <- ctx.Err()
			return "copy.txt", ret
		})
		if end != nil {
			end(h, home)
		}
		err := <-at
		h.waitFor(t, "the end", h.l.noneOpening)
		h.l.Update()
		return h.l, err
	}
	if l, _ := run(t, nil, errors.New("locked")); l.Message != "Cannot open y.txt: locked" {
		t.Errorf("failed: message %q", l.Message)
	}
	if l, _ := run(t, nil, context.Canceled); l.Message != "" {
		t.Errorf("on exit: message %q", l.Message)
	}
	leave := func(h *harness, home string) { h.l.Navigate(home); h.settle(t) }
	for _, ret := range []error{nil, ErrAdminEnded} {
		if l, err := run(t, leave, ret); err == nil || l.Message != "" {
			t.Errorf("tab left, copy %v: message %q, ctx %v", ret, l.Message, err)
		}
	}
	if l, err := run(t, func(h *harness, _ string) { h.l.Close() }, nil); err == nil || l.Message != "" {
		t.Errorf("tab closed: message %q, ctx %v", l.Message, err)
	}
	// The helper ended: that is the reason, not the tab.
	ended := func(h *harness, _ string) {
		h.l.grant.fs = errListFS{h.l.grant.fs.(denyFS), ErrAdminEnded}
		h.l.Refresh()
		h.settle(t)
	}
	if l, _ := run(t, ended, context.Canceled); !strings.Contains(l.Message, ErrAdminEnded.Error()) {
		t.Errorf("helper ended: message %q", l.Message)
	}
	if got := r.opened(); len(got) > 0 {
		t.Errorf("opened %q", got)
	}
}

package app

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// denyFS is a fake tree whose folders in deny may not be listed, like the
// compatibility junctions of a Windows profile.
type denyFS struct {
	dirs map[string][]vfs.Entry
	deny map[string]bool
}

func (f denyFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if f.deny[dir] {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	es, ok := f.dirs[dir]
	if !ok {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
	}
	out(es)
	return nil
}

func (f denyFS) Stat(dir, name string) (vfs.Entry, error) {
	for _, e := range f.dirs[dir] {
		if e.Name == name {
			return e, nil
		}
	}
	return vfs.Entry{}, os.ErrNotExist
}

// fakeLinks replaces readLink by the links in m (path → target).
func fakeLinks(t *testing.T, m map[string]string) {
	t.Helper()
	readLinkHook.use(t, func(p string) (string, error) {
		if target, ok := m[p]; ok {
			return target, nil
		}
		return "", os.ErrInvalid
	})
}

// newDenyHarness is a harness over f that has opened home.
func newDenyHarness(t *testing.T, f denyFS, home string) *harness {
	t.Helper()
	h := &harness{dirty: make(chan struct{}, 1)}
	h.l = NewLister(f, h.wake)
	h.l.diskFree = func(string) (uint64, uint64, error) { return 0, 0, nil }
	h.l.Navigate(home)
	h.settle(t)
	if h.l.Path != home {
		t.Fatalf("home: path %q message %q", h.l.Path, h.l.Message)
	}
	return h
}

// A folder link that may not be listed opens its target: the path is the
// target's, and Back returns to the folder before.
func TestListerFollowsDeniedLink(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	link := filepath.Join(home, "link")
	link2 := filepath.Join(home, "link2")
	target := filepath.Join(root, "target")
	rel := filepath.Join(home, "rel")
	f := denyFS{
		dirs: map[string][]vfs.Entry{
			home:   {dirE("link"), dirE("link2"), dirE("rel")},
			target: {fileE("a.txt", 1), fileE("b.txt", 2)},
		},
		deny: map[string]bool{link: true, link2: true, rel: true},
	}
	fakeLinks(t, map[string]string{
		link:  target,
		link2: link, // a chain: link2 → link → target
		rel:   filepath.Join("..", "target"),
	})
	for _, from := range []string{link, link2, rel} {
		h := newDenyHarness(t, f, home)
		l := h.l
		l.Navigate(from)
		h.settle(t)
		if l.Path != target || l.Message != "" || !slices.Equal(viewNames(l), []string{"a.txt", "b.txt"}) {
			t.Fatalf("%s: path %q message %q names %v", from, l.Path, l.Message, viewNames(l))
		}
		l.Back()
		h.settle(t)
		if l.Path != home {
			t.Fatalf("%s: back to %q", from, l.Path)
		}
	}
}

// A link whose target may not be listed either, a link to itself and a
// denied folder that is no link are shown as Denied, the first one with the
// path of the target; Back returns to the folder before.
func TestListerDeniedLinkFails(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	link := filepath.Join(home, "link")
	self := filepath.Join(home, "self")
	plain := filepath.Join(home, "plain")
	target := filepath.Join(root, "target")
	f := denyFS{
		dirs: map[string][]vfs.Entry{home: {dirE("link"), dirE("self"), dirE("plain")}},
		deny: map[string]bool{link: true, self: true, plain: true, target: true},
	}
	fakeLinks(t, map[string]string{link: target, self: self})
	for _, c := range []struct{ path, want, link string }{
		{link, target, link},
		{self, self, ""},
		{plain, plain, ""},
	} {
		h := newDenyHarness(t, f, home)
		l := h.l
		l.Navigate(c.path) // settle fails if the link to itself never ends
		h.settle(t)
		wantMissing(t, l, c.want)
		if !l.Denied || l.DeniedLink != c.link {
			t.Fatalf("%s: denied %v, link %q, want %q", c.path, l.Denied, l.DeniedLink, c.link)
		}
		l.Back()
		h.settle(t)
		if l.Path != home || l.Missing || l.Denied || l.DeniedLink != "" {
			t.Fatalf("%s: back to %q, missing %v, denied %v, link %q", c.path, l.Path, l.Missing, l.Denied, l.DeniedLink)
		}
	}
}

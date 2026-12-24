package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// linkFS reads a shortcut like the helper.
type linkFS struct {
	vfs.Provider
	size int
	zone string
	err  error
	hang chan struct{} // nil: none
}

func (f linkFS) ReadRange(_ string, off int64, n int) (vfs.FileRange, error) {
	if f.hang != nil {
		<-f.hang
	}
	rest := max(f.size-int(off), 0)
	return vfs.FileRange{Data: make([]byte, min(n, rest)), Size: int64(f.size)}, f.err
}

func (f linkFS) ReadZone(string) (vfs.FileRange, error) {
	return vfs.FileRange{Data: []byte(f.zone)}, nil
}

// linkStarts records what shortcuts start; they hold link.
type linkStarts struct {
	mu  sync.Mutex
	got []string
}

func (s *linkStarts) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

func recordLinks(t *testing.T, link platform.Link, ret error) *linkStarts {
	t.Helper()
	s := &linkStarts{}
	readLinkDataHook.use(t, func(b []byte) (platform.Link, error) {
		if len(b) == 0 {
			return platform.Link{}, errors.New("empty")
		}
		return link, nil
	})
	startLinkedHook.use(t, func(file, params, dir string, admin bool, owner uintptr) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got = append(s.got, fmt.Sprintf("%s|%s|%s|%v|%d", file, params, dir, admin, owner))
		return ret
	})
	return s
}

// A shortcut starts what it points to as it says; what cannot be followed is
// reported, declining the UAC prompt is not.
func TestOpenShortcutStarts(t *testing.T) {
	opens := recordOpens(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "app.exe")
	full := platform.Link{Target: prog, Args: `/x "a b"`, Dir: "work", Admin: true}
	for _, c := range []struct {
		name  string
		link  platform.Link
		fs    linkFS
		ret   error
		start string
		msg   string
	}{
		{"all", full, linkFS{size: 9}, nil, prog + `|/x "a b"|work|true|7`, ""},
		{"plain", platform.Link{Target: prog}, linkFS{size: maxShortcut}, nil, prog + "||" + platform.StartDir(prog) + "|false|7", ""},
		{"declined", full, linkFS{size: 9}, platform.ErrDeclined, prog + `|/x "a b"|work|true|7`, ""},
		{"start fails", full, linkFS{size: 9}, errors.New("broken"), prog + `|/x "a b"|work|true|7`, "broken"},
		{"no path", platform.Link{}, linkFS{size: 9}, nil, "", "does not point to a file or folder"},
		{"downloaded", full, linkFS{size: 9, zone: "ZoneId=3"}, nil, "", "downloaded from the internet"},
		{"too large", full, linkFS{size: maxShortcut + 1}, nil, "", "too large"},
		{"unreadable", full, linkFS{size: 9, err: errors.New("locked")}, nil, "", "locked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := recordLinks(t, c.link, c.ret)
			h, _, _, got := adminFiles(t)
			h.l.Activate(h.l.IndexOf("y.txt"))
			f := (*got)[0]
			f.FS = c.fs
			asked := make(chan func(), 1)
			h.l.OpenShortcut(f, 7, func(link platform.Link, start func()) {
				if link != c.link || !link.Admin {
					t.Errorf("asked about %+v, want %+v", link, c.link)
				}
				asked <- start
			})
			h.waitFor(t, "the end", h.l.noneOpening)
			var start func()
			select {
			case start = <-asked:
			default:
			}
			if (start != nil) != (c.link.Admin && c.start != "") {
				t.Fatalf("asked: %v", start != nil)
			}
			if start != nil {
				if len(s.calls()) > 0 {
					t.Errorf("started %q before the answer", s.calls())
				}
				start()
				h.waitFor(t, "the end of the start", h.l.noneOpening)
			}
			h.l.Update()
			var want []string
			if c.start != "" {
				want = []string{c.start}
			}
			if !slices.Equal(s.calls(), want) {
				t.Errorf("started %q, want %q", s.calls(), want)
			}
			if (c.msg == "") != (h.l.Message == "") || !strings.Contains(h.l.Message, c.msg) {
				t.Errorf("message %q, want %q", h.l.Message, c.msg)
			}
		})
	}
	if len(opens.opened()) > 0 {
		t.Errorf("opened %q", opens.opened())
	}
}

// A shortcut to a folder is followed in the tab, also a downloaded one.
func TestOpenShortcutFolder(t *testing.T) {
	dir := t.TempDir()
	s := recordLinks(t, platform.Link{Target: dir}, nil)
	h, _, _, got := adminFiles(t)
	h.l.Activate(h.l.IndexOf("y.txt"))
	f := (*got)[0]
	f.FS = linkFS{size: 9, zone: "ZoneId=3"}
	h.l.OpenShortcut(f, 0, notAsked(t))
	h.waitFor(t, "the folder", func() bool { return h.l.Path == dir })
	if len(s.calls()) > 0 {
		t.Errorf("started %q", s.calls())
	}
}

// Nothing starts when the tab left the folder meanwhile, nor after the
// helper did not answer in time.
func TestOpenShortcutEnds(t *testing.T) {
	for _, leave := range []bool{true, false} {
		s := recordLinks(t, platform.Link{Target: filepath.Join(t.TempDir(), "app.exe")}, nil)
		h, home, _, got := adminFiles(t)
		h.l.Activate(h.l.IndexOf("y.txt"))
		f := (*got)[0]
		hang := make(chan struct{})
		f.FS = linkFS{size: 9, hang: hang}
		want := ""
		if leave {
			h.l.OpenShortcut(f, 0, notAsked(t))
			h.l.OpenShortcut(f, 0, notAsked(t)) // again, meanwhile: nothing
			h.l.Navigate(home)
			h.settle(t)
			if f.ctx.Err() != context.Canceled {
				t.Fatal("not left")
			}
			close(hang)
		} else {
			impatient(t, 50*time.Millisecond)
			h.l.OpenShortcut(f, 0, notAsked(t))
			want = "Cannot open y.txt: " + ErrNotResponding.Error()
		}
		h.waitFor(t, "the end", h.l.noneOpening)
		h.l.Update()
		if !leave {
			close(hang)
			time.Sleep(50 * time.Millisecond)
		}
		if len(s.calls()) > 0 || h.l.Message != want {
			t.Errorf("left %v: started %q, message %q", leave, s.calls(), h.l.Message)
		}
	}
}

func notAsked(t *testing.T) func(platform.Link, func()) {
	return func(link platform.Link, _ func()) { t.Errorf("asked about %+v", link) }
}

// The answer comes after the tab left the folder: nothing starts.
func TestOpenShortcutAnsweredLate(t *testing.T) {
	s := recordLinks(t, platform.Link{Target: filepath.Join(t.TempDir(), "app.exe"), Admin: true}, nil)
	h, home, _, got := adminFiles(t)
	h.l.Activate(h.l.IndexOf("y.txt"))
	f := (*got)[0]
	f.FS = linkFS{size: 9}
	asked := make(chan func(), 1)
	h.l.OpenShortcut(f, 0, func(_ platform.Link, start func()) { asked <- start })
	start := <-asked
	h.waitFor(t, "the end", h.l.noneOpening)
	h.l.Navigate(home)
	h.settle(t)
	start()
	h.waitFor(t, "the end of the start", h.l.noneOpening)
	h.l.Update()
	if len(s.calls()) > 0 || h.l.Message != "" {
		t.Errorf("started %q, message %q", s.calls(), h.l.Message)
	}
}

// Copies of files opened as admin are off unless turned on.
func TestAdminCopiesDefault(t *testing.T) {
	if DefaultSettings().Lister.AdminCopies {
		t.Error("on")
	}
}

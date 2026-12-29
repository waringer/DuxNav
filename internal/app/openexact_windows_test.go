package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// exactDir returns a new folder and its long form, in which names may end
// with a dot; TempDir cannot remove these.
func exactDir(t *testing.T) (dir, long string) {
	t.Helper()
	dir = t.TempDir()
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	return dir, `\\?\` + dir + `\`
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// OpenPath never takes "x." for x: without an "x." it finds nothing.
func TestOpenPathExact(t *testing.T) {
	dir, long := exactDir(t)
	must(t,
		os.Mkdir(long+"a", 0o755), os.WriteFile(long+"a.", nil, 0o644),
		os.Mkdir(long+"b.", 0o755), os.WriteFile(long+"b", nil, 0o644),
		os.Mkdir(long+"dir", 0o755), os.WriteFile(long+"file", nil, 0o644))
	var opened string
	old := openFile
	t.Cleanup(func() { openFile = old })
	openFile = func(p string) error { opened = p; return nil }
	for _, c := range []struct{ name, dir, opened string }{
		{"a", "a", ""}, {"a.", "", "a."},
		{"b", "", "b"}, {"b.", "b.", ""},
		{"dir.", "", ""}, {"file.", "", ""}, {"file ", "", ""},
	} {
		found := c.dir != "" || c.opened != ""
		want := func(n string) string {
			if n == "" {
				return ""
			}
			return filepath.Join(dir, n)
		}
		opened = ""
		got, err := OpenPath(filepath.Join(dir, c.name), true)
		if found == errors.Is(err, fs.ErrNotExist) || got != want(c.dir) || opened != want(c.opened) {
			t.Errorf("%q: folder %q, opened %q, %v", c.name, got, opened, err)
		}
	}
}

// A junction "j." is asked for its own target, not for that of j.
func TestLinkTargetExact(t *testing.T) {
	dir, long := exactDir(t)
	gone, there := filepath.Join(dir, "gone"), filepath.Join(dir, "there")
	must(t, os.Mkdir(gone, 0o755), os.Mkdir(there, 0o755))
	fsys := local.FS{}
	must(t, fsys.Junction(there, filepath.Join(dir, "j")), fsys.Junction(gone, filepath.Join(dir, "j.")))
	must(t, testtemp.Remove(gone))
	if _, err := os.Lstat(long + "j."); err != nil {
		t.Fatal(err)
	}
	if err := linkTargetMissing(filepath.Join(dir, "j")); err != nil {
		t.Errorf("j: %v", err)
	}
	if err := linkTargetMissing(filepath.Join(dir, "j.")); err == nil || !strings.Contains(err.Error(), gone) {
		t.Errorf("j.: %v", err)
	}
	if got, err := readLink(filepath.Join(dir, "j.")); err != nil || got != gone {
		t.Errorf("readLink = %q, %v", got, err)
	}
	if _, err := OpenPath(filepath.Join(dir, "j."), false); err == nil || !strings.Contains(err.Error(), gone) {
		t.Errorf("OpenPath: %v", err)
	}
}

// A shortcut to a folder still leads there.
func TestLinkedDirPlain(t *testing.T) {
	dir := t.TempDir()
	lnk := filepath.Join(dir, "l.lnk")
	must(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755), platform.CreateLink(t.Context(), lnk, filepath.Join(dir, "sub")))
	if got, err := linkedDir(lnk); err != nil || !strings.EqualFold(got, filepath.Join(dir, "sub")) {
		t.Errorf("linkedDir = %q, %v", got, err)
	}
}

// A shortcut to "x.": the folder is entered, a target that is gone reported
// (the shell would open x). Files are left to platform.Open, which knows
// what the shell would take for another entry, as are other shortcuts to
// something gone.
func TestLinkedDirExact(t *testing.T) {
	dir, long := exactDir(t)
	must(t,
		os.Mkdir(long+"a", 0o755), os.Mkdir(long+"a.", 0o755),
		os.Mkdir(long+"b", 0o755), os.WriteFile(long+"b.", nil, 0o644),
		os.Mkdir(long+"c", 0o755),
		os.WriteFile(long+"l.lnk", nil, 0o644))
	oldTarget, oldOpen := linkTargetOf, openFile
	t.Cleanup(func() { linkTargetOf, openFile = oldTarget, oldOpen })
	var target, opened string
	linkTargetOf = func(string) (string, error) { return target, nil }
	openFile = func(p string) error { opened = p; return nil }
	lnk := filepath.Join(dir, "l.lnk")
	for _, c := range []struct{ name, dir, err, opened string }{
		{"a.", "a.", "", ""},
		{"b.", "", "", lnk},
		{"c.", "", `c. does not exist`, ""},
		{"gone", "", "", lnk},
	} {
		target, opened = filepath.Join(dir, c.name), ""
		want := ""
		if c.dir != "" {
			want = filepath.Join(dir, c.dir)
		}
		got, err := OpenPath(lnk, true)
		if got != want || opened != c.opened || (err != nil) != (c.err != "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("OpenPath to %q: folder %q, opened %q, %v", c.name, got, opened, err)
		}
		if got, err := beforeOpen(lnk, false); got != want || (err != nil) != (c.err != "") {
			t.Errorf("Activate to %q: folder %q, %v", c.name, got, err)
		}
	}
}

// A broken junction "j." is shown as Missing with its target, typed or
// activated; the lister does not turn to j beside it.
func TestListerBrokenLinkExact(t *testing.T) {
	dir, _ := exactDir(t)
	gone, there := filepath.Join(dir, "gone"), filepath.Join(dir, "there")
	must(t, os.Mkdir(gone, 0o755), os.Mkdir(there, 0o755))
	fsys := local.FS{}
	must(t, fsys.Junction(there, filepath.Join(dir, "j")), fsys.Junction(gone, filepath.Join(dir, "j.")))
	must(t, testtemp.Remove(gone))
	h := newHarness(t)
	l, link := h.l, filepath.Join(dir, "j.")
	for _, how := range []string{"typed", "activated"} {
		l.Navigate(dir)
		h.settle(t)
		if how == "typed" {
			l.Navigate(link)
		} else {
			l.Activate(l.IndexOf("j."))
		}
		h.settle(t)
		if !l.Missing || l.Path != link || !strings.Contains(l.BrokenLink, gone) {
			t.Errorf("%s: missing %v, path %q, broken link %q", how, l.Missing, l.Path, l.BrokenLink)
		}
	}
}

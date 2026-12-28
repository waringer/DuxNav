//go:build windows

package stage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// noLinks makes hard links fail for one test, as on a volume without them.
func noLinks(t *testing.T) {
	old := link
	link = func(string, string) error { return errors.New("no hard links here") }
	t.Cleanup(func() { link = old })
}

// TestStageCopyKeepsMeta: where a file cannot be linked, its copy keeps the
// other streams, the attributes and the write time, as an ordinary copy does
// (ChatGPT review 2026-12-26).
func TestStageCopyKeepsMeta(t *testing.T) {
	tmp := fakeTemp(t)
	noLinks(t)
	src := filepath.Join(tmp, "src")
	from := filepath.Join(src, "setup.exe")
	const zone = "[ZoneTransfer]\r\nZoneId=3\r\n"
	write(t, from, "data")
	write(t, from+":Zone.Identifier", zone)
	write(t, from+":other", "o")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(from, old, old); err != nil {
		t.Fatal(err)
	}
	const attrs = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM
	p, _ := windows.UTF16PtrFromString(from)
	if err := windows.SetFileAttributes(p, attrs); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) })

	staged, _, dir, err := Stage([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(staged[0], "setup.exe")
	for name, want := range map[string]string{to: "data", to + ":Zone.Identifier": zone, to + ":other": "o"} {
		if b, err := os.ReadFile(name); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v; want %q", filepath.Base(name), b, err, want)
		}
	}
	q, _ := windows.UTF16PtrFromString(to)
	if a, err := windows.GetFileAttributes(q); err != nil || a&attrs != attrs {
		t.Errorf("attributes %#x, %v; want %#x", a, err, attrs)
	}
	if fi, err := os.Stat(to); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("write time %v, %v; want %v", fi, err, old)
	}
	if err := Remove(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("staging folder stays: %v", err)
	}
}

// TestStageFolderAttributes: a staged folder has the attributes and times of
// the original, also one inside, and a read-only one can still be removed.
func TestStageFolderAttributes(t *testing.T) {
	tmp := fakeTemp(t)
	src := filepath.Join(tmp, "src")
	write(t, filepath.Join(src, "sub", "a.txt"), "a")
	const attrs = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	rels := []string{"sub", ""}
	for _, rel := range rels {
		d := filepath.Join(src, rel)
		if err := os.Chtimes(d, old, old); err != nil {
			t.Fatal(err)
		}
		p, _ := windows.UTF16PtrFromString(d)
		if err := windows.SetFileAttributes(p, attrs); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) })
	}

	staged, _, dir, err := Stage([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range rels {
		d := filepath.Join(staged[0], rel)
		p, _ := windows.UTF16PtrFromString(d)
		if a, err := windows.GetFileAttributes(p); err != nil || a&attrs != attrs {
			t.Errorf("%q: attributes %#x, %v; want %#x", rel, a, err, attrs)
		}
		if fi, err := os.Stat(d); err != nil || !fi.ModTime().Equal(old) {
			t.Errorf("%q: write time %v, %v; want %v", rel, fi, err, old)
		}
	}
	if err := Remove(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("staging folder stays: %v", err)
	}
}

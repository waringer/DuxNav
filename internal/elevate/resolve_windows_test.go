package elevate

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// linkedTo resolves the junctions given by their paths; paths with "missing"
// do not exist, those with "denied" cannot be seen.
func linkedTo(links map[string]string) resolver {
	return func(p string) (string, error) {
		n, _ := normalize(p)
		switch {
		case strings.Contains(n, "missing"):
			return "", fs.ErrNotExist
		case strings.Contains(n, "denied"):
			return "", fs.ErrPermission
		}
		for {
			moved := false
			for from, to := range links {
				if inRoots(n, []string{from}) {
					n, moved = to+n[len(from):], true
				}
			}
			if !moved {
				return n, nil
			}
		}
	}
}

var testLinks = map[string]string{
	`C:\j`:         `D:\real`,
	`D:\real\in\k`: `E:\deep`,
	`C:\share`:     `\\srv\sh\x`,
	`Z:\`:          `\\srv\sh\`,
	`C:\vol`:       `\\?\Volume{1}`,
}

// TestPlaces: paths of a lease are sent as where they lie; a root that is a
// link is the link itself unless the call goes through it.
func TestPlaces(t *testing.T) {
	m := locate([]string{
		`C:\j`, `C:\plain\a`, `C:\j\in\k\sub`, `\\?\C:\j\missing\deep`, `C:\j\denied\x`,
		`C:\share\f`, `Z:\f`, `C:\vol\f`, `\\srv\sh\y`,
	}, linkedTo(testLinks))
	for _, c := range []struct{ path, entry, through string }{
		{`C:\j`, `C:\j`, `D:\real`},
		{`c:\J\`, `c:\J\`, `D:\real`},
		{`C:\j\f.txt`, `D:\real\f.txt`, `D:\real\f.txt`},
		{`\\?\C:\J\f. `, `D:\real\f. `, `D:\real\f. `},
		{`C:/j/a/b`, `D:\real\a\b`, `D:\real\a\b`},
		{`C:\jx\f`, `C:\jx\f`, `C:\jx\f`},
		{`C:\plain\a\b`, `C:\plain\a\b`, `C:\plain\a\b`},
		// Above a root, and below a second junction on the way to one.
		{`C:\j\in`, `D:\real\in`, `D:\real\in`},
		{`C:\j\in\k`, `D:\real\in\k`, `E:\deep`},
		{`C:\j\in\k\sub\f`, `E:\deep\sub\f`, `E:\deep\sub\f`},
		// What this process cannot resolve stays below what it can.
		{`C:\j\missing\deep\f`, `D:\real\missing\deep\f`, `D:\real\missing\deep\f`},
		{`C:\j\denied\x`, `D:\real\denied\x`, `D:\real\denied\x`},
		// Not from a drive to a share or to a form the helper refuses.
		{`C:\share\f\g`, `C:\share\f\g`, `C:\share\f\g`},
		{`Z:\f`, `Z:\f`, `Z:\f`},
		{`C:\vol\f`, `C:\vol\f`, `C:\vol\f`},
		{`\\srv\sh\y\f`, `\\srv\sh\y\f`, `\\srv\sh\y\f`},
		// Forms the helper refuses reach it as they are.
		{`C:\j\..\x`, `C:\j\..\x`, `C:\j\..\x`},
		{`rel`, `rel`, `rel`},
	} {
		if got := m.real(c.path, false); got != c.entry {
			t.Errorf("entry %s = %s, want %s", c.path, got, c.entry)
		}
		if got := m.real(c.path, true); got != c.through {
			t.Errorf("through %s = %s, want %s", c.path, got, c.through)
		}
	}
	if got, want := m.roots([]string{`C:\j`, `C:\plain\a`, `C:\j\in\k\sub`}),
		[]string{`C:\j`, `C:\plain\a`, `C:\j\in\k\sub`, `D:\real`, `E:\deep\sub`}; !slices.Equal(got, want) {
		t.Errorf("roots %q, want %q", got, want)
	}
}

// TestFixRoots: an entry is not followed, nor is what lies below it, also where
// it is on the way to another; a folder is.
func TestFixRoots(t *testing.T) {
	links := map[string]string{`C:\j`: `D:\real`, `C:\e`: `D:\e`, `C:\up`: `D:\up`, `D:\up\k`: `E:\k`}
	entries := []string{`C:\e`, `C:\up\k`, `C:\up\k\f`, `C:\up\k\d\g`, `C:\j`, `c:\E`, `C:\missing\m`}
	r := fixRoots(entries, []string{`C:\j`}, linkedTo(links))
	links[`C:\up`], links[`C:\missing`], links[`C:\e`] = `F:\evil`, `F:\evil`, `F:\evil` // later
	for _, c := range []struct{ path, entry, through string }{
		{`C:\j`, `C:\j`, `D:\real`},
		{`C:\j\a`, `D:\real\a`, `D:\real\a`},
		{`C:\e`, `C:\e`, `C:\e`},
		{`C:\e\a`, `C:\e\a`, `C:\e\a`},
		{`C:\up`, `C:\up`, `D:\up`},
		{`C:\up\k`, `D:\up\k`, `D:\up\k`},
		{`C:\up\k\x`, `D:\up\k\x`, `D:\up\k\x`}, // below the entry
		{`C:\up\k\f`, `E:\k\f`, `E:\k\f`},
		{`C:\up\k\f\x`, `E:\k\f\x`, `E:\k\f\x`},
		{`C:\up\k\d\g`, `E:\k\d\g`, `E:\k\d\g`},
		{`C:\missing\m\x`, `C:\missing\m\x`, `C:\missing\m\x`},
	} {
		if got := r.At(c.path); got != c.entry {
			t.Errorf("entry %s = %s, want %s", c.path, got, c.entry)
		}
		if got := r.at.real(c.path, true); got != c.through {
			t.Errorf("through %s = %s, want %s", c.path, got, c.through)
		}
	}
	if want := []string{`C:\j`, `C:\e`, `C:\up\k`, `C:\up\k\f`, `C:\up\k\d\g`, `C:\missing\m`}; !slices.Equal(r.Names(), want) {
		t.Errorf("names %q, want %q", r.Names(), want)
	}
	if got := r.With(`C:\j\new`); len(got.Names()) != 7 || len(r.Names()) != 6 || got.At(`C:\j\new\a`) != `D:\real\new\a` {
		t.Errorf("With: %q", got.Names())
	}
	if got := (Roots{}).At(`C:\j\a`); got != `C:\j\a` {
		t.Errorf("without roots: %s", got)
	}
}

// TestPlacesOf: links on the way to an entry are resolved, not the entry.
func TestPlacesOf(t *testing.T) {
	in := []string{`C:\j`, `C:\j\a`, `C:\j\in\k`, `C:\j\in\k\b`, `C:\plain`, `C:\share\f`, `Z:\f`, `C:\`, `rel`}
	want := []string{`C:\j`, `D:\real\a`, `D:\real\in\k`, `E:\deep\b`, `C:\plain`, `C:\share\f`, `Z:\f`, `C:\`, `rel`}
	if got := placesOf(in, linkedTo(testLinks)); !slices.Equal(got, want) {
		t.Errorf("placesOf = %q, want %q", got, want)
	}
}

// TestRemoveUnchecked: a file system that cannot check the place deletes
// nothing in the helper.
func TestRemoveUnchecked(t *testing.T) {
	a, b := net.Pipe()
	go Serve(b, struct{ FS }{local.FS{}}, "")
	c := NewClient(a)
	defer c.Close()
	f := t.TempDir() + `\f`
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := c.Lease(FixRoots(nil, []string{f}))
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{l.Remove(f), l.RemoveExact(f)} {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%v, want ErrUnsupported", err)
		}
	}
	if _, err := os.Stat(f); err != nil {
		t.Error(err)
	}
}

// TestResolveRequest: the paths a call touches are resolved, not the targets
// of links or a SID, and those of the caller are left alone.
func TestResolveRequest(t *testing.T) {
	m := locate([]string{`C:\j`}, linkedTo(testLinks))
	for _, c := range []struct{ in, want request }{
		{request{Op: opRemove, Path: `C:\j`}, request{Path: `C:\j`}},
		{request{Op: opRemove, Path: `C:\j\a`}, request{Path: `D:\real\a`}},
		{request{Op: opRemove, Path: `C:\j\a`, Flag: true}, request{Path: `C:\j\a`}},
		{request{Op: opList, Path: `C:\j`}, request{Path: `D:\real`}},
		{request{Op: opStat, Path: `C:\j`}, request{Path: `C:\j`}},
		{request{Op: opStat, Path: `C:\`, Path2: "j"}, request{Path: `C:\`, Path2: "j"}},
		{request{Op: opStat, Path: `C:\j`, Path2: "a"}, request{Path: `D:\real`, Path2: "a"}},
		{request{Op: opStat, Path: `C:\j`, Path2: `..\a`}, request{Path: `C:\j`, Path2: `..\a`}},
		{request{Op: opRename, Path: `C:\j\a`, Path2: `C:\j\b`}, request{Path: `D:\real\a`, Path2: `D:\real\b`}},
		{request{Op: opCopyFile, Path: `C:\j`, Path2: `C:\j`}, request{Path: `C:\j`, Path2: `D:\real`}},
		{request{Op: opSymlink, Path: `C:\j\a`, Path2: `C:\j\b`}, request{Path: `C:\j\a`, Path2: `D:\real\b`}},
		{request{Op: opJunction, Path: `C:\j\a`, Path2: `C:\j\b`}, request{Path: `C:\j\a`, Path2: `D:\real\b`}},
		// The user agreed to this place, not to where it leads by now.
		{request{Op: opGrantRead, Path: `C:\j`, Path2: "S-1-1-0"}, request{Path: `C:\j`, Path2: "S-1-1-0"}},
		{request{Op: opGrantRead, Path: `C:\j\a`}, request{Path: `C:\j\a`}},
		{request{Op: opRights, Path: `C:\j\a`}, request{Path: `C:\j\a`}},
		{request{Op: opSetRights, Path: `C:\j\a`}, request{Path: `C:\j\a`}},
	} {
		r := c.in
		m.resolve(&r)
		if r.Path != c.want.Path || r.Path2 != c.want.Path2 {
			t.Errorf("%d %s, %s: %s, %s, want %s, %s", c.in.Op, c.in.Path, c.in.Path2, r.Path, r.Path2, c.want.Path, c.want.Path2)
		}
	}
	paths := []string{`C:\j\a`, `C:\x`}
	r := request{Op: opRecycle, Paths: paths}
	m.resolve(&r)
	if !slices.Equal(r.Paths, []string{`D:\real\a`, `C:\x`}) || paths[0] != `C:\j\a` {
		t.Errorf("recycle %q, caller %q", r.Paths, paths)
	}
}

// answerFS fails with the paths it got and recycles what it is told to.
type answerFS struct{ recordFS }

func (*answerFS) Rename(a, b string) error {
	return &os.LinkError{Op: "rename", Old: a, New: b, Err: fs.ErrPermission}
}
func (*answerFS) Stat(dir, name string) (vfs.Entry, error) {
	return vfs.Entry{}, &fs.PathError{Op: "stat", Path: dir + `\` + name, Err: fs.ErrNotExist}
}
func (*answerFS) Recycle(_ context.Context, paths []string, _ uintptr, done func(orig, bin string)) error {
	for _, p := range paths {
		done(p, `D:\$Recycle.Bin\x`)
	}
	return &fs.PathError{Op: "recycle", Path: paths[0] + `\in`, Err: fs.ErrPermission}
}

// TestAnswersNamePathsOfCaller: errors and recycled entries come back with the
// paths the caller used, which a job compares with its own.
func TestAnswersNamePathsOfCaller(t *testing.T) {
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() { defer close(served); serve(b, &answerFS{}, "", asNamed, nil); b.Close() }()
	c := NewClient(a)
	defer func() { c.Close(); <-served }()
	l, err := c.Lease(fixRoots(nil, []string{`C:\j`}, linkedTo(testLinks)))
	if err != nil {
		t.Fatal(err)
	}
	var le *os.LinkError
	if err := l.Rename(`C:\j\a`, `C:\j\b`); !errors.As(err, &le) || le.Old != `C:\j\a` || le.New != `C:\j\b` {
		t.Errorf("Rename = %v", err)
	}
	var pe *fs.PathError
	if _, err := l.Stat(`C:\j`, "a"); !errors.As(err, &pe) || pe.Path != `C:\j\a` {
		t.Errorf("Stat = %v", err)
	}
	var gone []string
	err = l.Recycle(context.Background(), []string{`C:\J\a`, `C:\j\b`}, 0, func(orig, bin string) { gone = append(gone, orig) })
	if !slices.Equal(gone, []string{`C:\J\a`, `C:\j\b`}) {
		t.Errorf("recycled %q", gone)
	}
	if !errors.As(err, &pe) || pe.Path != `C:\J\a\in` {
		t.Errorf("Recycle = %v", err)
	}
}

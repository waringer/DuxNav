package elevate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// useGerman makes German the language of the interface, with one text of the
// system.
func useGerman(t *testing.T) {
	t.Helper()
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.SetSystemText(func(code uint32, tag string) string {
		if code == 32 && tag == "de" {
			return "wird verwendet"
		}
		return ""
	})
	i18n.Use(c)
	t.Cleanup(func() {
		i18n.Use(nil)
		i18n.SetSystemText(func(uint32, string) string { return "" })
	})
}

// TestWireErrText: errors of the helper come over the wire in English; the
// operation, the system error and fixed texts are translated all the same.
func TestWireErrText(t *testing.T) {
	useGerman(t)
	for _, c := range []struct {
		err  error
		want string
	}{
		{&fs.PathError{Op: "open", Path: "a", Err: syscall.Errno(32)}, "a kann nicht geöffnet werden: wird verwendet"},
		{&os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.Errno(32)}, "a kann nicht in b umbenannt werden: wird verwendet"},
		{&fs.PathError{Op: "remove", Path: "a", Err: fs.ErrPermission}, "a kann nicht gelöscht werden: Zugriff verweigert"},
		{winpath.ErrInexact, "die Windows-Shell kann keine Namen verwenden, die mit einem Punkt oder Leerzeichen enden"},
		{errors.New("made up"), "made up"},
	} {
		if got := i18n.ErrText(toWire(c.err).err()); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}

// TestWirePartsTranslated: errors keep how they are put together over a real
// connection, so that each part is translated.
func TestWirePartsTranslated(t *testing.T) {
	useGerman(t)
	x := tp("100%d")
	busy := syscall.Errno(32)
	for _, c := range []struct {
		err      error
		is       error
		en, want string // en "" is the text of err
	}{
		{i18n.Errorf("%w: %s leads to %s", ErrOutsideJob, x, "b"), ErrOutsideJob, "",
			"der Pfad gehört nicht zum Job: " + x + " führt nach b"},
		{&fs.PathError{Op: "recycle", Path: x, Err: winpath.ErrInexact}, nil, "",
			x + " kann nicht in den Papierkorb verschoben werden: die Windows-Shell kann keine Namen verwenden, die mit einem Punkt oder Leerzeichen enden"},
		{&fs.PathError{Op: "rights", Path: x, Err: errAccount}, nil, "", ""},
		{&os.LinkError{Op: "copy", Old: x, New: "b", Err: i18n.Errorf("data stream %s: %w", ":s", busy)}, busy, "",
			x + " kann nicht nach b kopiert werden: Datenstrom :s: wird verwendet"},
		{i18n.Errorf("cannot tell where %s leads: %w", x, &fs.PathError{Op: "open", Path: x, Err: fs.ErrPermission}), fs.ErrPermission, "",
			"es lässt sich nicht feststellen, wohin " + x + " führt: " + x + " kann nicht geöffnet werden: Zugriff verweigert"},
		{i18n.Errorf("%w: %w", ErrReadOnly, busy), busy, "", "der Admin-Helfer darf hier nur lesen: wird verwendet"},
		{&fs.PathError{Op: "open", Path: x, Err: platform.ErrNotThere}, platform.ErrNotThere, "", ""},
		// No string and no error: only the text, in English.
		{i18n.Errorf("too many access rights: %d", 7), nil, "", "too many access rights: 7"},
		{errInternal, nil, "", "interner Fehler im Admin-Helfer"},
	} {
		got := pair(t, errFS{err: c.err}).Remove(tp("x"))
		if got == nil || got.Error() != c.err.Error() {
			t.Errorf("%v: came as %v", c.err, got)
		}
		if c.is != nil && !errors.Is(got, c.is) {
			t.Errorf("%v: is no %v", got, c.is)
		}
		if s := i18n.ErrText(got); s != c.want && c.want != "" || s != i18n.ErrText(c.err) {
			t.Errorf("%v: %q, want %q", c.err, s, i18n.ErrText(c.err))
		}
	}
}

// TestWireIdentified: an error that only the wire gives its identity keeps
// its translation, and one around a PathError the paths.
func TestWireIdentified(t *testing.T) {
	useGerman(t)
	w := toWire(&fs.PathError{Op: "open", Path: "a", Err: syscall.Errno(32)})
	w.Kind = kindForeignLink
	err := w.err()
	var pe *fs.PathError
	if !errors.Is(err, ErrForeignLink) || !errors.Is(err, syscall.Errno(32)) || !errors.As(err, &pe) {
		t.Errorf("%v is no ErrForeignLink or lost its parts", err)
	}
	if got, want := i18n.ErrText(err), "a kann nicht geöffnet werden: wird verwendet"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	err = toWire(fmt.Errorf("odd: %w", &os.LinkError{Op: "copy", Old: "a", New: "b", Err: fs.ErrExist})).err()
	var le *os.LinkError
	if !errors.As(err, &le) || le.New != "b" || !errors.Is(err, fs.ErrExist) {
		t.Errorf("lost the paths: %v", err)
	}
}

// TestWireDepth: errors nested without end are cut off, not carried on.
func TestWireDepth(t *testing.T) {
	err := error(fs.ErrPermission)
	for range 1000 {
		err = i18n.Errorf("%w", err)
	}
	err = &fs.PathError{Op: "open", Path: "a", Err: err}
	n := 0
	for w := toWire(err); w != nil; n++ {
		if w.Err == nil && len(w.Args) > 0 {
			w = w.Args[0].Err
		} else {
			w = w.Err
		}
	}
	if n != maxWireDepth+1 {
		t.Errorf("%d levels, want %d", n, maxWireDepth+1)
	}
	if got := toWire(err).err(); !errors.Is(got, fs.ErrPermission) || !strings.Contains(got.Error(), "permission denied") {
		t.Errorf("came as %v", got)
	}
}

// TestWirePlain: a PathError arrives as one, as job.Error looks for it.
func TestWirePlain(t *testing.T) {
	for _, reason := range []error{fs.ErrPermission, syscall.Errno(32), platform.ErrNotThere, ErrOutsideJob} {
		if got, ok := toWire(&fs.PathError{Op: "open", Path: "a", Err: reason}).err().(*fs.PathError); !ok || got.Path != "a" {
			t.Errorf("%v: came as %v", reason, got)
		}
	}
}

// panicFS panics.
type panicFS struct{ errFS }

func (panicFS) RemoveExact(string) error { panic("odd") }

// TestWirePanic: a panic of a call is an error of that call.
func TestWirePanic(t *testing.T) {
	if err := pair(t, panicFS{}).Remove(tp("x")); err == nil || err.Error() != errInternal.Error() {
		t.Errorf("Remove = %v, want %v", err, errInternal)
	}
}

// noPlace is like the error of package platform for an entry whose place the
// system cannot tell: a type of its own with an error of i18n as its text.
type noPlace struct{ cause error }

func (e noPlace) Text() error          { return i18n.Errorf("%v (%v)", platform.ErrNoPlace, e.cause) }
func (e noPlace) Error() string        { return e.Text().Error() }
func (e noPlace) Is(target error) bool { return target == platform.ErrNoPlace }

// TestWireReasons: what jobs and folders fail for in the helper is translated
// in the main process, with the error in it, and is still told apart.
func TestWireReasons(t *testing.T) {
	useGerman(t)
	for _, c := range []struct {
		err, is error
		want    string
	}{
		{&fs.PathError{Op: "remove", Path: "a", Err: noPlace{syscall.Errno(32)}}, platform.ErrNoPlace,
			"a kann nicht gelöscht werden: das System kann nicht sagen, wo der Eintrag wirklich liegt; es wurde nichts geändert (wird verwendet)"},
		{platform.ErrOtherEntry, platform.ErrOtherEntry, "ein anderer Eintrag hat seinen Platz eingenommen und liegt jetzt im Papierkorb"},
		{errors.New("symbolic links need developer mode or administrator rights"), nil, "symbolische Links brauchen den Entwicklermodus oder Administratorrechte"},
	} {
		err := toWire(c.err).err()
		if got := i18n.ErrText(err); got != c.want || err.Error() != c.err.Error() {
			t.Errorf("%v: %q (%v), want %q", c.err, got, err, c.want)
		}
		if c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%v is not %v any more", err, c.is)
		}
	}
}

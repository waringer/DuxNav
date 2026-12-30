package job

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// jobErrors are errors of a job, one per way their text is made, with the
// whole English text and the reason alone.
func jobErrors() []struct {
	err          Error
	text, reason string
} {
	const p = "dir/a"
	busy := errors.New("in use")
	type row = struct {
		err          Error
		text, reason string
	}
	denied := &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
	return []row{
		{Error{Path: p, Err: busy}, "dir/a: in use", "in use"},
		{Error{Path: p, Err: denied}, "Access denied: dir/a", "Access denied"},
		{Error{Path: p, Err: fs.ErrNotExist}, "Not found: dir/a", "Not found"},
		{Error{Path: p, Err: fs.ErrExist}, "Already exists: dir/a", "Already exists"},
		{Error{Path: p, Err: &fs.PathError{Op: "read", Path: p, Err: busy}}, "dir/a: in use", "in use"},
		{Error{Path: p, Err: &fs.PathError{Op: "read", Path: "b", Err: busy}}, "dir/a: read b: in use", "in use"},
		{Error{Path: p, Err: fmt.Errorf("no: %w", &fs.PathError{Op: "read", Path: p, Err: busy})}, "dir/a: no: read dir/a: in use", "in use"},
		{Error{Path: p, Err: &os.LinkError{Op: "rename", Old: p, New: "b", Err: busy}}, "dir/a: rename dir/a b: in use", "rename dir/a b: in use"},
		{Error{Path: p, Err: fmt.Errorf("%w: %w", ErrMaybeSame, fs.ErrPermission)},
			"dir/a: " + ErrMaybeSame.Error() + ": permission denied", ErrMaybeSame.Error() + ": permission denied"},
		{Error{Path: p, Err: noted(denied, "in the recycle bin")}, "Access denied (in the recycle bin): dir/a", "Access denied (in the recycle bin)"},
		{Error{Path: p, Err: noted(busy, "in the recycle bin")}, "dir/a: in use (in the recycle bin)", "in use (in the recycle bin)"},
		{Error{Path: p, Err: noted(&fs.PathError{Op: "read", Path: p, Err: busy}, "x")}, "dir/a: in use (x)", "in use (x)"},
		{Error{Path: p, Err: unreadError(p, busy, denied)}, "dir/a: in use (recycle bin: Access denied)", "in use (recycle bin: Access denied)"},
		{Error{Path: p, Err: unreadError(p, busy, busy)}, "dir/a: in use", "in use"},
		{Error{Path: p, Err: &keptError{"b", errOriginChanged}}, "dir/a: b: " + errOriginChanged.Error(), "b: " + errOriginChanged.Error()},
		{Error{Path: p, Err: &InsideError{Name: "x "}},
			`dir/a: it contains "x ": ` + winpath.ErrInexact.Error(), `it contains "x ": ` + winpath.ErrInexact.Error()},
		{Error{Path: p, Err: NameError{busy}}, "dir/a: invalid name: in use", "invalid name: in use"},
		{Error{Path: p, Err: elevatedError{denied}}, "Access denied: dir/a", "Access denied"},
	}
}

func noted(err error, note string) error { return &notedError{err, errors.New(note)} }
func reasonText(e Error) string          { return e.Reason().Error() }

func TestJobErrorText(t *testing.T) {
	for _, c := range jobErrors() {
		if got := c.err.Error(); got != c.text {
			t.Errorf("%q, want %q", got, c.text)
		}
		if got := reasonText(c.err); got != c.reason {
			t.Errorf("reason %q, want %q", got, c.reason)
		}
	}
}

// TestJobErrorTranslated: in English ErrText says the same as Error; in
// German the reason and notes are translated, paths and unknown texts stay.
func TestJobErrorTranslated(t *testing.T) {
	for _, c := range jobErrors() {
		if got := i18n.ErrText(c.err); got != c.text {
			t.Errorf("English: %q, want %q", got, c.text)
		}
		if got := i18n.ErrText(c.err.Reason()); got != c.reason {
			t.Errorf("English reason: %q, want %q", got, c.reason)
		}
	}
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	t.Cleanup(func() { i18n.Use(nil) })
	const p = "dir/a"
	busy := errors.New("in use")
	denied := &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
	if got := i18n.ErrText(&notedError{fs.ErrPermission, errInBin}); got != "Zugriff verweigert (im Papierkorb)" {
		t.Errorf("a note without the job: %q", got)
	}
	for _, c := range []struct {
		err  error
		want string
	}{
		{denied, "Zugriff verweigert: dir/a"},
		{fs.ErrNotExist, "Nicht gefunden: dir/a"},
		{fs.ErrExist, "Schon vorhanden: dir/a"},
		{elevatedError{denied}, "Zugriff verweigert: dir/a"},
		{&notedError{denied, errInBin}, "Zugriff verweigert (im Papierkorb): dir/a"},
		{&notedError{busy, i18n.Errorf("running as administrator failed: %v", fs.ErrInvalid)},
			"dir/a: in use (Ausführen als Administrator fehlgeschlagen: ungültiges Argument)"},
		{unreadError(p, busy, denied), "dir/a: in use (Papierkorb: Zugriff verweigert)"},
		{&fs.PathError{Op: "read", Path: "b", Err: busy}, "dir/a: b kann nicht gelesen werden: in use"},
		{&keptError{"b", errOriginChanged}, "dir/a: b: seit dem Ablegen geändert; der Eintrag wurde behalten"},
		{&InsideError{Name: "x "}, "dir/a: enthält „x “: die Windows-Shell kann keine Namen verwenden, die mit einem Punkt oder Leerzeichen enden"},
		{NameError{}, "dir/a: ungültiger Name"},
		{ValidName("a/b"), "dir/a: ungültiger Name: „/“ ist nicht erlaubt"},
	} {
		e := Error{Path: p, Err: c.err}
		if got := i18n.ErrText(e); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
		if strings.Contains(e.Error(), "ü") || strings.Contains(e.Error(), "Zugriff") {
			t.Errorf("Error is not in English: %q", e.Error())
		}
	}
}

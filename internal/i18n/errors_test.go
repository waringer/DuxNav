package i18n

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"syscall"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

// german makes a small German catalog the language of the test.
func german(t *testing.T) {
	c := &Catalog{texts: map[key]translation{}, tag: "de"}
	for en, de := range map[string]string{
		"busy":                "belegt",
		"%s: 5%%w %w":         "%[2]w (5%%w): %[1]s",
		"no %s: %w":           "kein %s: %w",
		"%[1]s after %[2]v":   "nach %[2]v: %[1]s",
		"open %s: %s":         "%s nicht geöffnet: %s",
		"rename %s %s: %s":    "%s nicht in %s umbenannt: %s",
		"file does not exist": "Datei fehlt",
		"Failed: %s":          "Fehler: %s",
	} {
		c.texts[key{"", en, ""}] = translation{forms: []string{de}}
	}
	rule := germanRule(t)
	c.texts[key{"", "%d error: %v", "%d errors: %v"}] = translation{[]string{"%d Fehler: %v", "%d Fehler: %v"}, rule}
	Use(c)
	t.Cleanup(func() { Use(nil) })
}

func systemTexts(t *testing.T, f func(uint32, string) string) {
	old := systemText.Load()
	SetSystemText(f)
	t.Cleanup(func() { systemText.Store(old) })
}

type ownText struct{}

func (ownText) Error() string   { return "own" }
func (ownText) ErrText() string { return "eigener" }

func TestErrText(t *testing.T) {
	systemTexts(t, func(code uint32, tag string) string {
		if code == 5 {
			return "Zugriff verweigert (" + tag + ")"
		}
		return ""
	})
	busy := Errorf("busy")
	open := &fs.PathError{Op: "open", Path: "a", Err: busy}
	cases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{busy, "belegt"},
		{errors.New("busy"), "belegt"}, // from another process
		{errors.New("unknown"), "unknown"},
		{ownText{}, "eigener"},
		{Errorf("no %s: %w", "x", busy), "kein x: belegt"},
		{Errorf("%[1]s after %[2]v", "a", busy), "nach belegt: a"},
		{Errorf("%s: 5%%w %w", "a", busy), "belegt (5%w): a"},
		{Errorf("not in the file: %w", busy), "not in the file: belegt"},
		{open, "a nicht geöffnet: belegt"},
		{&fs.PathError{Op: "CreateFile", Path: "a", Err: busy}, "CreateFile a: belegt"},
		{&os.LinkError{Op: "rename", Old: "a", New: "b", Err: busy}, "a nicht in b umbenannt: belegt"},
		{&os.LinkError{Op: "swap", Old: "a", New: "b", Err: busy}, "swap a b: belegt"},
		{os.NewSyscallError("ReadFile", busy), "ReadFile: belegt"},
		{syscall.Errno(5), "Zugriff verweigert (de)"},
		{syscall.Errno(6), syscall.Errno(6).Error()},
		{errors.Join(busy, open), "belegt\na nicht geöffnet: belegt"},
		{fmt.Errorf("x: %w", open), "x: a nicht geöffnet: belegt"},
		{fmt.Errorf("%w (x)", busy), "busy (x)"},
		{fmt.Errorf("%w: %w", busy, busy), "busy: busy"},
		{fmt.Errorf("x: %w", fs.ErrNotExist), "x: Datei fehlt"},
	}
	for _, c := range cases {
		if c.err != nil && ErrText(c.err) != c.err.Error() {
			t.Errorf("English: %q, want %q", ErrText(c.err), c.err.Error())
		}
	}
	german(t)
	for _, c := range cases {
		if got := ErrText(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if got := Errorf("no %s: %w", "x", busy).Error(); got != "no x: busy" {
		t.Errorf("Error is %q in German", got)
	}
}

// TestSystemTextLanguage: the system is asked for the language that is loaded.
func TestSystemTextLanguage(t *testing.T) {
	asked := ""
	systemTexts(t, func(_ uint32, tag string) string { asked = tag; return "x" })
	t.Cleanup(func() { Use(nil) })
	for tag, want := range map[string]string{"de": "de", "DE-at": "de-AT", PseudoTag: PseudoTag} {
		c, _, err := Load(tag, nil)
		if err != nil {
			t.Fatal(err)
		}
		Use(c)
		if ErrText(syscall.Errno(5)); asked != want {
			t.Errorf("%s: asked for %q, want %q", tag, asked, want)
		}
	}
}

// TestErrTextInvented: numbers of package syscall never get to the system.
func TestErrTextInvented(t *testing.T) {
	systemTexts(t, func(uint32, string) string { return "asked" })
	german(t)
	if e := syscall.Errno(inventedErrno + 1); ErrText(e) != e.Error() {
		t.Errorf("%q, want %q", ErrText(e), e.Error())
	}
}

// TestFormatErrors: Tf and N translate errors, and leave the slice of the
// caller as it is.
func TestFormatErrors(t *testing.T) {
	busy := Errorf("busy")
	if got := Tf("Failed: %s", busy); got != "Failed: busy" {
		t.Errorf("English: %q", got)
	}
	german(t)
	args := []any{busy}
	if got := Tf("Failed: %s", args...); got != "Fehler: belegt" {
		t.Errorf("Tf: %q", got)
	}
	if args[0] != busy {
		t.Error("the arguments of the caller changed")
	}
	if got := N(2, "%d error: %v", "%d errors: %v", 2, busy); got != "2 Fehler: belegt" {
		t.Errorf("N: %q", got)
	}
	if got := N(2, "%d thing: %v", "%d things: %v", 2, busy); got != "2 things: belegt" {
		t.Errorf("N without a translation: %q", got)
	}
}

func TestErrorfWraps(t *testing.T) {
	a, b := Errorf("a"), errors.New("b")
	if a == Errorf("a") {
		t.Error("two errors of the same text are equal")
	}
	err := fmt.Errorf("x: %w", Errorf("%w and %w", a, &fs.PathError{Op: "open", Path: "p", Err: b}))
	var pe *fs.PathError
	if !errors.Is(err, a) || !errors.Is(err, b) || !errors.As(err, &pe) || errors.Is(err, io.EOF) {
		t.Errorf("%v does not wrap what it names", err)
	}
	if got := Errorf("verb\x04Open").Error(); got != "Open" {
		t.Errorf("context: %q", got)
	}
	if got := Errorf("100%").Error(); got != fmt.Errorf("100%%").Error()+"!(NOVERB)" {
		t.Errorf("a percent sign is a format as in fmt: %q", got)
	}
}

func TestErrTextPseudo(t *testing.T) {
	systemTexts(t, func(uint32, string) string { return "Gone" })
	Use(&Catalog{pseudo: true, tag: PseudoTag})
	t.Cleanup(func() { Use(nil) })
	for _, c := range []struct {
		err  error
		want string
	}{
		{fs.ErrNotExist, pseudo("file does not exist")},
		{syscall.Errno(5), pseudo("Gone")},
		{errors.New("raw"), "raw"},
	} {
		if got := ErrText(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if got, want := ErrText(Errorf("no: %w", errors.New("raw"))), fmt.Sprintf(pseudo("no: %v"), "raw"); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestErrTexts: the tables say in English what Go says.
func TestErrTexts(t *testing.T) {
	why := errors.New("why")
	for op, m := range pathOps {
		if got, want := fmt.Sprintf(string(m), "a", why), (&fs.PathError{Op: op, Path: "a", Err: why}).Error(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for op, m := range linkOps {
		if got, want := fmt.Sprintf(string(m), "a", "b", why), (&os.LinkError{Op: op, Old: "a", New: "b", Err: why}).Error(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	errs := []error{context.Canceled, context.DeadlineExceeded, io.EOF, io.ErrUnexpectedEOF, fs.ErrClosed, fs.ErrExist,
		fs.ErrNotExist, fs.ErrInvalid, fs.ErrPermission, os.ErrDeadlineExceeded, errors.ErrUnsupported}
	for _, err := range errs {
		if !knownErrors[Msg(err.Error())] {
			t.Errorf("%q is missing", err)
		}
	}
	for m := range knownErrors {
		if !slices.ContainsFunc(errs, func(err error) bool { return err.Error() == string(m) }) {
			t.Errorf("no error says %q", m)
		}
	}
}

// germanRule is the plural rule of German.
func germanRule(t *testing.T) *po.Rule {
	t.Helper()
	f, err := po.Parse([]byte("msgid \"\"\nmsgstr \"\"\n\"Plural-Forms: nplurals=2; plural=(n != 1);\\n\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	rule, err := f.Rule()
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

// TestParts: only an error of Errorf itself has parts, and Rebuild makes the
// same of them.
func TestParts(t *testing.T) {
	err := Errorf("open %s: %w", "50%s", fs.ErrPermission)
	m, args, ok := Parts(err)
	if !ok || m != "open %s: %w" || len(args) != 2 {
		t.Fatalf("%q %v %v", m, args, ok)
	}
	if got := Rebuild(string(m), args...); got.Error() != err.Error() || !errors.Is(got, fs.ErrPermission) {
		t.Errorf("rebuilt %v, want %v", got, err)
	}
	for _, err := range []error{nil, fs.ErrPermission, fmt.Errorf("x: %w", err)} {
		if _, _, ok := Parts(err); ok {
			t.Errorf("%v has parts", err)
		}
	}
}

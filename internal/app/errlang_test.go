package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// testFolder is a full path on each system.
var testFolder = func() string {
	if runtime.GOOS == "windows" {
		return `M:\x`
	}
	return "/x"
}()

// errString is the English text of v, an error or a string.
func errString(v any) string { return fmt.Sprint(v) }

// The English messages about what cannot be opened.
func TestOpenErrorTexts(t *testing.T) {
	denied := &fs.PathError{Op: "open", Path: "p", Err: fs.ErrPermission}
	gone := &fs.PathError{Op: "open", Path: "p", Err: fs.ErrNotExist}
	odd := errors.New("odd")
	off := &platform.ReconnectError{Drive: "M:", Err: odd}
	search := FormatSearchPath(SearchQuery{From: testFolder, Contains: "a"})
	unc := FormatSearchPath(SearchQuery{From: `\\srv\x`, Contains: "a"})
	for _, c := range []struct {
		got  any
		want string
	}{
		{describeLinkError("a", "", denied), "Access denied: a"},
		{describeLinkError("a", "b", denied), "Access denied: a (link to b)"},
		{describeLinkError("a", "", gone), "Not found: a"},
		{describeLinkError("a", "b", gone), "Not found: a (the link target b does not exist)"},
		{describeLinkError("a", "b", odd), "Cannot open a: odd"},
		{cannotOpen("a", denied), "Cannot open a: open p: permission denied"},
		{UnreachableError(`M:\x`, off), `Drive not connected: M:\x (Could not reconnect M:: odd)`},
		{UnreachableError(`\\srv\x`, &fs.PathError{Op: "open", Path: "p", Err: off}), `Server not reachable: \\srv\x (Could not reconnect M:: odd)`},
		{searchError(SearchRoot+`\x`, odd), `Invalid search: expected KEY=value at "x"`},
		{searchError(search, off), "Cannot search in " + testFolder + `: Drive not connected (Could not reconnect M:: odd)`},
		{searchError(unc, off), `Cannot search in \\srv\x: Server not reachable (Could not reconnect M:: odd)`},
		{searchError(search, odd), "Cannot search: Cannot open " + testFolder + ": odd"},
		{ErrAdminDeclined, "administrator rights declined"},
		{ErrAdminBlocked, "blocked by a policy of your organization"},
		{ErrAdminEnded, "the administrator rights have ended"},
		{ErrAdminOutside, "outside the folder opened as admin"},
		{ErrNotResponding, "Windows is not responding"},
	} {
		if got := errString(c.got); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
	for _, c := range []struct {
		err, is error
		want    bool
	}{
		{ErrAdminEnded, fs.ErrPermission, true},
		{ErrAdminOutside, fs.ErrPermission, true},
		{ErrAdminEnded, ErrAdminEnded, true},
		{ErrAdminEnded, ErrAdminOutside, false},
		{ErrAdminOutside, ErrAdminEnded, false},
		{ErrAdminDeclined, fs.ErrPermission, false},
		{ErrAdminBlocked, fs.ErrPermission, false},
		{ErrAdminDeclined, ErrAdminBlocked, false},
		{ErrAdminEnded, context.Canceled, false},
	} {
		if got := errors.Is(c.err, c.is); got != c.want {
			t.Errorf("%v is %v: %v", c.err, c.is, got)
		}
	}
}

// Each message has a translation, the reason in it too.
func TestOpenErrorsTranslated(t *testing.T) {
	denied := &fs.PathError{Op: "open", Path: "p", Err: fs.ErrPermission}
	gone := &fs.PathError{Op: "open", Path: "p", Err: fs.ErrNotExist}
	odd := errors.New("odd")
	off := &platform.ReconnectError{Drive: "M:", Err: fs.ErrNotExist}
	search := FormatSearchPath(SearchQuery{From: testFolder, Contains: "a"})
	unc := FormatSearchPath(SearchQuery{From: `\\srv\x`, Contains: "a"})
	useLanguage(t, "de")
	const offText = "M: ließ sich nicht wieder verbinden: die Datei gibt es nicht"
	for _, c := range []struct {
		err  error
		want string
	}{
		{describeLinkError("a", "", denied), "Zugriff verweigert: a"},
		{describeLinkError("a", "b", denied), "Zugriff verweigert: a (Link auf b)"},
		{describeLinkError("a", "", gone), "Nicht gefunden: a"},
		{describeLinkError("a", "b", gone), "Nicht gefunden: a (das Linkziel b existiert nicht)"},
		{describeLinkError("a", "b", odd), "a lässt sich nicht öffnen: odd"},
		{cannotOpen("a", ErrNotResponding), "a lässt sich nicht öffnen: Windows antwortet nicht"},
		{UnreachableError(`M:\x`, off), `Laufwerk nicht verbunden: M:\x (` + offText + ")"},
		{UnreachableError(`\\srv\x`, off), `Server nicht erreichbar: \\srv\x (` + offText + ")"},
		{searchError(SearchRoot+`\x`, odd), `Ungültige Suche: expected KEY=value at "x"`},
		{searchError(search, off), "Suche in " + testFolder + ` nicht möglich: Laufwerk nicht verbunden (` + offText + ")"},
		{searchError(unc, off), `Suche in \\srv\x nicht möglich: Server nicht erreichbar (` + offText + ")"},
		{searchError(search, odd), "Suche nicht möglich: " + testFolder + ` lässt sich nicht öffnen: odd`},
		{ErrAdminDeclined, "Administratorrechte abgelehnt"},
		{ErrAdminBlocked, "durch eine Richtlinie der Organisation gesperrt"},
		{ErrAdminEnded, "die Administratorrechte sind beendet"},
		{ErrAdminOutside, "außerhalb des als Admin geöffneten Ordners"},
		{fmt.Errorf("x: %w", ErrAdminEnded), "x: die Administratorrechte sind beendet"},
	} {
		if got := i18n.ErrText(c.err); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
	if a, b := UnreachableTitle(`M:\x`), UnreachableTitle(`\\srv\x`); a != "Laufwerk nicht verbunden" || b != "Server nicht erreichbar" {
		t.Errorf("titles %q, %q", a, b)
	}
	_, re := ParsePattern("re:(")
	_, empty := ParsePattern("")
	if a, b := i18n.ErrText(re), i18n.ErrText(empty); !strings.HasPrefix(a, "ungültiger regulärer Ausdruck: ") || b != "leeres Muster" {
		t.Errorf("patterns %q, %q", a, b)
	}
}

// What a lister reports is in the language of the interface, whichever way
// it comes: a location that keeps the old one, a search, a file.
func TestListerMessagesGerman(t *testing.T) {
	local := denyFS{dirs: map[string][]vfs.Entry{`X:\home`: {fileE("x", 1)}}}
	h := newDenyHarness(t, local, `X:\home`)
	h.l.fs = vfs.Mux{Default: local, Routes: map[string]vfs.Provider{RecycleBin: errFS{}, SearchRoot: errFS{}}}
	useLanguage(t, "de")
	h.l.Navigate(RecycleBin)
	h.settle(t)
	if h.l.Message != "Der Papierkorb lässt sich nicht lesen: no access" {
		t.Errorf("bin: %q", h.l.Message)
	}
	h.l.Navigate(SearchRoot + `\x`)
	h.settle(t)
	if h.l.Message != `Ungültige Suche: expected KEY=value at "x"` {
		t.Errorf("search: %q", h.l.Message)
	}
	h.l.mu.Lock()
	h.l.inbox.message = cannotOpen("x", fs.ErrPermission)
	h.l.mu.Unlock()
	h.l.Update()
	if h.l.Message != "x lässt sich nicht öffnen: "+i18n.ErrText(fs.ErrPermission) {
		t.Errorf("file: %q", h.l.Message)
	}
}

// The errors of the administrator rights translate themselves; they do not
// rely on their text being known.
func TestAdminErrorsTranslated(t *testing.T) {
	useLanguage(t, i18n.PseudoTag)
	for _, err := range []error{ErrAdminDeclined, ErrAdminBlocked, ErrAdminEnded, ErrAdminOutside} {
		if s := i18n.ErrText(err); !isPseudo(s) {
			t.Errorf("%q is not translated", s)
		}
	}
}

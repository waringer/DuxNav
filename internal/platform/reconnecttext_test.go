package platform

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// reconnectCases are the texts of a ReconnectError in English.
var reconnectCases = []struct {
	remote string
	signIn bool
	want   string
}{
	{"", false, "Could not reconnect M:: odd"},
	{`\\s\x`, false, `Could not reconnect M: (\\s\x): odd`},
	{"", true, "Could not reconnect M:: odd. Sign-in needed: connect the drive once in Explorer and save the password."},
	{`\\s\x`, true, `Could not reconnect M: (\\s\x): odd. Sign-in needed: connect the drive once in Explorer and save the password.`},
}

func TestReconnectErrorText(t *testing.T) {
	old := needsSignIn
	t.Cleanup(func() { needsSignIn = old })
	for _, c := range reconnectCases {
		needsSignIn = func(error) bool { return c.signIn }
		e := &ReconnectError{Drive: "M:", Remote: c.remote, Err: errors.New("odd")}
		if got := e.Error(); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
}

// Each case has its translation, with that of the reason.
func TestReconnectErrorGerman(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	i18n.Use(c)
	old := needsSignIn
	t.Cleanup(func() { needsSignIn = old })
	reason := i18n.ErrText(fs.ErrPermission)
	const signIn = ". Anmeldung nötig: Laufwerk einmal im Explorer verbinden und das Kennwort speichern."
	for i, want := range []string{
		"M: ließ sich nicht wieder verbinden: " + reason,
		`M: (\\s\x) ließ sich nicht wieder verbinden: ` + reason,
		"M: ließ sich nicht wieder verbinden: " + reason + signIn,
		`M: (\\s\x) ließ sich nicht wieder verbinden: ` + reason + signIn,
	} {
		c := reconnectCases[i]
		needsSignIn = func(error) bool { return c.signIn }
		e := &ReconnectError{Drive: "M:", Remote: c.remote, Err: fs.ErrPermission}
		if got := i18n.ErrText(e); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

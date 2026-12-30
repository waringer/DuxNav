package elevation

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
)

// TestReasonTexts: why the helper cannot be used has a translation.
func TestReasonTexts(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	s := &started{t: t}
	_, badToken := launchWith(context.Background(), s.start("badtoken", false))
	_, foreign := launchWith(context.Background(), s.start("ok", true))
	s.waitExit(10 * time.Second)
	m := &Manager{Idle: func() time.Duration { return time.Minute }, launch: func(context.Context) (*elevate.Client, error) { return nil, ErrDeclined }}
	m.Close()
	_, _, closed := m.GetRead(context.Background(), nil)
	if foreign == nil || len(s.procs) != 2 {
		t.Fatalf("another process was accepted: %v", foreign)
	}
	own, helper := os.Getpid(), s.procs[1].Pid
	for _, r := range []struct {
		err    error
		en, de string
	}{
		{ErrDeclined, "elevation declined", "Administratorrechte abgelehnt"},
		{ErrUnsupported, "elevation is not supported", "Administratorrechte werden hier nicht unterstützt"},
		{closed, "DuxNav is closing", "DuxNav wird beendet"},
		{badToken, "the helper did not identify itself", "der Admin-Helfer hat sich nicht ausgewiesen"},
		{foreign, fmt.Sprintf("unexpected client of the pipe (process %d, want %d)", helper, own),
			fmt.Sprintf("mit dem Admin-Helfer hat sich ein unerwarteter Prozess verbunden (Prozess %d statt %d)", helper, own)},
	} {
		i18n.Use(nil)
		if r.err == nil || r.err.Error() != r.en {
			t.Errorf("%v, want %q", r.err, r.en)
			continue
		}
		i18n.Use(c)
		if got := i18n.ErrText(r.err); got != r.de {
			t.Errorf("German: %q, want %q", got, r.de)
		}
	}
}

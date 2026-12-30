package dump

import (
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestReasonText: when no name is free, the reason has a translation.
func TestReasonText(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	dir, now := t.TempDir(), time.Now()
	for range maxTries {
		if _, err := WriteGoroutines(dir, now, ""); err != nil {
			t.Fatal(err)
		}
	}
	_, err = WriteGoroutines(dir, now, "")
	if err == nil {
		t.Fatal("one more than there are names")
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	if got, want := i18n.ErrText(err), i18n.Tf("%s: %d dumps in the same second already", dir, maxTries); got != want || got == err.Error() {
		t.Errorf("German: %q, want %q", got, want)
	}
}

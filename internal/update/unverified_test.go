package update

import (
	"errors"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestUnverifiedText: the message has the reason, and both can be told.
func TestUnverifiedText(t *testing.T) {
	in := errors.New("inner")
	err := error(UnverifiedError{i18n.Errorf("the log: %w", in)})
	if got := err.Error(); got != "the origin of the download cannot be verified: the log: inner" {
		t.Errorf("text %q", got)
	}
	if !errors.Is(err, ErrUnverified) || !errors.Is(err, in) {
		t.Errorf("%v does not match", err)
	}
}

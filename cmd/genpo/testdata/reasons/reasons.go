// Package reasons is a package whose errors the user sees.
package reasons

import (
	"errors"
	"fmt"

	"github.com/waringer/DuxNav/internal/i18n"
)

var (
	errPlain = errors.New("plain") // want
	errShown = i18n.Errorf("a reason")
	errInner = errors.New("inner") //i18n:skip never shown
)

func wrap(err error) error {
	if err == errInner {
		return fmt.Errorf("around: %w", err) // want
	}
	return errors.Join(errPlain, errShown, err)
}

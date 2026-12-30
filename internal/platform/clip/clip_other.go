//go:build !windows

// Package clip reads and writes the system clipboard. Outside Windows it is
// not implemented yet.
package clip

import (
	"errors"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ErrEmpty means the clipboard has no data of the requested kind.
var ErrEmpty = i18n.Errorf("nothing suitable on the clipboard")

// Content tells what kinds of data the clipboard holds.
type Content struct{ Files, Text, Image bool }

// Any reports whether something can be pasted.
func (c Content) Any() bool { return c.Files || c.Text || c.Image }

func Available() Content                    { return Content{} }
func Sequence() uint32                      { return 0 }
func ReadFiles() ([]string, bool, error)    { return nil, false, ErrEmpty }
func WriteFiles(p []string, cut bool) error { return errors.ErrUnsupported }
func ClearIf(seq uint32)                    {}
func ReadText() (string, error)             { return "", ErrEmpty }
func ReadImage() ([]byte, error)            { return nil, ErrEmpty }

package elevate

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

type errKind uint8

const (
	kindOther errKind = iota
	kindCanceled
	kindCrossVolume
	kindPermission
	kindNotExist
	kindExist
	kindUnsupported
	kindDeclined
	kindDevicePath
	kindOutsideJob
	kindNotLeased
	kindNoBin
	kindReadOnly
	kindForeignLink
	kindNotThere
	kindOtherEntry
	kindNoPlace
)

// wireError is an error on the wire. The job queue tells errors apart
// with errors.Is, so the identities are carried along, not only the text.
type wireError struct {
	Kind  errKind
	Errno uint32 // the system error, 0 if none
	Op    string // of a PathError or LinkError
	Path  string
	Path2 string // the new path of a LinkError
	Msg   string
}

func toWire(err error) *wireError {
	if err == nil {
		return nil
	}
	w := &wireError{Msg: err.Error()}
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		w.Op, w.Path = pe.Op, pe.Path
	case errors.As(err, &le):
		w.Op, w.Path, w.Path2 = le.Op, le.Old, le.New
	}
	var en syscall.Errno
	if errors.As(err, &en) {
		w.Errno = uint32(en)
	}
	switch {
	case errors.Is(err, context.Canceled):
		w.Kind = kindCanceled
	case errors.Is(err, ErrDeclined):
		w.Kind = kindDeclined
	case errors.Is(err, ErrNoBin):
		w.Kind = kindNoBin
	case errors.Is(err, ErrDevicePath):
		w.Kind = kindDevicePath
	case errors.Is(err, ErrOutsideJob):
		w.Kind = kindOutsideJob
	case errors.Is(err, ErrNotLeased):
		w.Kind = kindNotLeased
	case errors.Is(err, ErrReadOnly):
		w.Kind = kindReadOnly
	case errors.Is(err, ErrForeignLink), platform.IsForeignJunction(err):
		w.Kind = kindForeignLink
	case errors.Is(err, platform.ErrNotThere):
		w.Kind = kindNotThere
	case errors.Is(err, platform.ErrOtherEntry):
		w.Kind = kindOtherEntry
	case errors.Is(err, platform.ErrNoPlace):
		w.Kind = kindNoPlace
	case errors.Is(err, vfs.ErrCrossVolume):
		w.Kind = kindCrossVolume
	case errors.Is(err, fs.ErrPermission):
		w.Kind = kindPermission
	case errors.Is(err, fs.ErrNotExist):
		w.Kind = kindNotExist
	case errors.Is(err, fs.ErrExist):
		w.Kind = kindExist
	case errors.Is(err, errors.ErrUnsupported):
		w.Kind = kindUnsupported
	}
	return w
}

// sentinelError is an error with a message of its own that matches a
// sentinel.
type sentinelError struct {
	msg string
	is  error
}

func (e *sentinelError) Error() string { return e.msg }
func (e *sentinelError) Unwrap() error { return e.is }

func (w *wireError) err() error {
	if w == nil {
		return nil
	}
	switch w.Kind {
	case kindCanceled:
		return context.Canceled
	case kindDeclined:
		return ErrDeclined
	case kindNoBin:
		return ErrNoBin
	case kindCrossVolume:
		return &sentinelError{w.Msg, vfs.ErrCrossVolume}
	case kindDevicePath:
		return &sentinelError{w.Msg, ErrDevicePath}
	case kindOutsideJob:
		return &sentinelError{w.Msg, ErrOutsideJob}
	case kindNotLeased:
		return &sentinelError{w.Msg, ErrNotLeased}
	case kindReadOnly:
		return &sentinelError{w.Msg, ErrReadOnly}
	case kindForeignLink:
		return &sentinelError{w.Msg, ErrForeignLink}
	}
	var inner error
	switch {
	case w.Errno != 0:
		inner = syscall.Errno(w.Errno)
	case w.Kind == kindPermission:
		inner = fs.ErrPermission
	case w.Kind == kindNotExist:
		inner = fs.ErrNotExist
	case w.Kind == kindExist:
		inner = fs.ErrExist
	case w.Kind == kindUnsupported:
		inner = errors.ErrUnsupported
	case w.Kind == kindNotThere:
		inner = platform.ErrNotThere
	case w.Kind == kindOtherEntry:
		inner = platform.ErrOtherEntry
	case w.Kind == kindNoPlace: // with what the system said
		inner = &sentinelError{strings.TrimPrefix(w.Msg, w.Op+" "+w.Path+": "), platform.ErrNoPlace}
	}
	switch {
	case inner == nil:
		return errors.New(w.Msg)
	case w.Op != "" && w.Path2 != "":
		return &os.LinkError{Op: w.Op, Old: w.Path, New: w.Path2, Err: inner}
	case w.Op != "":
		return &fs.PathError{Op: w.Op, Path: w.Path, Err: inner}
	case w.Errno == 0:
		return &sentinelError{w.Msg, inner}
	}
	return inner
}

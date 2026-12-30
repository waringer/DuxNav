package elevate

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/waringer/DuxNav/internal/i18n"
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

// identities are the errors the main process tells apart with errors.Is. The
// first one that an error matches is its kind.
var identities = []struct {
	kind errKind
	err  error
}{
	{kindCanceled, context.Canceled},
	{kindDeclined, ErrDeclined},
	{kindNoBin, ErrNoBin},
	{kindDevicePath, ErrDevicePath},
	{kindOutsideJob, ErrOutsideJob},
	{kindNotLeased, ErrNotLeased},
	{kindReadOnly, ErrReadOnly},
	{kindForeignLink, ErrForeignLink},
	{kindNotThere, platform.ErrNotThere},
	{kindOtherEntry, platform.ErrOtherEntry},
	{kindNoPlace, platform.ErrNoPlace},
	{kindCrossVolume, vfs.ErrCrossVolume},
	{kindPermission, fs.ErrPermission},
	{kindNotExist, fs.ErrNotExist},
	{kindExist, fs.ErrExist},
	{kindUnsupported, errors.ErrUnsupported},
}

func kindOf(err error) errKind {
	for _, id := range identities {
		if errors.Is(err, id.err) || id.kind == kindForeignLink && platform.IsForeignJunction(err) {
			return id.kind
		}
	}
	return kindOther
}

// identity returns the error k stands for, nil for kindOther.
func (k errKind) identity() error {
	for _, id := range identities {
		if id.kind == k {
			return id.err
		}
	}
	return nil
}

// wireError is an error on the wire. What it is made of is carried along, not
// only its text, so that the main process can tell it apart and show it in
// the language of the interface.
type wireError struct {
	Kind  errKind
	Errno uint32 // the system error, 0 if none
	Msg   string // in English

	// A PathError or LinkError.
	Op    string
	Path  string
	Path2 string     // the new path of a LinkError
	Err   *wireError // the reason

	// An error of i18n.Errorf.
	Format string
	Args   []wireArg
}

// wireArg is an argument of a format: Err, or Text if that is nil.
type wireArg struct {
	Text string
	Err  *wireError
}

// maxWireDepth is how deep errors in errors are carried along; what lies
// deeper has only its text or the system error.
const maxWireDepth = 8

func toWire(err error) *wireError { return wireAt(err, 0) }

func wireAt(err error, depth int) *wireError {
	if err == nil {
		return nil
	}
	w := &wireError{Kind: kindOf(err), Msg: err.Error()}
	var en syscall.Errno
	if errors.As(err, &en) {
		w.Errno = uint32(en)
	}
	if depth == maxWireDepth {
		return w
	}
	switch e := err.(type) {
	case *fs.PathError:
		w.Op, w.Path, w.Err = e.Op, e.Path, wireAt(e.Err, depth+1)
		return w
	case *os.LinkError:
		w.Op, w.Path, w.Path2, w.Err = e.Op, e.Old, e.New, wireAt(e.Err, depth+1)
		return w
	}
	if format, args, ok := i18n.Parts(err); ok {
		if a, ok := wireArgs(args, depth+1); ok {
			w.Format, w.Args = string(format), a
		}
		return w
	}
	if w.Kind == kindOther && w.Errno == 0 {
		return w
	}
	// Around a known error the paths matter more than the text of err.
	var pe *fs.PathError
	var le *os.LinkError
	var inner *wireError
	switch {
	case errors.As(err, &pe):
		inner = wireAt(pe, depth+1)
	case errors.As(err, &le):
		inner = wireAt(le, depth+1)
	default:
		return w
	}
	inner.Kind = w.Kind
	return inner
}

// wireArgs returns false if one of args is neither a string nor an error.
func wireArgs(args []any, depth int) ([]wireArg, bool) {
	out := make([]wireArg, len(args))
	for i, a := range args {
		switch a := a.(type) {
		case string:
			out[i].Text = a
		case error:
			out[i].Err = wireAt(a, depth)
		default:
			return nil, false
		}
	}
	return out, true
}

// identified is an error that also is another one, for errors.Is.
type identified struct {
	error
	is error
}

func (e *identified) Unwrap() []error { return []error{e.error, e.is} }
func (e *identified) ErrText() string { return i18n.ErrText(e.error) }

func (w *wireError) err() error {
	if w == nil {
		return nil
	}
	is := w.Kind.identity()
	switch w.Kind {
	case kindCanceled, kindDeclined, kindNoBin:
		return is
	}
	err := w.build()
	if is != nil && !errors.Is(err, is) {
		return &identified{err, is}
	}
	return err
}

// build puts the error together, without its kind.
func (w *wireError) build() error {
	switch {
	case w.Format != "":
		args := make([]any, len(w.Args))
		for i, a := range w.Args {
			args[i] = a.Text
			if a.Err != nil {
				args[i] = a.Err.err()
			}
		}
		return i18n.Rebuild(w.Format, args...)
	case w.Err != nil && w.Path2 != "":
		return &os.LinkError{Op: w.Op, Old: w.Path, New: w.Path2, Err: w.Err.err()}
	case w.Err != nil:
		return &fs.PathError{Op: w.Op, Path: w.Path, Err: w.Err.err()}
	case w.Errno != 0:
		return syscall.Errno(w.Errno)
	}
	return errors.New(w.Msg) //i18n:skip a text of the helper, ErrText looks it up
}

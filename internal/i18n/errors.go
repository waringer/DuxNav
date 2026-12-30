package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
)

// textError is an error of Errorf. The error in it has the English text and
// wraps what %w names.
type textError struct {
	error
	format Msg
	args   []any
}

func (e *textError) Unwrap() error { return e.error }

// ErrText is the text of the error in the language of the interface.
func (e *textError) ErrText() string {
	return sprintf(unwrapping(T(e.format)), e.args)
}

// unwrapping is format with %v for %w, which only fmt.Errorf knows.
func unwrapping(format string) string {
	b := []byte(format)
	vs, _ := verbs(format)
	for _, v := range vs {
		if v.verb == 'w' {
			b[v.end-1] = 'v'
		}
	}
	return string(b)
}

// Errorf is fmt.Errorf for an error the user may see: Error returns the
// English text, for the log and other processes, ErrText the translation.
// Without arguments it stands in for errors.New.
func Errorf(m Msg, args ...any) error {
	_, text := Split(m)
	return &textError{fmt.Errorf(text, args...), m, args}
}

// Parts returns what err was made of if it is an error of Errorf itself, not
// only wraps one: Rebuild puts it together again in another process. Another
// type of error can have such an error as its text (method Text).
func Parts(err error) (format Msg, args []any, ok bool) {
	if e, ok := err.(interface{ Text() error }); ok {
		err = e.Text()
	}
	if e, ok := err.(*textError); ok {
		return e.format, e.args, true
	}
	return "", nil, false
}

// Rebuild is Errorf for the parts of an error from another process.
func Rebuild(format string, args ...any) error { return Errorf(Msg(format), args...) }

// sprintf is fmt.Sprintf with the errors among args translated.
func sprintf(format string, args []any) string {
	if active.Load() != nil {
		args = slices.Clone(args)
		for i, a := range args {
			if err, ok := a.(error); ok {
				args[i] = ErrText(err)
			}
		}
	}
	return fmt.Sprintf(format, args...)
}

// systemText returns the text of a system error in a language, "" if there
// is none.
var systemText atomic.Pointer[func(code uint32, tag string) string]

// SetSystemText makes f the source of the texts of system errors. Without
// one they are in English.
func SetSystemText(f func(code uint32, tag string) string) { systemText.Store(&f) }

// ErrText returns the text of err in the language of the interface, for
// showing it. What has no translation is in English, as from err.Error. An
// error with a method ErrText makes its text itself. It is "" for nil.
func ErrText(err error) string {
	if err == nil {
		return ""
	}
	c := active.Load()
	if c == nil {
		return err.Error()
	}
	switch e := err.(type) {
	case interface{ ErrText() string }:
		return e.ErrText()
	case *fs.PathError:
		if m, ok := pathOps[e.Op]; ok {
			return Tf(m, e.Path, e.Err)
		}
		return e.Op + " " + e.Path + ": " + ErrText(e.Err)
	case *os.LinkError:
		if m, ok := linkOps[e.Op]; ok {
			return Tf(m, e.Old, e.New, e.Err)
		}
		return e.Op + " " + e.Old + " " + e.New + ": " + ErrText(e.Err)
	case *os.SyscallError:
		return e.Syscall + ": " + ErrText(e.Err)
	case syscall.Errno:
		if s := c.system(e); s != "" {
			return s
		}
	}
	text := err.Error()
	if s, ok := c.lookup(text); ok {
		return s
	}
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		return joined(text, e.Unwrap())
	case interface{ Unwrap() error }:
		return wrapped(text, e.Unwrap())
	}
	return text
}

// system returns the text of the system for e, "" if there is none.
func (c *Catalog) system(e syscall.Errno) string {
	if e >= inventedErrno {
		return ""
	}
	return c.systemCode(uint32(e))
}

// SystemText returns what the system says about code, such as an HRESULT, in
// the language of the interface; "" in English and if it says nothing.
func SystemText(code uint32) string {
	if c := active.Load(); c != nil {
		return c.systemCode(code)
	}
	return ""
}

func (c *Catalog) systemCode(code uint32) string {
	f := systemText.Load()
	if f == nil {
		return ""
	}
	s := (*f)(code, c.tag)
	if s != "" && c.pseudo {
		return pseudo(s)
	}
	return s
}

// inventedErrno is where the numbers start that package syscall made up for
// Windows (APPLICATION_ERROR); the system does not know them.
const inventedErrno = 1 << 29

// lookup finds the translation of a whole English text, such as that of an
// error from another process.
func (c *Catalog) lookup(text string) (string, bool) {
	if c.pseudo {
		if knownErrors[Msg(text)] {
			return pseudo(text), true
		}
		return "", false
	}
	t, ok := c.texts[key{"", text, ""}]
	if !ok {
		return "", false
	}
	return t.forms[0], true
}

// wrapped translates the end of text, that of the error inner, which it is
// put together with (fmt.Errorf with %w). The rest stays: this is for show
// only, nothing depends on what is found.
func wrapped(text string, inner error) string {
	if inner == nil {
		return text
	}
	if before, ok := strings.CutSuffix(text, inner.Error()); ok {
		return before + ErrText(inner)
	}
	return text
}

// joined translates each error of errors.Join; another text of several
// errors stays.
func joined(text string, errs []error) string {
	if text != errorsText(errs) {
		return text
	}
	lines := make([]string, len(errs))
	for i, err := range errs {
		lines[i] = ErrText(err)
	}
	return strings.Join(lines, "\n")
}

func errorsText(errs []error) string {
	if err := errors.Join(errs...); err != nil {
		return err.Error()
	}
	return ""
}

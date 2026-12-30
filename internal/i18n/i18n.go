// Package i18n translates the texts of the interface. The English text is
// the key: what has no translation stays English.
package i18n

import (
	"strings"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

// Msg is an English text to translate. A literal becomes one by itself; a
// string that is not constant does not, as no translation could be found.
//
// A context tells apart texts that are the same in English only. In tables
// it stands before the text: "verb\x04Open".
type Msg string

// contextEnd ends the context in a Msg, as in the files of gettext.
const contextEnd = '\x04'

// Split returns the context of m and its text. It is no method, as genpo
// would take all values of a type with methods for shown.
func Split(m Msg) (ctx, text string) {
	if i := strings.IndexByte(string(m), contextEnd); i >= 0 {
		return string(m[:i]), string(m[i+1:])
	}
	return "", string(m)
}

// Catalog has the translations of a language. It does not change once
// loaded, so windows with goroutines of their own can share it.
type Catalog struct {
	texts  map[key]translation
	pseudo bool // stands in for a language, see pseudo.go
	tag    string
}

// key is a text of the code. The plural is a part of it: a translation of
// other plural forms is none.
type key struct{ ctx, text, plural string }

// translation has the text, or one per plural form of rule, the one of the
// file it is from.
type translation struct {
	forms []string
	rule  *po.Rule
}

// active is the language of the interface, nil for English.
var active atomic.Pointer[Catalog]

// Use makes c the language of the interface, nil English.
func Use(c *Catalog) { active.Store(c) }

// Tag returns the language of the interface, such as "de"; English if it has
// no translations.
func Tag() string {
	if c := active.Load(); c != nil {
		return c.tag
	}
	return English
}

// T translates m.
func T(m Msg) string { return translate(Split(m)) }

// C translates m in the context ctx, for texts that are the same in English
// only: C("verb", "Open").
func C(ctx string, m Msg) string { return translate(ctx, string(m)) }

// Tf translates the format m and fills in args. Translations change their
// order with %[2]s. Errors among args are shown as by ErrText.
func Tf(m Msg, args ...any) string { return sprintf(T(m), args) }

// N translates one or other, whichever fits n, and fills in args. n is not
// one of them by itself: N(n, "%d item", "%d items", n). A context stands
// in one.
func N(n int, one, other Msg, args ...any) string {
	ctx, text := Split(one)
	c := active.Load()
	if c != nil {
		if t, ok := c.texts[key{ctx, text, string(other)}]; ok {
			return sprintf(t.forms[t.rule.Form(n)], args)
		}
	}
	if n != 1 && n != -1 {
		text = string(other)
	}
	if c != nil && c.pseudo {
		text = pseudo(text)
	}
	return sprintf(text, args)
}

func translate(ctx, text string) string {
	c := active.Load()
	if c == nil {
		return text
	}
	if c.pseudo {
		return pseudo(text)
	}
	if t, ok := c.texts[key{ctx, text, ""}]; ok {
		return t.forms[0]
	}
	return text
}

package msgs

import (
	"fmt"
	"os"

	"github.com/waringer/DuxNav/internal/i18n"
)

// A comment want at the end of a line says which mistake genpo has to report
// there, below for the next line.

func bad(n int, s string, m i18n.Msg, err error, args []any) {
	Show("Fixed")                                // want "fixed text \"Fixed\""
	Show(string(typed))                          // want "fixed text \"Typed constant\""
	Show(i18n.T(i18n.Msg(s)))                    // want "a text that is not constant"
	Show(i18n.T("Put " + m))                     // want "put together"
	m += "more"                                  // want "put together" "fixed text \"more\""
	Show(i18n.C(s, "Context"))                   // want "C takes constant texts"
	Show(i18n.C("noun", m))                      // want "C takes constant texts"
	Show(i18n.N(n, m, "%d many", n))             // want "N takes constant texts"
	Show(i18n.N(n, "One", "", n))                // want "N takes two texts"
	Show(i18n.N(n, "a\x04%d x", "a\x04%d y", n)) // want "N takes two texts"
	f := i18n.Tf                                 // want "Tf has to be called"
	g, h := i18n.C, i18n.N                       // want "C has to be called" "N has to be called"
	_, _, _ = f, g, h
	Show(i18n.T("%d item"))                           // want "other plural forms"
	Show(i18n.N(n, "%d item", "%d things", n))        // want "other plural forms"
	Show(i18n.Tf("%s and %s", s))                     // want "shows argument 2 of 1"
	Show(i18n.Tf("Only %s", s, n))                    // want "does not show argument 2"
	Show(i18n.Tf("Broken %", s))                      // want "a placeholder is wrong"
	Show(i18n.Tf("Number %d", s))                     // want "of type string as %d"
	Show(i18n.Tf("Text %s", n))                       // want "of type int as %s"
	Show(i18n.Tf("Error %d", err))                    // want "of type error as %d"
	Show(i18n.Tf("List %d", []string{s}))             // want "of type []string as %d"
	Show(i18n.Tf("Real %d", 1.5))                     // want "of type float64 as %d"
	Show(i18n.Tf("Truth %s", true))                   // want "of type bool as %s"
	Show(i18n.Tf("Verb %w", err))                     // want "of type error as %w"
	Show(i18n.Tf("ctx\x04Within %d", s))              // want "\"Within %d\" shows"
	Show(i18n.T("%d of %d"))                          // stays a format, as in msgs.go
	Show(i18n.Tf("Width %*d", s, n))                  // want "of type string as %*"
	Show(i18n.Tf("Handed on %d", args...))            // want "handed on with ..."
	Show(i18n.Tf("Inner %s", m))                      // want "argument 1 stays English"
	Show(i18n.Tf("Fixed %s", "argument"))             // want "fixed text \"argument\""
	Show(i18n.N(n, "%d one", "%d %s other", n))       // want "shows argument 2 of 1"
	Show(i18n.N(n, "a one", "%d others", n))          // want "\"a one\" does not show argument 1"
	Show(fmt.Sprintf(i18n.T("Sprintf %d"), n))        // want "a translation as format"
	fmt.Fprintf(os.Stderr, i18n.C("x", "Fprintf"), n) // want "a translation as format"
	Show(err.Error())                                 // want "an error in English"
	Show("" + fmt.Sprintf("%v", err))                 // want "an error in English"
	_ = err.Error()                                   // not shown
	_ = i18n.Errorf("Number of error %d", s)          // want "of type string as %d"
	_ = i18n.Errorf("Two %w and %w", err)             // want "shows argument 2 of 1"
	_ = i18n.Errorf("Text wrapped %w", s)             // want "of type string as %w"
	_ = i18n.Errorf                                   // want "Errorf has to be called"
	for _, r := range rows {
		Show(i18n.Tf(r.format, n)) // want "\"%s rows\" shows argument 1 of type int"
	}
}

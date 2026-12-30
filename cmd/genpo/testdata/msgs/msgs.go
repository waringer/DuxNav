// Package msgs has texts to translate. Those in this file
// are right, its entries stand in want.po.
package msgs

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/waringer/DuxNav/cmd/genpo/testdata/msgs/zsub"
	"github.com/waringer/DuxNav/internal/i18n"
)

// Show stands for what draws text.
func Show(string) {}

const (
	named            = "Named"
	typed   i18n.Msg = "Typed " + "constant"
	unused  i18n.Msg = "Unused constant"
	context          = "verb"
)

type row struct {
	label, help i18n.Msg
	format      i18n.Msg
	name        string
}

var rows = []row{
	{label: "First", help: "Help of the first\nin two lines", format: "%d rows"},
	{label: "Second", help: "100% of it", format: "%s rows"},
	{label: "verb\x04Open", help: ""},
}

type stringer struct{}

func (stringer) String() string { return "" }

type size int64

type formatter struct{ s string }

func (formatter) Format(fmt.State, rune) {}

func good(n int, s string, any any, m i18n.Msg, err error) {
	Show(i18n.T("Direct"))
	Show(i18n.T(named))
	Show(i18n.T(typed))
	Show(i18n.T(i18n.Msg("Converted")))
	Show(i18n.C(context, "Copy"))
	Show(i18n.C("noun", "Copy"))
	Show(i18n.T("Copy"))
	Show(i18n.T(m))
	Show(i18n.Tf("%d of %d", n, size(n)))
	Show(i18n.Tf("%[2]s in %[1]q", s, []byte(s)))
	Show(i18n.Tf("%v, %s, %x, %d", stringer{}, stringer{}, s, any))
	Show(i18n.Tf("Formatted %d", formatter{}))
	Show(i18n.Tf("%s failed: %s after %s", os.Args, err, time.Second))
	Show(i18n.Tf("%*d%% %.1f %t %c", n, n, 1.5, true, 'x'))
	Show(i18n.N(n, "%d item", "%d items", n))
	Show(i18n.N(n, "noun\x04%d copy", "%d copies", n))
	if m == "Compared" || m != "" {
		return
	}
	for _, r := range rows {
		Show(i18n.T(r.label))
		Show(i18n.T(r.help))
	}
	fmt.Println(fmt.Sprintf("%s", i18n.T("Direct")))
	Show(i18n.T(zsub.Text))
	f := i18n.T
	Show(f("By value"))
	_ = errors.New("an error")
	Show(i18n.ErrText(i18n.Errorf("Fixed error")))
	Show(i18n.ErrText(i18n.Errorf("%s: wrapped %w", s, err)))
	Show(i18n.Tf("Shown: %s", err))
	Show(i18n.Tf("%s: %v", s, err)) // no words
}

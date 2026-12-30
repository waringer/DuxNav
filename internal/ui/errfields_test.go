package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/update"
)

// TestDraftField: the field of a draft that shows an error is the one it is
// about, whatever words the message has.
func TestDraftField(t *testing.T) {
	sub := func(it toolButton) toolButton { return toolButton{Text: "Sub", Menu: []toolButton{it}} }
	up := cmdLines{"Go UP"}
	for _, c := range []struct {
		name string
		b    toolButton
		want string // the field, "" for none
	}{
		{"nothing", toolButton{}, toolFieldCommand},
		{"no text", toolButton{Command: up}, toolFieldText},
		{"icon", toolButton{Text: "A", Icon: "tabler:text command", Command: up}, toolFieldIcon},
		{"icon form", toolButton{Text: "A", Icon: "text", Command: up}, toolFieldIcon},
		{"command", toolButton{Text: "A", Command: cmdLines{"texticon"}}, toolFieldCommand},
		{"line", toolButton{Text: "A", Command: cmdLines{"Go UP", ""}}, toolFieldCommand},
		{"empty menu", toolButton{Text: "A", Menu: []toolButton{}}, toolFieldCommand},
		{"separator", toolButton{Separator: true, Text: "text"}, ""},
		{"item text", sub(toolButton{Command: up}), toolFieldText},
		{"item icon", sub(toolButton{Text: "A", Icon: "tabler:text", Command: up}), toolFieldIcon},
		{"item command", sub(toolButton{Text: "A", Command: cmdLines{"texticon"}}), toolFieldCommand},
		{"item nothing", sub(toolButton{Text: "A"}), toolFieldCommand},
		{"item both", sub(toolButton{Text: "A", Command: up, Menu: []toolButton{}}), toolFieldCommand},
		{"item tip", sub(toolButton{Text: "A", Tip: "T", Menu: []toolButton{}}), toolFieldTip},
	} {
		err := checkToolButton(c.b)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		var fields []*toolField
		for _, n := range []string{toolFieldTip, toolFieldText, toolFieldIcon, toolFieldCommand, toolFieldDir} {
			fields = append(fields, &toolField{name: n})
		}
		got := ""
		if k := draftField(fields, err, nil); k >= 0 {
			got = fields[k].name
		}
		if got != c.want {
			t.Errorf("%s: %v: field %q, want %q", c.name, err, got, c.want)
		}
	}
	fields := []*toolField{{name: toolFieldText}, {name: toolFieldDir}}
	if k := draftField(fields, app.ErrFavoriteRelative, nil); k != 1 {
		t.Errorf("favorite: field %d", k)
	}
}

// TestBadName: the name stands in for "invalid name", which stays when
// there is nothing more to say; another error is kept whole.
func TestBadName(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"a/b", job.ValidName("a/b"), `"a/b": '/' is not allowed`},
		{"..", job.ValidName(".."), `"..": invalid name`},
		{"x", errors.New("other"), `"x": other`},
	} {
		if got := badName(c.name, c.err).Error(); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestCreateFolderBadName: the hint of the command has the name and why.
func TestCreateFolderBadName(t *testing.T) {
	d := filterDriver(t)
	if err := d.runOn(`CreateFolder NAME=".."`); err == nil || err.Error() != `"..": invalid name` {
		t.Errorf("..: %v", err)
	}
	if err := d.runOn(`CreateFolder NAME="  "`); err == nil || err.Error() != `"  ": must not be blank` {
		t.Errorf("blank: %v", err)
	}
}

// TestCriterionReason: the fields of the panels "Filter" and "Search" show
// why without the name of the criterion.
func TestCriterionReason(t *testing.T) {
	d := filterDriver(t)
	for j, f := range searchFields {
		if f.key != "SIZE" {
			continue
		}
		const want = `invalid size "abc"`
		if got := check(j, "abc"); got == nil || got.Error() != want {
			t.Errorf("Search: %q", got)
		}
		if got := new(advPanel).set(d.u.lister(), f.key, "abc"); got == nil || got.Error() != want {
			t.Errorf("Filter: %q", got)
		}
		if got := new(advPanel).set(d.u.lister(), "EXT", "a:b"); got == nil || got.Error() != `invalid extension "a:b"` {
			t.Errorf("Filter, extension: %q", got)
		}
		return
	}
	t.Fatal("no field for SIZE")
}

// TestAskUnverifiedReason: the question has only the reason, also of an
// error around it.
func TestAskUnverifiedReason(t *testing.T) {
	d := filterDriver(t)
	d.u.askUnverified("v9", fmt.Errorf("x: %w", update.UnverifiedError{Reason: errors.New("no log")}))
	if !strings.HasPrefix(d.u.dlg.Text, "DuxNav v9 could not be verified:\nno log\n\n") {
		t.Errorf("text %q", d.u.dlg.Text)
	}
}

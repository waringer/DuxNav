package elevate

import (
	"strings"
	"testing"
)

// TestMessagesKeepBackslash: a refused path is shown as given, not escaped
// as in Go source.
func TestMessagesKeepBackslash(t *testing.T) {
	dirs := &folders{roots: []string{tp("job")}}
	outside := tp("other") + `\x`
	for _, c := range []struct {
		err  error
		want string
	}{
		{validRoots([]string{`rel\x`}), `"rel\x"`},
		{checkRequest(request{Op: opMkdir, Path: `rel\x`}, dirs, nil), `"rel\x"`},
		{checkRequest(request{Op: opStat, Path: tp("job"), Path2: `..\/x`}, dirs, nil), `"..\/x"`},
		{checkRequest(request{Op: opMkdir, Path: outside}, dirs, nil), `"` + outside + `"`},
	} {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%v, want %s", c.err, c.want)
		}
	}
}

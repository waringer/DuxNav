package samefile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestSameNetworkError: an unreachable server leaves the answer unknown. Go
// counts ERROR_BAD_NETPATH as fs.ErrNotExist, which would settle it.
func TestSameNetworkError(t *testing.T) {
	root, err := platform.FinalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	x, y, link := filepath.Join(a, "x"), filepath.Join(b, "y"), filepath.Join(b, "link")
	for _, p := range []string{x, y} {
		os.Mkdir(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, away := range []error{windows.ERROR_BAD_NETPATH, windows.ERROR_NETNAME_DELETED} {
		for _, c := range []struct {
			name string
			f    fake
		}{
			{"ID", fake{id: map[string]error{y: away}}},
			{"folder", fake{noID: true, final: map[string]error{b: away}}},
		} {
			if same, err := c.f.checker(false).Same(x, y, false); same || !errors.Is(err, away) {
				t.Errorf("%s: %v, %v; want unknown: %v", c.name, same, err, away)
			}
		}
	}
	symlink(t, x, link)
	away := error(windows.ERROR_BAD_NETPATH)
	f := fake{final: map[string]error{link: away}}
	if same, err := f.checker(false).Same(link, y, true); same || !errors.Is(err, away) {
		t.Errorf("end of the link: %v, %v; want unknown", same, err)
	}
}

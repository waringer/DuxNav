package thumbs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestReasonText: why there is no cache on disk has a translation.
func TestReasonText(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err = Open(file, 1).Err()
	if err == nil {
		t.Fatal("a cache in a file")
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	if got, want := i18n.ErrText(err), "Cache der Miniaturansichten "+file+": "; !strings.HasPrefix(got, want) {
		t.Errorf("German: %q, want %q…", got, want)
	}
}

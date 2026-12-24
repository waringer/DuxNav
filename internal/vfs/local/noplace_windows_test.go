package local

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestRemoveNoPlace: where the system cannot tell the place of an entry, FS
// deletes it by its path, read-only ones too, but Exact, for the helper, does
// not, nor does FS with administrator rights. After any other error nobody does.
func TestRemoveNoPlace(t *testing.T) {
	defer func() { removeExact, isElevated = platform.RemoveExact, platform.IsElevated }()
	for _, tt := range []struct {
		name  string
		err   error
		f     interface{ RemoveExact(string) error }
		admin bool
		gone  bool
	}{
		{"FS", platform.ErrNoPlace, FS{}, false, true},
		{"FS as administrator", platform.ErrNoPlace, FS{}, true, false},
		{"Exact", platform.ErrNoPlace, Exact{}, false, false},
		{"FS, behind a link", platform.ErrNotThere, FS{}, false, false},
		{"FS, denied", fs.ErrPermission, FS{}, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			removeExact = func(p string) error { return &fs.PathError{Op: "remove", Path: p, Err: tt.err} }
			isElevated = func() bool { return tt.admin }
			dir := t.TempDir()
			file, sub := filepath.Join(dir, "f.txt"), filepath.Join(dir, "sub")
			if err := os.WriteFile(file, nil, 0o444); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{file, sub} {
				err := tt.f.RemoveExact(p)
				if _, serr := os.Lstat(p); errors.Is(serr, fs.ErrNotExist) != tt.gone {
					t.Errorf("%s: gone %v, want %v", p, !tt.gone, tt.gone)
				}
				if tt.gone && err != nil || !tt.gone && !errors.Is(err, tt.err) {
					t.Errorf("%s: %v", p, err)
				}
			}
		})
	}
}

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs/local"
)

func TestJoinChild(t *testing.T) {
	for _, c := range []struct{ dir, name, want string }{
		{ThisPC, `C:\`, `C:\`},
		{`\\srv`, "Public", `\\srv\Public`},
		{`\\srv\Public`, "sub", `\\srv\Public\sub`},
		{`C:\d`, "x", filepath.Join(`C:\d`, "x")},
	} {
		if runtime.GOOS != "windows" && c.dir == `\\srv\Public` {
			continue // folders in a share: UNC paths are Windows only
		}
		if got := JoinChild(c.dir, c.name); got != c.want {
			t.Errorf("JoinChild(%q, %q) = %q; want %q", c.dir, c.name, got, c.want)
		}
	}
}

// ListFolderFiles keeps the files with the given extensions (any case),
// after the folders.
func TestListFolderFiles(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"sub2", "Sub10"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"b.ICO", "a.dll", "readme.txt", "noext"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := ListFolderFiles(context.Background(), local.FS{}, dir, Visibility{}, []string{".ico", ".dll"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range fs {
		got = append(got, fmt.Sprintf("%s:%v", f.Name, f.File))
	}
	if want := []string{"sub2:false", "Sub10:false", "a.dll:true", "b.ICO:true"}; !slices.Equal(got, want) {
		t.Fatalf("got %v; want %v", got, want)
	}
	fs, err = ListFolderFiles(context.Background(), local.FS{}, dir, Visibility{}, AllFiles)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 6 {
		t.Fatalf("AllFiles: %d entries, want 6", len(fs))
	}
	if fs, _ := ListFolders(context.Background(), local.FS{}, dir, Visibility{}); len(fs) != 2 {
		t.Fatalf("ListFolders: %d entries", len(fs))
	}
}

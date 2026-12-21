package job

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs/local"
)

// linkTree creates in root/a a link to a file, one to a folder and a folder
// with a link to nowhere, and returns them; root/b is empty.
func linkTree(t *testing.T, root string) []string {
	t.Helper()
	write(t, filepath.Join(root, "c", "file"), "data")
	if err := os.Mkdir(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(root, "a")
	symlink(t, `..\c\file`, filepath.Join(a, "f"))
	symlink(t, filepath.Join(root, "c"), filepath.Join(a, "d"))
	symlink(t, `no\where`, filepath.Join(a, "sub", "n"))
	return []string{filepath.Join(a, "f"), filepath.Join(a, "d"), filepath.Join(a, "sub")}
}

// wantLinks checks the links of linkTree in root/b, and that the sources
// are gone after a move.
func wantLinks(t *testing.T, root string, moved bool) {
	t.Helper()
	for n, want := range map[string]string{"f": `..\c\file`, "d": filepath.Join(root, "c"), `sub\n`: `no\where`} {
		if got, err := os.Readlink(filepath.Join(root, "b", n)); err != nil || got != want {
			t.Errorf("%s leads to %q, %v, want %q", n, got, err, want)
		}
		if _, err := os.Lstat(filepath.Join(root, "a", n)); (err != nil) != moved {
			t.Errorf("source %s: %v", n, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "c", "file")); err != nil || string(b) != "data" {
		t.Errorf("target of the links: %q, %v", b, err)
	}
}

// TestSymlinksCopied: links are copied and moved to another volume as they
// are, without a question.
func TestSymlinksCopied(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		root := t.TempDir()
		src := linkTree(t, root)
		q := newQueue(t, Config{Volume: byTop(root)})
		noErrors(t, run(t, q, Spec{Kind: kind, Sources: src, Dest: filepath.Join(root, "b")}))
		wantLinks(t, root, kind == Move)
	}
}

// linkDenyFS has no right to create symbolic links.
type linkDenyFS struct{ local.FS }

func (linkDenyFS) CopyFile(context.Context, string, string, bool, func(int64, int64)) error {
	return fs.ErrPermission
}
func (linkDenyFS) CopyDirLink(string, string) error { return fs.ErrPermission }

// TestSymlinksElevated: without the right, "Retry as admin" copies them.
func TestSymlinksElevated(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		root := t.TempDir()
		src := linkTree(t, root)
		q := newQueue(t, Config{FS: linkDenyFS{}, Volume: byTop(root), Elevate: pipeElevate(t)})
		id := q.Add(Spec{Kind: kind, AskErrors: true, Sources: src, Dest: filepath.Join(root, "b")})
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		noErrors(t, wait(t, q, id))
		wantLinks(t, root, kind == Move)
	}
}

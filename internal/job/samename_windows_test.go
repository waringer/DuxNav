package job

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// "ſ" and "s" are two names for Windows, though Go folds them.

func TestOtherLetterCopy(t *testing.T) {
	root := t.TempDir()
	files(t, root, "s.txt", "\u017f.txt")
	write(t, filepath.Join(root, "s", "in"), "in")
	os.Mkdir(filepath.Join(root, "\u017f"), 0o755)
	q := newQueue(t, Config{})
	// Into a folder that differs from the source only in that letter.
	into := filepath.Join(root, "\u017f")
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{
		filepath.Join(root, "s"), filepath.Join(root, "s.txt"), filepath.Join(root, "\u017f.txt")}, Dest: into}))
	if got, want := tree(t, into), []string{"s.txt=s.txt", "s/", "s/in=in", "\u017f.txt=\u017f.txt"}; !sameTree(got, want) {
		t.Errorf("tree %+q, want %+q", got, want)
	}
}

// sameTree compares trees in any order and with either separator.
func sameTree(a, b []string) bool {
	norm := func(s []string) []string {
		var out []string
		for _, e := range s {
			if e = filepath.ToSlash(e); e[len(e)-1] != '/' {
				out = append(out, e)
			}
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(norm(a), norm(b))
}

func TestOtherLetterBulkRename(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "s", "\u017f", "a")
	q := newQueue(t, Config{FS: &bulkFS{}})
	noErrors(t, run(t, q, bulkSpec(dir, []string{"s", "\u017f", "a"}, []string{"\u017f", "x", "s"})))
	if got, want := tree(t, dir), []string{"s=a", "x=\u017f", "\u017f=s"}; !sameTree(got, want) {
		t.Errorf("tree %+q, want %+q", got, want)
	}
}

func TestOtherLetterRoots(t *testing.T) {
	a, b := `C:\up\s`, "C:\\up\\\u017f"
	entries, _ := Spec{Kind: Delete, Sources: []string{a, b, `c:\UP\S`}}.roots()
	if !slices.Contains(entries, a) || !slices.Contains(entries, b) || slices.Contains(entries, `c:\UP\S`) {
		t.Errorf("entries %+q", entries)
	}
	if Within(b+`\x`, a) || !Within("C:\\\u2c6f\\x", "C:\\\u0250") {
		t.Error("Within")
	}
}

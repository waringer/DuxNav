package job

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDeniedOriginJunction: the helper removes a junction in an original,
// not what it leads to.
func TestDeniedOriginJunction(t *testing.T) {
	f, secret, dst := lockedDir(t)
	out := filepath.Join(filepath.Dir(secret), "outside")
	write(t, filepath.Join(out, "keep.txt"), "k")
	junction(t, filepath.Join(secret, "dir", "j"), out)
	q := newQueue(t, f.originConfig(t))
	id := q.Add(stagedMove(t, secret, dst))
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id))
	if exists(filepath.Join(secret, "dir")) {
		t.Error("original stays")
	}
	if b, _ := os.ReadFile(filepath.Join(out, "keep.txt")); string(b) != "k" {
		t.Error("the target of the junction was emptied")
	}
}

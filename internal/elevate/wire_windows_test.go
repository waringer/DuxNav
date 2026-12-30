package elevate

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

var updateWire = flag.Bool("update", false, "write testdata/wire.txt")

// TestWireForms: what errors of the helper say in English and are, by
// errors.Is and errors.As, after the way over the wire. Text and identities
// did not change when the wire began to carry how errors are put together (I1c3),
// apart from words around a reason, of which now those inside a PathError or
// LinkError are kept and those around one are left out.
func TestWireForms(t *testing.T) {
	known := []struct {
		name string
		err  error
	}{
		{"canceled", context.Canceled}, {"declined", ErrDeclined}, {"nobin", ErrNoBin},
		{"device", ErrDevicePath}, {"outside", ErrOutsideJob}, {"notleased", ErrNotLeased},
		{"readonly", ErrReadOnly}, {"foreign", ErrForeignLink}, {"notthere", platform.ErrNotThere},
		{"otherentry", platform.ErrOtherEntry}, {"noplace", platform.ErrNoPlace}, {"volume", vfs.ErrCrossVolume},
		{"permission", fs.ErrPermission}, {"notexist", fs.ErrNotExist}, {"exist", fs.ErrExist},
		{"unsupported", errors.ErrUnsupported},
	}
	errs := append(known[:len(known):len(known)], []struct {
		name string
		err  error
	}{
		{"errno 5", syscall.Errno(5)}, {"errno 32", syscall.Errno(32)}, {"errno 448", syscall.Errno(448)},
		{"odd", errors.New("odd")},
	}...)
	forms := []struct {
		name string
		make func(error) error
	}{
		{"alone", func(err error) error { return err }},
		{"path", func(err error) error { return &fs.PathError{Op: "open", Path: `C:\a`, Err: err} }},
		{"link", func(err error) error { return &os.LinkError{Op: "copy", Old: `C:\a`, New: `C:\b`, Err: err} }},
		{"wrap", func(err error) error { return fmt.Errorf("why: %w", err) }},
		{"path wrap", func(err error) error {
			return &fs.PathError{Op: "open", Path: `C:\a`, Err: fmt.Errorf("why: %w", err)}
		}},
		{"wrap path", func(err error) error {
			return fmt.Errorf("why: %w", &fs.PathError{Op: "open", Path: `C:\a`, Err: err})
		}},
	}
	var b strings.Builder
	for _, e := range errs {
		for _, f := range forms {
			got := toWire(f.make(e.err)).err()
			fmt.Fprintf(&b, "%s, %s: %s |", e.name, f.name, got)
			for _, k := range known {
				if errors.Is(got, k.err) {
					b.WriteString(" " + k.name)
				}
			}
			var pe *fs.PathError
			var le *os.LinkError
			var en syscall.Errno
			if errors.As(got, &pe) {
				b.WriteString(" +path " + pe.Path)
			}
			if errors.As(got, &le) {
				b.WriteString(" +link " + le.Old + " " + le.New)
			}
			if errors.As(got, &en) {
				fmt.Fprintf(&b, " +errno %d", uint32(en))
			}
			b.WriteString("\n")
		}
	}
	const file = "testdata/wire.txt"
	if *updateWire {
		if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i, line := range strings.Split(b.String(), "\n") {
		if i >= len(want) || line != want[i] {
			t.Errorf("line %d: %s", i+1, line)
			if i < len(want) {
				t.Logf("   want: %s", want[i])
			}
		}
	}
}

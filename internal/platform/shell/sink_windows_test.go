//go:build windows

package shell

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

// The shell reports a failed item (with FOF_NOERRORUI) only to the sink;
// it must be kept, unlike a cancel by the user.
func TestSinkKeepsFailedItem(t *testing.T) {
	s := newDeleteSink(context.Background(), nil)
	defer s.close()
	sinkPostDeleteItem(s.ptr(), 0, 0, copyEngineUserCancelled, 0)
	if s.failed != 0 {
		t.Fatalf("a cancel by the user was kept as failure %#x", s.failed)
	}
	sinkPostDeleteItem(s.ptr(), 0, 0, 0x80070005, 0) // E_ACCESSDENIED
	sinkPostDeleteItem(s.ptr(), 0, 0, 0x80070002, 0) // a later one does not replace it
	if s.failed != 0x80070005 {
		t.Fatalf("failed = %#x, want 0x80070005", s.failed)
	}
}

func TestItemError(t *testing.T) {
	for _, c := range []struct {
		hr   uintptr
		want error
	}{
		{0x80070005, fs.ErrPermission},
		{copyEngineAccessDeniedSrc, fs.ErrPermission},
		{copyEngineAccessDeniedDest, fs.ErrPermission},
		{0x80070002, fs.ErrNotExist},
	} {
		if err := itemError(`C:\x`, c.hr); !errors.Is(err, c.want) {
			t.Errorf("itemError(%#x) = %v, want %v", c.hr, err, c.want)
		}
	}
	if err := itemError("", 0x80004005); err == nil || errors.Is(err, fs.ErrPermission) {
		t.Errorf("itemError(E_FAIL) = %v", err)
	}
}

// An item the shell would not put into the recycle bin stops the operation
// before it is deleted permanently.
func TestSinkStopsWithoutBin(t *testing.T) {
	s := newDeleteSink(context.Background(), nil)
	defer s.close()
	if hr := sinkPreDeleteItem(s.ptr(), 0x282, 0); hr != 0 || s.noBin { // the flags seen on NTFS
		t.Fatalf("with a recycle bin: %#x, noBin %v", hr, s.noBin)
	}
	if hr := sinkPreDeleteItem(s.ptr(), 0x202, 0); hr != copyEngineUserCancelled || !s.noBin { // on WSL
		t.Fatalf("without a recycle bin: %#x, noBin %v", hr, s.noBin)
	}
}

// A sink that is not known any more allows no deletion: nobody could tell
// whether the item goes to the recycle bin.
func TestSinkClosedStops(t *testing.T) {
	s := newDeleteSink(context.Background(), nil)
	s.close()
	if hr := sinkPreDeleteItem(s.ptr(), 0x282, 0); hr != copyEngineUserCancelled {
		t.Fatalf("after close: %#x", hr)
	}
}

//go:build windows

package platform

import (
	"io/fs"
	"testing"

	"golang.org/x/sys/windows"
)

func TestIsNetworkError(t *testing.T) {
	for err, want := range map[error]bool{
		&fs.PathError{Op: "open", Path: `U:\`, Err: windows.ERROR_BAD_NETPATH}:     true, // samba stopped
		windows.ERROR_NETNAME_DELETED:                                              true,
		&netError{code: uint32(windows.ERROR_BAD_NET_NAME), text: "x"}:             true,
		&fs.PathError{Op: "open", Path: `C:\x`, Err: windows.ERROR_FILE_NOT_FOUND}: false,
		windows.ERROR_ACCESS_DENIED:                                                false,
	} {
		if got := IsNetworkError(err); got != want {
			t.Errorf("IsNetworkError(%v) = %v, want %v", err, got, want)
		}
	}
}

// The disconnected drive icon differs from the network drive one (Explorer's
// red cross) and can be drawn.
func TestStockIconIndex(t *testing.T) {
	done, err := IconThread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	id, err := StockIconIndex(SIIDDriveNetDisabled)
	if err != nil {
		t.Fatal(err)
	}
	net, err := StockIconIndex(9) // SIID_DRIVENET
	if err != nil {
		t.Fatal(err)
	}
	if id == net {
		t.Errorf("disconnected and network drive share icon %d", id)
	}
	if img, err := IconImage(id, 16); err != nil || img.Bounds().Dx() != 16 {
		t.Errorf("IconImage = %v, %v", img, err)
	}
	t.Logf("disconnected %d, network %d", id.Index(), net.Index())
}

//go:build windows

package clip

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
	"time"
)

func TestDropFilesRoundtrip(t *testing.T) {
	paths := []string{`C:\a b\Ümläut.txt`, `\server\share\x`, `D:\😀`}
	if got := decodeDropFiles(encodeDropFiles(paths)); !slices.Equal(got, paths) {
		t.Fatalf("%q", got)
	}
}

func TestDecodeDIB(t *testing.T) {
	// 2x2, 24 bit, bottom-up: bottom row red, blue; top row green, white.
	b := make([]byte, 40, 40+16)
	le := binary.LittleEndian
	le.PutUint32(b[0:], 40)
	le.PutUint32(b[4:], 2)
	le.PutUint32(b[8:], 2)
	le.PutUint16(b[12:], 1)
	le.PutUint16(b[14:], 24)
	b = append(b, 0, 0, 255, 255, 0, 0, 0, 0) // bottom row (BGR) + padding
	b = append(b, 0, 255, 0, 255, 255, 255, 0, 0)
	img, err := decodeDIB(b)
	if err != nil {
		t.Fatal(err)
	}
	r, g, bl, _ := img.At(0, 1).RGBA()
	if r>>8 != 255 || g != 0 || bl != 0 {
		t.Fatalf("bottom-left %v", img.At(0, 1))
	}
	if r, _, _, a := img.At(1, 0).RGBA(); r>>8 != 255 || a>>8 != 255 {
		t.Fatalf("top-right %v", img.At(1, 0))
	}
}

// The real clipboard is only touched on request, it would destroy what the
// developer copied.
func TestClipboardRoundtrip(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_CLIPBOARD") == "" {
		t.Skip("set DUXNAV_TEST_CLIPBOARD=1 to use the real clipboard")
	}
	paths := []string{`C:\x.txt`, `C:\y`}
	for _, cut := range []bool{false, true} {
		start := time.Now()
		if err := WriteFiles(paths, cut); err != nil {
			t.Fatal(err)
		}
		// A Gio window as owner made this wait for a timeout (seconds).
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Fatalf("writing took %v", d)
		}
		if !Available().Files {
			t.Fatal("not available")
		}
		got, move, err := ReadFiles()
		if err != nil || !slices.Equal(got, paths) || move != cut {
			t.Fatalf("%v %v %v", got, move, err)
		}
	}
	seq := Sequence()
	ClearIf(seq)
	if Available().Files {
		t.Fatal("not cleared")
	}
}

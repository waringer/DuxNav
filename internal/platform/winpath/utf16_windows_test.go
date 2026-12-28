package winpath

import (
	"testing"

	"golang.org/x/sys/windows"
)

// FromUTF16 gives what the syscall package does, and the same units come back.
func TestFromUTF16(t *testing.T) {
	for _, u := range [][]uint16{
		{'a'},
		{'a', 0xFC, 0x20AC, 0xFFFD},
		{0xD83D, 0xDE00, 'x'},
		{0xD83D},
		{0xD83D, 'x'},
		{'x', 0xDE00},
		{0xDE00, 0xD83D},
		{0xD83D, 0xD83D, 0xDE00},
	} {
		got := FromUTF16(u)
		if want := windows.UTF16ToString(u); got != want {
			t.Errorf("%x: % x, want % x", u, got, want)
		}
		back, err := windows.UTF16FromString(got)
		if err != nil || windows.UTF16ToString(back) != got || len(back) != len(u)+1 {
			t.Errorf("%x: back %x, %v", u, back, err)
		}
	}
	if got := FromUTF16(nil); got != "" {
		t.Errorf("nothing is %q", got)
	}
}

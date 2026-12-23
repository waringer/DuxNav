package app

import "testing"

// A link to \x leads to the root of its own drive, a relative one starts in
// its folder.
func TestLinkTargetRooted(t *testing.T) {
	fakeLinks(t, map[string]string{
		`D:\a\root`: `\x`, `D:\a\rel`: `..\x.`, `D:\a\full`: `E:\x`, `\\srv\share\a\root`: `\x`,
	})
	for link, want := range map[string]string{
		`D:\a\root`: `D:\x`, `D:\a\rel`: `D:\x.`, `D:\a\full`: `E:\x`, `\\srv\share\a\root`: `\\srv\share\x`, `D:\a\none`: "",
	} {
		if got := linkTarget(link); got != want {
			t.Errorf("%s leads to %q, want %q", link, got, want)
		}
	}
}

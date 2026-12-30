//go:build windows

package platform

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestErrorTextGerman: German texts come for every German tag if Windows has
// the files, whatever its own language is.
func TestErrorTextGerman(t *testing.T) {
	const german = 0x407
	want := systemMessage(uint32(windows.ERROR_SHARING_VIOLATION), german)
	if want == "" {
		t.Skip("this Windows has no German texts")
	}
	for _, tag := range []string{"de", "de-DE", "de-AT", "de"} { // the last one is kept
		if got := ErrorText(uint32(windows.ERROR_SHARING_VIOLATION), tag); got != want {
			t.Errorf("%s: %q, want %q", tag, got, want)
		}
	}
}

func TestErrorTextFallback(t *testing.T) {
	code := uint32(windows.ERROR_SHARING_VIOLATION)
	own := systemMessage(code, 0)
	if own == "" {
		t.Fatal("no text at all")
	}
	for _, tag := range []string{"", "x-pseudo", "tlh", "a\x00b"} {
		if got := ErrorText(code, tag); got != own {
			t.Errorf("%q: %q, want %q", tag, got, own)
		}
	}
	if got := ErrorText(1<<29+1, "de"); got != "" {
		t.Errorf("unknown code: %q", got)
	}
}

func TestLanguageID(t *testing.T) {
	for tag, want := range map[string]uint32{"de": 0x407, "de-AT": 0xc07, "zh-Hans": 0x804, "": 0, "x-pseudo": 0} {
		if got := languageID(tag); got != want {
			t.Errorf("%q: %#x, want %#x", tag, got, want)
		}
	}
}

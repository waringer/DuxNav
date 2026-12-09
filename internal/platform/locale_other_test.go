//go:build !windows

package platform

import "testing"

func TestPosixLocaleTag(t *testing.T) {
	for in, want := range map[string]string{"de_DE.UTF-8": "de-DE", "sv_SE@euro": "sv-SE", "C": "", "POSIX": "", "en": "en"} {
		if got := posixLocaleTag(in); got != want {
			t.Errorf("posixLocaleTag(%q) = %q, want %q", in, got, want)
		}
	}
}

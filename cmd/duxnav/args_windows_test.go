package main

import (
	"path/filepath"
	"testing"
)

// TestStartArg: a drive root from `"duxnav.exe" "%V"` arrives as `B:"`
// and must open B:\, not a new folder each time (W1b).
func TestStartArg(t *testing.T) {
	for in, want := range map[string]string{
		`B:"`:         `B:\`,
		`B:\`:         `B:\`,
		`B:`:          `B:\`,
		`C:\Temp\x\`:  `C:\Temp\x`,
		`C:\Temp\x\"`: `C:\Temp\x`,
		``:            ``,
	} {
		if got := startArg(in); got != want {
			t.Errorf("startArg(%q) = %q, want %q", in, got, want)
		}
	}
	dir := t.TempDir()
	t.Chdir(dir)
	for in, want := range map[string]string{
		`foo`:           dir + `\foo`,
		`foo.`:          dir + `\foo.`, // not foo beside it
		`foo `:          dir + `\foo `,
		`.\foo.\x`:      dir + `\foo.\x`,
		`.`:             dir,
		`..`:            filepath.Dir(dir),
		`\foo.`:         filepath.VolumeName(dir) + `\foo.`,
		`\\srv\sh\foo.`: `\\srv\sh\foo.`,

		filepath.VolumeName(dir) + `foo.`:     dir + `\foo.`, // the folder of the drive
		filepath.VolumeName(dir) + `foo.\x `:  dir + `\foo.\x `,
		filepath.VolumeName(dir) + `..\foo. `: filepath.Dir(dir) + `\foo. `,
	} {
		if got := startArg(in); got != want {
			t.Errorf("startArg(%q) = %q, want %q", in, got, want)
		}
	}
}

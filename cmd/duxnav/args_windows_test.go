package main

import "testing"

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
}

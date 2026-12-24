package app

import "testing"

// TestMovedPathAsWindows: a path is in a folder where Windows says so. "ſ" is
// not "s"; "ɐ" and its upper case differ in length.
func TestMovedPathAsWindows(t *testing.T) {
	for _, tt := range []struct {
		p, from, want string
		ok            bool
	}{
		{"C:\\Window\u017f\\a", `C:\Windows`, "", false},
		{"C:\\Window\u017f", `C:\Windows`, "", false},
		{"C:\\\u2c6f\\a", "C:\\\u0250", `D:\to\a`, true},
		{"C:\\\u0250\\a", "C:\\\u2c6f\\", `D:\to\a`, true},
		{`C:\a\`, `c:\A`, `D:\to\`, true},
	} {
		if got, ok := movedPath(tt.p, tt.from, `D:\to`); got != tt.want || ok != tt.ok {
			t.Errorf("movedPath(%+q, %+q) = %+q, %v", tt.p, tt.from, got, ok)
		}
	}
	if samePathKey(`C:\s`) == samePathKey("C:\\\u017f") || pathKey(`C:\s`) == pathKey("C:\\\u017f") {
		t.Error("the keys of two folders are the same")
	}
}

// TestRemovedLockAsWindows: the lock goes to the folder above the deleted one,
// also if that is spelled in another length.
func TestRemovedLockAsWindows(t *testing.T) {
	l := &Lister{LockPath: "C:\\up\\\u0250\u0250\\in", Path: `D:\x`}
	l.removed(newGoneIndex([]string{"C:\\up\\\u2c6f\u2c6f"}))
	if l.LockPath != `C:\up` {
		t.Errorf("lock at %+q", l.LockPath)
	}
}

package rename

import (
	"strings"
	"testing"
)

// applyStep runs s on in (a folder if dir).
func applyStep(s Step, in string, dir bool) string {
	c := Ctx{Item: Item{Name: in, Dir: dir}}
	return s.Apply(&c, in)
}

func TestRemove(t *testing.T) {
	for _, tc := range []struct {
		name     string
		r        Remove
		dir      bool
		in, want string
	}{
		{"start", Remove{Count: 2, Scope: ScopeName}, false, "abcd.txt", "cd.txt"},
		{"at", Remove{Count: 2, At: 1, Scope: ScopeName}, false, "abcd.txt", "ad.txt"},
		{"beyond", Remove{Count: 9, At: 2, Scope: ScopeName}, false, "abcd.txt", "ab.txt"},
		{"at beyond", Remove{Count: 1, At: 9, Scope: ScopeName}, false, "abcd.txt", "abcd.txt"},
		{"from end", Remove{Count: 2, FromEnd: true, Scope: ScopeName}, false, "abcd.txt", "ab.txt"},
		{"from end at", Remove{Count: 1, At: 1, FromEnd: true, Scope: ScopeName}, false, "abcd.txt", "abd.txt"},
		{"from end beyond", Remove{Count: 9, At: 1, FromEnd: true, Scope: ScopeName}, false, "abcd.txt", "d.txt"},
		{"from end at beyond", Remove{Count: 1, At: 9, FromEnd: true, Scope: ScopeName}, false, "abcd.txt", "abcd.txt"},
		{"zero", Remove{Count: 0, At: 1, Scope: ScopeName}, false, "abcd.txt", "abcd.txt"},
		{"runes", Remove{Count: 1, At: 1, Scope: ScopeName}, false, "äöü.txt", "äü.txt"},
		{"runes from end", Remove{Count: 1, FromEnd: true, Scope: ScopeName}, false, "äöü.txt", "äö.txt"},
		{"whole", Remove{Count: 2, FromEnd: true, Scope: ScopeWhole}, false, "abcd.txt", "abcd.t"},
		{"ext", Remove{Count: 1, Scope: ScopeExt}, false, "a.jpeg", "a.peg"},
		{"ext from end", Remove{Count: 2, FromEnd: true, Scope: ScopeExt}, false, "a.jpeg", "a.jp"},
		{"ext none", Remove{Count: 1, Scope: ScopeExt}, false, "readme", "readme"},
		{"folder", Remove{Count: 2, FromEnd: true, Scope: ScopeName}, true, "ab.cd", "ab."},
		{"dotfile", Remove{Count: 1, Scope: ScopeName}, false, ".gitignore", "gitignore"},
	} {
		r, err := NewRemove(tc.r)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := applyStep(r, tc.in, tc.dir); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestInsert(t *testing.T) {
	for _, tc := range []struct {
		name     string
		i        Insert
		dir      bool
		in, want string
	}{
		{"start", Insert{Text: "x", Scope: ScopeName}, false, "abc.txt", "xabc.txt"},
		{"at", Insert{Text: "x", At: 1, Scope: ScopeName}, false, "abc.txt", "axbc.txt"},
		{"beyond", Insert{Text: "x", At: 9, Scope: ScopeName}, false, "abc.txt", "abcx.txt"},
		{"from end", Insert{Text: "x", FromEnd: true, Scope: ScopeName}, false, "abc.txt", "abcx.txt"},
		{"from end at", Insert{Text: "x", At: 1, FromEnd: true, Scope: ScopeName}, false, "abc.txt", "abxc.txt"},
		{"from end beyond", Insert{Text: "x", At: 9, FromEnd: true, Scope: ScopeName}, false, "abc.txt", "xabc.txt"},
		{"runes", Insert{Text: "-", At: 2, Scope: ScopeName}, false, "äöü.txt", "äö-ü.txt"},
		{"empty", Insert{At: 1, Scope: ScopeName}, false, "abc.txt", "abc.txt"},
		{"whole", Insert{Text: "x", FromEnd: true, Scope: ScopeWhole}, false, "abc.txt", "abc.txtx"},
		{"ext", Insert{Text: "x", Scope: ScopeExt}, false, "a.txt", "a.xtxt"},
		{"ext none", Insert{Text: "x", Scope: ScopeExt}, false, "readme", "readme"},
		{"folder", Insert{Text: "x", FromEnd: true, Scope: ScopeName}, true, "ab.cd", "ab.cdx"},
	} {
		i, err := NewInsert(tc.i)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := applyStep(i, tc.in, tc.dir); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestTrim(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tr       Trim
		dir      bool
		in, want string
	}{
		{"both", Trim{Start: true, End: true, Scope: ScopeName}, false, "  a b  .txt", "a b.txt"},
		{"start", Trim{Start: true, Scope: ScopeName}, false, "  a  .txt", "a  .txt"},
		{"end", Trim{End: true, Scope: ScopeName}, false, "  a  .txt", "  a.txt"},
		{"none", Trim{Chars: "_", Scope: ScopeName}, false, "_a_.txt", "_a_.txt"},
		{"chars", Trim{Chars: "_-", Start: true, End: true, Scope: ScopeName}, false, "_- a -_.txt", "a.txt"},
		{"chars start", Trim{Chars: "_-", Start: true, Scope: ScopeName}, false, "_-a-_.txt", "a-_.txt"},
		{"chars end", Trim{Chars: "_-", End: true, Scope: ScopeName}, false, "_-a-_.txt", "_-a.txt"},
		{"inner kept", Trim{Chars: "_", Start: true, End: true, Scope: ScopeName}, false, "_a_b_.txt", "a_b.txt"},
		{"runes", Trim{Chars: "–", Start: true, Scope: ScopeName}, false, "––a.txt", "a.txt"},
		{"whole", Trim{Chars: "~", End: true, Scope: ScopeWhole}, false, "a.txt~", "a.txt"},
		{"ext", Trim{Start: true, End: true, Scope: ScopeExt}, false, "a . txt ", "a .txt"},
		{"ext none", Trim{Start: true, Scope: ScopeExt}, false, " readme", " readme"},
		{"folder", Trim{Chars: ".", End: true, Scope: ScopeName}, true, "ab.", "ab"},
	} {
		tr, err := NewTrim(tc.tr)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := applyStep(tr, tc.in, tc.dir); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestCharsInvalid(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{second(NewRemove(Remove{Count: -1})), "count must be a number from 0 to 255"},
		{second(NewRemove(Remove{Count: maxAt + 1})), "count must be"},
		{second(NewRemove(Remove{At: -1})), "position must be a number from 0 to 255"},
		{second(NewRemove(Remove{At: maxAt + 1})), "position must be"},
		{second(NewRemove(Remove{Scope: ScopeExt + 1})), "unknown scope"},
		{second(NewInsert(Insert{At: -1})), "position must be a number from 0 to 255"},
		{second(NewInsert(Insert{At: maxAt + 1})), "position must be"},
		{second(NewInsert(Insert{Scope: ScopeExt + 1})), "unknown scope"},
		{second(NewTrim(Trim{Scope: ScopeExt + 1})), "unknown scope"},
	} {
		if tc.err == nil || !strings.HasPrefix(tc.err.Error(), tc.want) {
			t.Errorf("%v, want %q", tc.err, tc.want)
		}
	}
	if _, err := NewRemove(Remove{Count: maxAt, At: maxAt, Scope: ScopeExt}); err != nil {
		t.Error(err)
	}
	if _, err := NewInsert(Insert{At: maxAt, Scope: ScopeExt}); err != nil {
		t.Error(err)
	}
}

func second[T any](_ T, err error) error { return err }

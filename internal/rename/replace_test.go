package rename

import (
	"strings"
	"testing"
)

func TestReplace(t *testing.T) {
	for _, tc := range []struct {
		name       string
		find, repl string
		o          ReplaceOptions
		dir        bool
		in, want   string
	}{
		{"literal all", "_", " ", ReplaceOptions{}, false, "a_b_c.txt", "a b c.txt"},
		{"literal first", "_", " ", ReplaceOptions{First: true}, false, "a_b_c.txt", "a b_c.txt"},
		{"ignore case", "ab", "x", ReplaceOptions{}, false, "AB-ab-Ab.txt", "x-x-x.txt"},
		{"match case", "ab", "x", ReplaceOptions{MatchCase: true}, false, "AB-ab-Ab.txt", "AB-x-Ab.txt"},
		{"dot literal", ".", "-", ReplaceOptions{}, false, "a.b.txt", "a-b-txt"},
		{"dollar literal", "a", "$1", ReplaceOptions{}, false, "a.txt", "$1.txt"},
		{"dollar first literal", "a", "$1", ReplaceOptions{First: true}, false, "aa.txt", "$1a.txt"},
		{"regex groups", `(\d+)-(\w+)`, "$2-$1", ReplaceOptions{Regex: true}, false, "12-ab.txt", "ab-12.txt"},
		{"regex groups underscore", `(\d+)_(\w+)`, "$2_$1", ReplaceOptions{Regex: true}, false, "12_ab.txt", "ab_12.txt"},
		{"regex group letter", `(\d+)`, "$1x", ReplaceOptions{Regex: true}, false, "a12.txt", "a12x.txt"},
		{"regex group two digits", `(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)`, "$10$1", ReplaceOptions{Regex: true}, false, "abcdefghij.txt", "ja.txt"},
		{"regex group digit", `(\d+)_(\w+)`, "$20$1", ReplaceOptions{Regex: true}, false, "12_ab.txt", "ab012.txt"},
		{"regex group digit first", `(\d+)_(\w+)`, "$20$1", ReplaceOptions{Regex: true, First: true}, false, "12_ab.txt", "ab012.txt"},
		{"regex group zero", `b`, "<$0>", ReplaceOptions{Regex: true}, false, "abc.txt", "a<b>c.txt"},
		{"regex group zero digit", `b`, "$01", ReplaceOptions{Regex: true}, false, "abc.txt", "ab1c.txt"},
		{"regex group missing", `(a)`, "$5x", ReplaceOptions{Regex: true}, false, "ab.txt", "xb.txt"},
		{"regex group long number", `(a)`, "$1999999999999999999999", ReplaceOptions{Regex: true}, false, "ab.txt", "a999999999999999999999b.txt"},
		{"regex group braced", `(\d+)_(\w+)`, "${2}0", ReplaceOptions{Regex: true}, false, "12_ab.txt", "ab0.txt"},
		{"regex dollar dollar", `(\d)`, "$$1", ReplaceOptions{Regex: true}, false, "a1.txt", "a$1.txt"},
		{"regex trailing dollar", `\d`, "x$", ReplaceOptions{Regex: true}, false, "a1.txt", "ax$.txt"},
		{"regex named", `(?P<n>\d+)`, "#${n}", ReplaceOptions{Regex: true}, false, "a1b22.txt", "a#1b#22.txt"},
		{"regex named bare", `(?P<n>\d+)`, "#$n.", ReplaceOptions{Regex: true}, false, "a1.txt", "a#1..txt"},
		{"regex first underscore", `(\d)(\d)`, "$2_$1", ReplaceOptions{Regex: true, First: true}, false, "12-34.txt", "2_1-34.txt"},
		{"regex first", `\d`, "_", ReplaceOptions{Regex: true, First: true}, false, "a12.txt", "a_2.txt"},
		{"regex first groups", `(\d)(\d)`, "$2$1", ReplaceOptions{Regex: true, First: true}, false, "12-34.txt", "21-34.txt"},
		{"regex ignore case", `q+`, "y", ReplaceOptions{Regex: true}, false, "aQqb.txt", "ayb.txt"},
		{"name only", "t", "T", ReplaceOptions{Scope: ScopeName}, false, "test.txt", "TesT.txt"},
		{"ext only", ".JPG", ".jpg", ReplaceOptions{Scope: ScopeExt, MatchCase: true}, false, "a.JPG.JPG", "a.JPG.jpg"},
		{"ext of folder", "a", "b", ReplaceOptions{Scope: ScopeExt}, true, "x.a", "x.a"},
		{"name of folder", "a", "b", ReplaceOptions{Scope: ScopeName}, true, "x.a", "x.b"},
		{"ext of dotfile", "git", "x", ReplaceOptions{Scope: ScopeExt}, false, ".gitignore", ".gitignore"},
		{"name of dotfile", "git", "x", ReplaceOptions{Scope: ScopeName}, false, ".gitignore", ".xignore"},
		{"empty find", "", "x", ReplaceOptions{}, false, "a.txt", "a.txt"},
		{"empty find regex", "", "x", ReplaceOptions{Regex: true}, false, "a.txt", "a.txt"},
		{"no match", "z", "y", ReplaceOptions{First: true}, false, "a.txt", "a.txt"},
	} {
		r, err := NewReplace(tc.find, tc.repl, tc.o)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		c := Ctx{Item: Item{Name: tc.in, Dir: tc.dir}}
		if got := r.Apply(&c, tc.in); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestReplaceInvalid(t *testing.T) {
	_, err := NewReplace("(a", "", ReplaceOptions{Regex: true})
	if err == nil || !strings.HasPrefix(err.Error(), "regex: ") || !strings.Contains(err.Error(), "(a") {
		t.Fatalf("error %v", err)
	}
	if _, err := NewReplace("(a", "", ReplaceOptions{}); err != nil {
		t.Fatalf("literal (a: %v", err)
	}
}

// TestReplaceChain: a replace step sees the name of the step before it.
func TestReplaceChain(t *testing.T) {
	p, _ := NewPattern("{name}_{counter}{ext}")
	r, _ := NewReplace("_", "-", ReplaceOptions{})
	rows := Pipeline{p, r}.Preview([]Item{{Name: "a_b.txt"}}, nil)
	if rows[0].New != "a-b-1.txt" {
		t.Fatalf("%q", rows[0].New)
	}
}

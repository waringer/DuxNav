package rename

import (
	"strings"
	"testing"
)

func TestNumber(t *testing.T) {
	base := NumberOptions{Start: 1, Step: 1, Sep: "_"}
	with := func(f func(o *NumberOptions)) NumberOptions {
		o := base
		f(&o)
		return o
	}
	for _, tc := range []struct {
		name     string
		o        NumberOptions
		dir      bool
		index    int
		in, want string
	}{
		{"before", base, false, 0, "a.txt", "1_a.txt"},
		{"before index", base, false, 2, "a.txt", "3_a.txt"},
		{"width", with(func(o *NumberOptions) { o.Width = 3 }), false, 0, "a.txt", "001_a.txt"},
		{"width exceeded", with(func(o *NumberOptions) { o.Width = 2; o.Start = 100 }), false, 0, "a.txt", "100_a.txt"},
		{"start step", with(func(o *NumberOptions) { o.Start = 10; o.Step = 5 }), false, 3, "a.txt", "25_a.txt"},
		{"start zero", with(func(o *NumberOptions) { o.Start = 0 }), false, 0, "a.txt", "0_a.txt"},
		{"down", with(func(o *NumberOptions) { o.Start = 10; o.Step = -1 }), false, 3, "a.txt", "7_a.txt"},
		{"down below zero", with(func(o *NumberOptions) { o.Start = 1; o.Step = -2; o.Width = 3 }), false, 2, "a.txt", "-003_a.txt"},
		{"negative start", with(func(o *NumberOptions) { o.Start = -5; o.Width = 2 }), false, 5, "a.txt", "00_a.txt"},
		{"after", with(func(o *NumberOptions) { o.Pos = NumAfter }), false, 0, "a.txt", "a_1.txt"},
		{"no separator", with(func(o *NumberOptions) { o.Sep = "" }), false, 0, "a.txt", "1a.txt"},
		{"long separator", with(func(o *NumberOptions) { o.Sep = " - "; o.Pos = NumAfter }), false, 0, "a.txt", "a - 1.txt"},
		{"replace", with(func(o *NumberOptions) { o.Pos = NumReplace; o.Width = 3 }), false, 0, "abc.txt", "001.txt"},
		{"at", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 1 }), false, 0, "abc.txt", "a1bc.txt"},
		{"at no separator", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 0 }), false, 0, "abc.txt", "1abc.txt"},
		{"at from end", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 1; o.FromEnd = true }), false, 0, "abc.txt", "ab1c.txt"},
		{"at beyond", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 9 }), false, 0, "abc.txt", "abc1.txt"},
		{"at beyond from end", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 9; o.FromEnd = true }), false, 0, "abc.txt", "1abc.txt"},
		{"at runes", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 2 }), false, 0, "äöü.txt", "äö1ü.txt"},
		{"at runes from end", with(func(o *NumberOptions) { o.Pos = NumAt; o.At = 1; o.FromEnd = true }), false, 0, "äöü.txt", "äö1ü.txt"},
		{"folder after", with(func(o *NumberOptions) { o.Pos = NumAfter }), true, 0, "x.y", "x.y_1"},
		{"folder replace", with(func(o *NumberOptions) { o.Pos = NumReplace }), true, 0, "x.y", "1"},
		{"dotfile after", with(func(o *NumberOptions) { o.Pos = NumAfter }), false, 0, ".gitignore", ".gitignore_1"},
		{"no extension", with(func(o *NumberOptions) { o.Pos = NumAfter }), false, 0, "readme", "readme_1"},
	} {
		n, err := NewNumber(tc.o)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		c := Ctx{Item: Item{Name: tc.in, Dir: tc.dir}, Index: tc.index}
		if got := n.Apply(&c, tc.in); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestNumberInvalid(t *testing.T) {
	for _, tc := range []struct {
		o    NumberOptions
		want string
	}{
		{NumberOptions{Start: -maxCounter - 1, Step: 1}, "start must be a number from -1000000000 to 1000000000"},
		{NumberOptions{Start: maxCounter + 1, Step: 1}, "start must be"},
		{NumberOptions{Start: 1, Step: 0}, "step must be a number from -1000000000 to 1000000000 other than 0"},
		{NumberOptions{Start: 1, Step: maxCounter + 1}, "step must be"},
		{NumberOptions{Start: 1, Step: -maxCounter - 1}, "step must be"},
		{NumberOptions{Start: 1, Step: 1, Width: -1}, "digits must be a number from 0 to 20"},
		{NumberOptions{Start: 1, Step: 1, Width: maxWidth + 1}, "digits must be"},
		{NumberOptions{Start: 1, Step: 1, At: -1}, "position must be a number from 0 to 255"},
		{NumberOptions{Start: 1, Step: 1, At: maxAt + 1}, "position must be"},
		{NumberOptions{Start: 1, Step: 1, Pos: NumReplace + 1}, "unknown position"},
	} {
		if _, err := NewNumber(tc.o); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%+v: %v, want %q", tc.o, err, tc.want)
		}
	}
	for _, o := range []NumberOptions{
		{Start: 0, Step: 1},
		{Start: maxCounter, Step: maxCounter, Width: maxWidth, At: maxAt, Pos: NumReplace},
		{Start: -maxCounter, Step: -maxCounter},
	} {
		if _, err := NewNumber(o); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
}

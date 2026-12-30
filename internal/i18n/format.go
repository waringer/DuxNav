package i18n

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// verb is a placeholder of a format such as %[2]-5s.
type verb struct {
	start, end int   // where it is in the format
	verb       rune  // '%' for %%, which takes no argument
	arg        int   // the argument it shows, from 1
	stars      []int // the arguments that give width and precision
	precise    bool  // with a precision, as %.1f
	long       bool  // width or precision has more than two digits
}

// verbs returns the placeholders of format, false if one of them is wrong.
func verbs(format string) (vs []verb, ok bool) {
	arg := 1
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		v := verb{start: i}
		i++
		skip := func(chars string) {
			for i < len(format) && strings.IndexByte(chars, format[i]) >= 0 {
				i++
			}
		}
		// index reads [n], the argument that comes next.
		index := func() bool {
			if i == len(format) || format[i] != '[' {
				return true
			}
			n, from := 0, i+1
			for i++; i < len(format) && format[i] >= '0' && format[i] <= '9' && n < 1000; i++ {
				n = n*10 + int(format[i]-'0')
			}
			if i == from || i == len(format) || format[i] != ']' || n == 0 {
				return false
			}
			i++
			arg = n
			return true
		}
		// number reads a width or precision.
		number := func() bool {
			if !index() {
				return false
			}
			if i < len(format) && format[i] == '*' {
				i++
				v.stars = append(v.stars, arg)
				arg++
				return true
			}
			from := i
			skip("0123456789")
			v.long = v.long || i-from > 2
			return true
		}
		skip("+-# 0")
		if !number() {
			return vs, false
		}
		if i < len(format) && format[i] == '.' {
			v.precise = true
			i++
			if !number() {
				return vs, false
			}
		}
		if !index() || i == len(format) {
			return vs, false
		}
		r, size := utf8.DecodeRuneInString(format[i:])
		if r != '%' && !unicode.IsLetter(r) {
			return vs, false
		}
		v.verb, v.end = r, i+size
		if r != '%' {
			v.arg = arg
			arg++
		}
		vs = append(vs, v)
		i = v.end - 1
	}
	return vs, true
}

// arguments returns how the placeholders of a format show each argument;
// '*' stands for a width.
func arguments(vs []verb) map[int][]rune {
	args := map[int][]rune{}
	for _, v := range vs {
		for _, s := range v.stars {
			args[s] = append(args[s], '*')
		}
		if v.arg > 0 {
			args[v.arg] = append(args[v.arg], v.verb)
		}
	}
	return args
}

// Placeholders returns how a format shows each of its arguments, which count
// from 1: by their verbs, '*' stands for a width. It returns false if a
// placeholder is wrong.
func Placeholders(format string) (map[int][]rune, bool) {
	vs, ok := verbs(format)
	return arguments(vs), ok
}

// CheckFormat fails if translated does not show the same arguments in the
// same way as text. Their order, width and flags are free, and %s may stand
// for %q, as other languages have other quotes. A width has two digits at
// most, a long one would make a text too large to draw; a precision needs one
// in text, as it can cut an argument off. A text that is no format ("100%",
// "50% off") passes with any translation, whatever its flags are: tools drop
// no-go-format if they do not know it.
func CheckFormat(text, translated string) error {
	vs, ok := verbs(text)
	placeholder := func(v verb) bool { return !strings.HasPrefix(text[v.start:], "% ") }
	if !ok || len(vs) > 0 && !slices.ContainsFunc(vs, placeholder) {
		return nil
	}
	want := arguments(vs)
	precise := map[int]bool{}
	for _, v := range vs {
		precise[v.arg] = precise[v.arg] || v.precise
	}
	if vs, ok = verbs(translated); !ok {
		return errors.New("a placeholder is wrong")
	}
	got := arguments(vs)
	for _, a := range slices.Sorted(maps.Keys(want)) {
		if got[a] == nil {
			return fmt.Errorf("the placeholder %%%c of argument %d is missing", want[a][0], a)
		}
	}
	for _, a := range slices.Sorted(maps.Keys(got)) {
		if want[a] == nil {
			return fmt.Errorf("the placeholder %%%c has no argument %d", got[a][0], a)
		}
		for _, r := range got[a] {
			if !slices.Contains(want[a], r) && (r != 's' || !slices.Contains(want[a], 'q')) {
				return fmt.Errorf("the placeholder of argument %d is %%%c, not %%%c", a, r, want[a][0])
			}
		}
	}
	for _, v := range vs {
		switch p := translated[v.start:v.end]; {
		case v.long:
			return fmt.Errorf("the placeholder %s is too wide", p)
		case v.precise && !precise[v.arg]:
			return fmt.Errorf("the placeholder %s has a precision, the text has none", p)
		}
	}
	return nil
}

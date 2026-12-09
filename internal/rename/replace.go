package rename

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strconv"
)

// Scope is the part of a name a step works on.
type Scope uint8

const (
	ScopeWhole Scope = iota // the whole name
	ScopeName               // the name without the extension
	ScopeExt                // the extension with its dot (see Split)
)

// ReplaceOptions are the switches of a Replace step.
type ReplaceOptions struct {
	Regex     bool // find is a regular expression (RE2), repl may use $1, $name, ${name}; $12 takes only digits naming an existing group
	MatchCase bool // else upper and lower case match each other
	First     bool // only the first match, else all
	Scope     Scope
}

// Replace is a step that finds text in the name and replaces it.
type Replace struct {
	re   *regexp.Regexp // nil: find was empty, the step keeps names
	repl string
	o    ReplaceOptions
}

// NewReplace makes a find/replace step. Without Regex, find and repl are
// taken literally. An empty find makes a step that changes nothing; an
// invalid regular expression is an error starting with "regex: ".
func NewReplace(find, repl string, o ReplaceOptions) (*Replace, error) {
	r := &Replace{repl: repl, o: o}
	if find == "" {
		return r, nil
	}
	expr := find
	if !o.Regex {
		expr = regexp.QuoteMeta(find)
	}
	if !o.MatchCase {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		var se *syntax.Error
		if errors.As(err, &se) {
			return nil, fmt.Errorf("regex: %s: `%s`", se.Code, se.Expr)
		}
		return nil, fmt.Errorf("regex: %w", err)
	}
	r.re = re
	if o.Regex {
		r.repl = braceGroupNumbers(repl, re.NumSubexp())
	}
	return r, nil
}

// braceGroupNumbers turns $12 into ${12}, ${1}2 or similar so that a group
// number takes only as many digits as name an existing group (at least
// one): Go reads "$2_" as the group named "2_" and "$20" as group 20, users
// with two groups mean group 2 and "_" or "0". ${…} and $name stay as they
// are.
func braceGroupNumbers(repl string, groups int) string {
	var b []byte
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		if c != '$' || i+1 >= len(repl) {
			b = append(b, c)
			continue
		}
		n := repl[i+1]
		if n == '$' {
			b = append(b, '$', '$')
			i++
			continue
		}
		if n < '0' || n > '9' {
			b = append(b, c)
			continue
		}
		j := i + 2
		for j < len(repl) && repl[j] >= '0' && repl[j] <= '9' {
			if v, err := strconv.Atoi(repl[i+1 : j+1]); err != nil || v > groups {
				break
			}
			j++
		}
		b = append(b, "${"...)
		b = append(b, repl[i+1:j]...)
		b = append(b, '}')
		i = j - 1
	}
	return string(b)
}

// Apply replaces the matches in the part of name the scope names.
func (r *Replace) Apply(c *Ctx, name string) string {
	if r.re == nil {
		return name
	}
	switch r.o.Scope {
	case ScopeName:
		stem, ext := Split(name, c.Item.Dir)
		return r.replace(stem) + ext
	case ScopeExt:
		stem, ext := Split(name, c.Item.Dir)
		if ext == "" {
			return name
		}
		return stem + r.replace(ext)
	}
	return r.replace(name)
}

func (r *Replace) replace(s string) string {
	if !r.o.First {
		if r.o.Regex {
			return r.re.ReplaceAllString(s, r.repl)
		}
		return r.re.ReplaceAllLiteralString(s, r.repl)
	}
	loc := r.re.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	repl := []byte(r.repl)
	if r.o.Regex {
		repl = r.re.ExpandString(nil, r.repl, s, loc)
	}
	return s[:loc[0]] + string(repl) + s[loc[1]:]
}

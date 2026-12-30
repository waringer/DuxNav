package po

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Limits of a plural rule. No language has more than 6 forms.
const (
	maxForms = 6
	maxRule  = 1000 // length of the expression
	maxDepth = 50   // of parentheses, ! and ?:
	tried    = 1000 // numbers a rule is tried with
)

// Rule says which plural form belongs to a number.
type Rule struct {
	forms int
	expr  expr
}

// expr is the value of an expression for n; false if it has none (division
// by zero).
type expr func(n uint64) (uint64, bool)

// Rule returns the rule of the field Plural-Forms, by default that of
// English and German.
func (f *File) Rule() (*Rule, error) {
	s := f.Field("Plural-Forms")
	if s == "" {
		s = "nplurals=2; plural=n != 1;"
	}
	r, err := ParseRule(s)
	if err != nil {
		return nil, &Error{f.Header.Line, "Plural-Forms: " + err.Error()}
	}
	return r, nil
}

// ParseRule reads a rule such as "nplurals=2; plural=(n != 1);".
func ParseRule(s string) (*Rule, error) {
	forms, plural, _ := strings.Cut(s, ";")
	forms, ok := strings.CutPrefix(strings.TrimSpace(forms), "nplurals=")
	count, err := strconv.Atoi(strings.TrimSpace(forms))
	if !ok || err != nil || count < 1 || count > maxForms {
		return nil, fmt.Errorf("nplurals has to be 1 to %d", maxForms)
	}
	plural, ok = strings.CutPrefix(strings.TrimSpace(plural), "plural=")
	if !ok {
		return nil, errors.New("plural is missing")
	}
	if len(plural) > maxRule {
		return nil, errors.New("plural is too long")
	}
	p := &ruleParser{s: strings.TrimSuffix(strings.TrimSpace(plural), ";")}
	e, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if p.space(); p.s != "" {
		return nil, fmt.Errorf("unexpected %q", p.s)
	}
	for n := range uint64(tried + 1) {
		if v, ok := e(n); !ok || v >= uint64(count) {
			return nil, fmt.Errorf("no form for %d", n)
		}
	}
	return &Rule{count, e}, nil
}

// Forms returns the number of plural forms.
func (r *Rule) Forms() int { return r.forms }

// Form returns the plural form of n; that of a negative number is that of
// the positive one.
func (r *Rule) Form(n int) int {
	u := uint64(n)
	if n < 0 {
		u = -u
	}
	v, ok := r.expr(u)
	if !ok || v >= uint64(r.forms) {
		return 0
	}
	return int(v)
}

// ruleParser reads an expression of C.
type ruleParser struct {
	s     string // what is left
	depth int
}

func (p *ruleParser) space() { p.s = strings.TrimLeft(p.s, " \t") }

// take skips the first of the operators that comes next.
func (p *ruleParser) take(ops ...string) string {
	p.space()
	for _, op := range ops {
		if rest, ok := strings.CutPrefix(p.s, op); ok {
			p.s = rest
			return op
		}
	}
	return ""
}

func (p *ruleParser) deeper() error {
	if p.depth++; p.depth > maxDepth {
		return errors.New("plural is nested too deeply")
	}
	return nil
}

func (p *ruleParser) ternary() (expr, error) {
	if err := p.deeper(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	cond, err := p.binary(0)
	if err != nil || p.take("?") == "" {
		return cond, err
	}
	yes, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if p.take(":") == "" {
		return nil, errors.New("the : of a ? is missing")
	}
	no, err := p.ternary()
	if err != nil {
		return nil, err
	}
	return func(n uint64) (uint64, bool) {
		c, ok := cond(n)
		switch {
		case !ok:
			return 0, false
		case c != 0:
			return yes(n)
		}
		return no(n)
	}, nil
}

// levels are the binary operators, those that bind weakest first; an
// operator comes before its own beginning.
var levels = [][]string{{"||"}, {"&&"}, {"==", "!="}, {"<=", ">=", "<", ">"}, {"+", "-"}, {"*", "/", "%"}}

func (p *ruleParser) binary(level int) (expr, error) {
	if level == len(levels) {
		return p.unary()
	}
	left, err := p.binary(level + 1)
	for err == nil {
		op := p.take(levels[level]...)
		if op == "" {
			return left, nil
		}
		var right expr
		if right, err = p.binary(level + 1); err == nil {
			left = apply(op, left, right)
		}
	}
	return nil, err
}

func (p *ruleParser) unary() (expr, error) {
	switch p.take("!", "(", "n") {
	case "!":
		if err := p.deeper(); err != nil {
			return nil, err
		}
		defer func() { p.depth-- }()
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		return func(n uint64) (uint64, bool) {
			v, ok := e(n)
			return truth(v == 0), ok
		}, nil
	case "(":
		e, err := p.ternary()
		if err == nil && p.take(")") == "" {
			err = errors.New("( without )")
		}
		return e, err
	case "n":
		return func(n uint64) (uint64, bool) { return n, true }, nil
	}
	rest := strings.TrimLeft(p.s, "0123456789")
	v, err := strconv.ParseUint(p.s[:len(p.s)-len(rest)], 10, 32)
	if err != nil {
		return nil, fmt.Errorf("number expected at %q", p.s)
	}
	p.s = rest
	return func(uint64) (uint64, bool) { return v, true }, nil
}

func truth(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// apply returns a op b. As in C, || and && leave out b if a decides.
func apply(op string, a, b expr) expr {
	return func(n uint64) (uint64, bool) {
		x, ok := a(n)
		if !ok {
			return 0, false
		}
		if op == "||" && x != 0 {
			return 1, true
		}
		if op == "&&" && x == 0 {
			return 0, true
		}
		y, ok := b(n)
		if !ok {
			return 0, false
		}
		switch op {
		case "||", "&&":
			return truth(y != 0), true
		case "==":
			return truth(x == y), true
		case "!=":
			return truth(x != y), true
		case "<=":
			return truth(x <= y), true
		case ">=":
			return truth(x >= y), true
		case "<":
			return truth(x < y), true
		case ">":
			return truth(x > y), true
		case "+":
			return x + y, true
		case "-":
			return x - y, true
		case "*":
			return x * y, true
		}
		if y == 0 {
			return 0, false
		}
		if op == "/" {
			return x / y, true
		}
		return x % y, true
	}
}

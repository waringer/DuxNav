// Package sample is read by the tests of genpo. Its strings say what must
// become of them: "yes" is shown, "yes+" is shown and put together with
// other text, "err" and "err+" are texts of errors, "no" is neither.
package sample

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Show is the screen.
func Show(s string) { _ = s }

const named = "yes named constant"

type item struct {
	Label, id string
	sub       []item
	run       func() string
}

// row has the fields of cell: they are converted.
type row struct{ text string }
type cell struct{ text string }

var labels = map[string]string{"no key": "yes value of a map"}

var steps = []struct {
	max   int
	label string
}{{1, "yes unkeyed field"}}

var table = [...]string{0: "yes array"}

func plain() {
	Show("yes literal")
	Show(named)
	Show("yes folded " + "constant")
	_ = "no unused"
	s := "yes assigned"
	s, t := s, "no second of two"
	_ = t
	Show(s)
	var v = "yes declared"
	Show(v)
	Show(labels["no index"])
	Show(steps[0].label)
	Show(table[0])
	if s == "no compared" {
		return
	}
}

func fields() {
	it := item{Label: "yes field", id: "no other field", sub: []item{{Label: "yes elided type"}}}
	it.Label = "yes set field"
	Show(it.Label)
	p := &item{}
	p.run = func() string { return "yes function in a field" }
	Show(p.run())
	r := row{"yes converted struct"}
	Show(cell(r).text)
}

func one() string { return "yes result" }

func two() (string, string) { return "yes first result", "no second result" }

func pass() (string, string) { return two() }

func bare() (s string) {
	s = "yes named result"
	return
}

func calls() {
	Show(one())
	a, b := pass()
	_ = b
	Show(a)
	Show(bare())
	variadic("yes only variadic argument")
	variadic("yes variadic", "yes variadic again")
	first(split())
	second(flop())
	_, d := flip()
	Show(d)
	say := Show
	say("yes function value")
	each(func(s string) { Show(s) })
	maker()()
	Show(generic("yes generic"))
}

func variadic(ss ...string) {
	for _, s := range ss {
		Show(s)
	}
}

func split() (string, int) { return "yes handed on", 1 }

func flip() (int, string) { return 1, "yes second result" }

func flop() (int, string) { return 1, "yes second handed on" }

func second(_ int, s string) { Show(s) }

func first(s string, _ int) { Show(s) }

func each(f func(string)) { f("yes argument of a callback") }

func maker() func() { return func() { Show("yes returned function") } }

func generic[T any](v T) T { return v }

func joined(name string, n int) {
	Show("yes+ prefix " + name)
	Show(fmt.Sprintf("yes+ format %d", n))
	Show(fmt.Sprintf("%s", "yes argument"))
	Show(strings.Join([]string{"yes joined"}, "yes+ separator"))
	Show(strings.TrimPrefix("yes trimmed", "no prefix"))
	Show(strings.ReplaceAll("yes replaced", "no old", "yes new"))
	var b strings.Builder
	b.WriteString("yes+ builder")
	fmt.Fprintf(&b, "yes+ into builder %d", n)
	Show(b.String())
	list := append([]string(nil), "yes appended")
	Show(list[0])
	Show(slices.Clone([]string{"yes cloned"})[0])
	Show(min("yes smaller", list[0]))
}

var once = sync.OnceValue(func() string { return "yes once" })

func shared() {
	Show(once())
	var p atomic.Pointer[item]
	p.Store(&item{Label: "yes behind a pointer"})
	Show(p.Load().Label)
	var v atomic.Value
	v.Store("yes stored")
	Show(v.Load().(string))
	c := make(chan string, 1)
	c <- "yes sent"
	Show(<-c)
	for v := range c {
		Show(v)
	}
	for s := range words {
		Show(s)
	}
}

func words(yield func(string) bool) { yield("yes from an iterator") }

type kind int

func (k kind) String() string { return "yes Stringer" }

type namer interface{ name() string }

type thing struct{}

func (*thing) name() string { return "yes through an interface" }

func methods(v any) {
	Show(fmt.Sprint(kind(1)))
	var n namer = &thing{}
	Show(n.name())
	switch v := v.(type) {
	case string:
		Show(v)
	}
}

func dynamic() { methods("yes type switch") }

// note is an error made of its text.
type note string

func (n note) Error() string { return string(n) }

const errNote note = "err constant note"

type failure struct{ file string }

func (f failure) Error() string { return "err+ failure of " + f.file }

func fails(name string) error {
	switch name {
	case "no name":
		return errors.New("err new")
	case "no other name":
		return fmt.Errorf("err without arguments")
	case "no third name":
		return note("err+ converted " + name)
	case "no fourth name":
		return errNote
	}
	return fmt.Errorf("err+ format %q: %w", name, failure{name})
}

// Command keeps a name that the window shows as it is.
type Command struct{ Name string }

func stopped() {
	c := Command{Name: "no name of a command"}
	Show(c.Name)
	Show(fails("err name of a file").Error())
	Show(failure{"err another file"}.Error())
}

func noWords(n int) {
	Show("…")
	Show(fmt.Sprintf("%d%%", n))
	Show("settings.json")
	Show("https://example.com/")
}

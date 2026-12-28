package command

import (
	"slices"
	"strings"
	"testing"
)

// expandTest stands for the expansion of variables and ~ by a command.
func expandTest(s string) string {
	s = strings.ReplaceAll(s, "%V%", "value")
	if strings.HasPrefix(s, "~") {
		s = "home" + s[1:]
	}
	return Unmark(s)
}

// Only typed text is expanded, not what a placeholder stands for; String and
// Values have the plain text.
func TestMarked(t *testing.T) {
	r := testRegistry()
	for _, c := range []struct{ line, plain, want string }{
		{`Go PATH=a\%V%`, `a\%V%`, `a\value`},
		{`Go PATH=~\x`, `~\x`, `home\x`},
		{`Go PATH={file}`, `~/%V%.txt`, `~/%V%.txt`},
		{`Go PATH={name}`, `%V%`, `%V%`},
		{`Go PATH={dir}`, `~`, `~`},
		{`Go PATH={source}\%V%`, `%V%\%V%`, `%V%\value`},
		{`Go PATH={dest}`, `$V`, `$V`},
		{`Go PATH={%}V{%}`, `%V%`, `%V%`},
		{`Go PATH="{%}V%\%V%"`, `%V%\%V%`, `%V%\value`},
		{`Go PATH={{%V%}`, `{%V%}`, `{value}`},
		// An answer is typed, but the default taken as it is stays.
		{`Go PATH={prompt:P|{name}}`, `%V%`, `%V%`},
		{`Go PATH={prompt:P|x}`, `%V%`, `value`},
	} {
		ctx := &fakeCtx{src: "%V%", dest: "$V", items: []string{"~/%V%.txt"}, answers: map[string]string{"P": "%V%"}}
		if err := r.Run(ctx, c.line); err != nil {
			t.Errorf("%s: %v", c.line, err)
			continue
		}
		a := ctx.ran[0]
		if got := a.String("PATH"); got != c.plain {
			t.Errorf("%s: %q, want %q", c.line, got, c.plain)
		}
		if got := expandTest(a.Marked("PATH")); got != c.want {
			t.Errorf("%s: expanded %q, want %q", c.line, got, c.want)
		}
	}

	ctx := &fakeCtx{src: "s", items: []string{"d/%V%", "d/x"}}
	if err := r.Run(ctx, "Run {sel} %V%"); err != nil {
		t.Fatal(err)
	}
	a := ctx.ran[0]
	if got := a.Values("FILES"); !slices.Equal(got, []string{"%V%", "x", "%V%"}) {
		t.Errorf("values %q", got)
	}
	var got []string
	for _, v := range a.MarkedValues("FILES") {
		got = append(got, expandTest(v))
	}
	if !slices.Equal(got, []string{"%V%", "x", "value"}) {
		t.Errorf("expanded %q", got)
	}
	if a.Marked("PATH") != "" || a.MarkedValues("PATH") != nil {
		t.Error("an argument not given has a value")
	}
}

// The default shown in the question is the plain text.
func TestPromptDefaultPlain(t *testing.T) {
	ctx := &fakeCtx{items: []string{"d/%V%"}}
	_, err := Expand(ctx, "", Arg{Value: "{prompt:P|{name}}"})
	if pe, ok := err.(*PromptError); !ok || pe.Default != "%V%" {
		t.Errorf("%#v", err)
	}
	if got, err := Expand(ctx, "", Arg{Value: "{file}"}); err != nil || !slices.Equal(got, []string{"d/%V%"}) {
		t.Errorf("%q, %v", got, err)
	}
}

// With the Each flag every item keeps its name.
func TestMarkedEach(t *testing.T) {
	r := testRegistry()
	var got []string
	r.Register(Spec[*fakeCtx]{
		Name: "Start",
		Each: "EACH",
		Args: []ArgSpec{{Name: "EACH", Kind: Flag}, {Name: "PATH", Kind: Path}},
		Run: func(_ *fakeCtx, a Args) error {
			for _, e := range a.Each() {
				got = append(got, expandTest(e.Marked("PATH")))
			}
			return nil
		},
	})
	if err := r.Run(&fakeCtx{items: []string{"%V%", "b"}}, "Start EACH PATH={file}"); err != nil || !slices.Equal(got, []string{"%V%", "b"}) {
		t.Errorf("%q, %v", got, err)
	}
}

// A quoted value is no variable; a single % stays readable. What completion
// inserts may begin with a typed variable, which stays one.
func TestQuotePercent(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{`C:\%V%`, `"C:\{%}V{%}"`},
		{`100% x`, `"100% x"`},
		{`%{V}%"`, `"{%}{{V}{%}"""`},
	} {
		got := Quote(c.s)
		if got != c.want {
			t.Errorf("Quote(%s) = %s, want %s", c.s, got, c.want)
		}
		r, ctx := testRegistry(), &fakeCtx{src: "s"}
		if err := r.Validate("Go PATH=" + got); err != nil {
			t.Errorf("%s: %v", got, err)
		}
		if err := r.Run(ctx, "Go PATH="+got); err != nil {
			t.Fatal(err)
		}
		if a := ctx.ran[0]; a.String("PATH") != c.s || expandTest(a.Marked("PATH")) != c.s {
			t.Errorf("%s comes back as %q", got, a.String("PATH"))
		}
	}
	if got := PathValue(`%V%\my dir\`, true); got != `"%V%\my dir\"` {
		t.Errorf("PathValue: %s", got)
	}
}

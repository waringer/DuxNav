package command

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		line string
		name string
		args []Arg
	}{
		{"Go UP", "Go", []Arg{{Value: "UP", Pos: 3}}},
		{`  Go PATH="C:\Program Files" NEWTAB`, "Go", []Arg{
			{Key: "PATH", Value: `C:\Program Files`, Quoted: true, Pos: 5},
			{Value: "NEWTAB", Pos: 29},
		}},
		{`Run "say ""hi""" x=1`, "Run", []Arg{
			{Value: `say "hi"`, Quoted: true, Pos: 4},
			{Key: "X", Value: "1", Pos: 17},
		}},
		{`Select pattern=*.go`, "Select", []Arg{{Key: "PATTERN", Value: "*.go", Pos: 7}}},
		{`Go C:\a\b`, "Go", []Arg{{Value: `C:\a\b`, Pos: 3}}},
		{`Go "a"=b =c`, "Go", []Arg{{Value: "a=b", Quoted: true, Pos: 3}, {Value: "=c", Pos: 9}}},
		{`Go PATH=`, "Go", []Arg{{Key: "PATH", Pos: 3}}},
		{`Go a""b`, "Go", []Arg{{Value: "ab", Quoted: true, Pos: 3}}},
		// Spaces in a placeholder do not split, {{ is no placeholder.
		{`CreateFolder NAME={prompt:Folder name}`, "CreateFolder", []Arg{{Key: "NAME", Value: "{prompt:Folder name}", Pos: 13}}},
		{`Go {prompt:A b|{name} x} C`, "Go", []Arg{{Value: "{prompt:A b|{name} x}", Pos: 3}, {Value: "C", Pos: 25}}},
		{`Go {{ x}`, "Go", []Arg{{Value: "{{", Pos: 3}, {Value: "x}", Pos: 6}}},
		{`Go {a b`, "Go", []Arg{{Value: "{a b", Pos: 3}}},
		{`Go {prompt:a=b}`, "Go", []Arg{{Value: "{prompt:a=b}", Pos: 3}}},
		// Keys may be names joined by dots (paths of settings.json).
		{`Setting appearance.fontSize=14`, "Setting", []Arg{{Key: "APPEARANCE.FONTSIZE", Value: "14", Pos: 8}}},
		{`Go a.=b .a=c a..b=d`, "Go", []Arg{{Value: "a.=b", Pos: 3}, {Value: ".a=c", Pos: 8}, {Value: "a..b=d", Pos: 13}}},
	} {
		c, err := Parse(tc.line)
		if err != nil {
			t.Errorf("%q: %v", tc.line, err)
			continue
		}
		if c.Name != tc.name || !reflect.DeepEqual(c.Args, tc.args) {
			t.Errorf("%q: got %q %+v, want %q %+v", tc.line, c.Name, c.Args, tc.name, tc.args)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"", "empty command"},
		{"   ", "empty command"},
		{`Go PATH="abc`, "unterminated quote at 9"},
		{`"Go" UP`, `invalid command name "Go" at 1`},
		{`ä UP`, `invalid command name "ä" at 1`},
		{`Gö "x`, `unterminated quote at 4`}, // columns count runes
		{`Go äö "x`, `unterminated quote at 7`},
	} {
		_, err := Parse(tc.line)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v, want %q", tc.line, err, tc.want)
		}
	}
}

func TestParseScript(t *testing.T) {
	calls, err := ParseScript("Go UP\r\n\n  // comment\r\nSelect ALL\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].Name != "Go" || calls[1].Name != "Select" {
		t.Fatalf("got %+v", calls)
	}
	if _, err := ParseScript("Go UP\nGo \"x"); err == nil || !strings.HasPrefix(err.Error(), "line 2: ") {
		t.Fatalf("error: %v", err)
	}
}

// fakeCtx is a command context for tests.
type fakeCtx struct {
	src, dest string
	items     []string
	ran       []Args
	answers   map[string]string // answers to prompts (Answerer)
	virtual   bool              // Virtualer
}

func (c *fakeCtx) Virtual() bool { return c.virtual }

func (c *fakeCtx) Answer(label string) (string, bool) {
	s, ok := c.answers[label]
	return s, ok
}

func (c *fakeCtx) Source() string       { return c.src }
func (c *fakeCtx) Dest() (string, bool) { return c.dest, c.dest != "" }
func (c *fakeCtx) Items() []string      { return c.items }

func TestExpand(t *testing.T) {
	a := filepath.Join("src", "a b.txt")
	b := filepath.Join("src", "dir")
	ctx := &fakeCtx{src: "src", dest: filepath.Join("dst", "x y"), items: []string{a, b}}
	for _, tc := range []struct {
		arg  Arg
		want []string
	}{
		{Arg{Value: "{dest}"}, []string{filepath.Join("dst", "x y")}},
		{Arg{Key: "TO", Value: `{DEST}\sub`}, []string{filepath.Join("dst", "x y") + `\sub`}},
		{Arg{Value: "{source}"}, []string{"src"}},
		{Arg{Value: "{selpaths}"}, []string{a, b}},
		{Arg{Value: "{sel}"}, []string{"a b.txt", "dir"}},
		{Arg{Value: "{file}|{name}|{ext}|{dir}"}, []string{a + "|a b|txt|src"}},
		{Arg{Value: "{{dest}"}, []string{"{dest}"}},
		{Arg{Value: "x}y"}, []string{"x}y"}},
	} {
		got, err := Expand(ctx, "", tc.arg)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%+v: got %q, %v; want %q", tc.arg, got, err, tc.want)
		}
	}
}

func TestExpandErrors(t *testing.T) {
	line := "Cmd ARG"
	for _, tc := range []struct {
		ctx  *fakeCtx
		arg  Arg
		want string
	}{
		{&fakeCtx{}, Arg{Value: "{dest}", Pos: 4}, "no destination lister for {dest} at 5"},
		{&fakeCtx{}, Arg{Value: "{file}"}, "no file for {file} at 1"},
		{&fakeCtx{}, Arg{Value: "{sel}"}, "no files for {sel} at 1"},
		{&fakeCtx{items: []string{"a"}}, Arg{Key: "TO", Value: "{selpaths}"}, "{selpaths} cannot be the value of TO at 1"},
		{&fakeCtx{items: []string{"a"}}, Arg{Value: "x{sel}"}, "{sel} must stand alone as an argument at 1"},
		{&fakeCtx{}, Arg{Value: "{nope}"}, "unknown placeholder {nope} at 1"},
		{&fakeCtx{}, Arg{Value: "{dest"}, "unterminated placeholder at 1"},
	} {
		_, err := Expand(tc.ctx, line, tc.arg)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%+v: got %v, want %q", tc.arg, err, tc.want)
		}
	}
}

// TestExpandPrompt: an unanswered prompt returns a PromptError with its
// label and the default with its placeholders replaced; answers are used
// for every prompt with that label, the first unanswered one is asked.
func TestExpandPrompt(t *testing.T) {
	file := filepath.Join("src", "a b.txt")
	for _, tc := range []struct {
		value   string
		answers map[string]string
		want    string // the value, or "?label|default" for a PromptError
	}{
		{"{prompt:New name|{name}}", nil, "?New name|a b"},
		{"{PROMPT:Name}", nil, "?Name|"},
		{"{prompt:Name|x{{y}", nil, "?Name|x{y"},
		{"{prompt:Name|{name}.{ext}}", map[string]string{"Name": "c"}, "c"},
		{`{dest}\{prompt:Sub}`, map[string]string{"Sub": "s t"}, `dst\s t`},
		{"{prompt:A}-{prompt:B}", nil, "?A|"},
		{"{prompt:A}-{prompt:B}", map[string]string{"A": "1"}, "?B|"},
		{"{prompt:A}-{prompt:B}-{prompt:A}", map[string]string{"A": "1", "B": "2"}, "1-2-1"},
		{"{prompt:a}", map[string]string{"A": "1"}, "?a|"}, // labels keep their case
	} {
		ctx := &fakeCtx{src: "src", dest: "dst", items: []string{file}, answers: tc.answers}
		got, err := Expand(ctx, "", Arg{Value: tc.value})
		var pe *PromptError
		switch {
		case errors.As(err, &pe):
			if s := "?" + pe.Label + "|" + pe.Default; s != tc.want {
				t.Errorf("%q: prompt %q, want %q", tc.value, s, tc.want)
			}
		case err != nil:
			t.Errorf("%q: %v", tc.value, err)
		case len(got) != 1 || got[0] != tc.want:
			t.Errorf("%q: got %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestExpandPromptErrors(t *testing.T) {
	ctx := &fakeCtx{items: []string{"a"}}
	for _, tc := range []struct{ value, want string }{
		{"{prompt}", "prompt needs a label at 3"},
		{"{prompt:}", "prompt needs a label at 3"},
		{"{prompt: |x}", "prompt needs a label at 3"},
		{"{prompt|x}", "prompt needs a label at 3"},
		{"{prompt:Name|{name}", "unterminated placeholder at 3"},
		{"{prompt:N|{sel}}", "{sel} must stand alone as an argument at 3"},
		{"{prompt:N|{prompt:M}}", "{prompt} cannot be nested at 3"},
		{"{prompt:a{b}c}", "prompt label cannot contain { or } at 3"},
		{"{prompts}", "unknown placeholder {prompts} at 3"},
	} {
		_, err := Expand(ctx, "Go x", Arg{Value: tc.value, Pos: 2})
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v, want %q", tc.value, err, tc.want)
		}
	}
}

// TestRegistryPrompt: Run and Check return the PromptError unwrapped.
func TestRegistryPrompt(t *testing.T) {
	r := testRegistry()
	ctx := &fakeCtx{src: "s"}
	var pe *PromptError
	if err := r.Check(ctx, "Set VIEW={prompt:View}"); !errors.As(err, &pe) || errors.Is(err, ErrDisabled) {
		t.Fatalf("check: %v", err)
	}
	ctx.answers = map[string]string{"View": "LIST"}
	if err := r.Run(ctx, "Set VIEW={prompt:View}"); err != nil || len(ctx.ran) != 1 || ctx.ran[0].String("VIEW") != "list" {
		t.Fatalf("run: %v %+v", err, ctx.ran)
	}
	ctx.answers["View"] = "foo"
	if err := r.Run(ctx, "Set VIEW={prompt:View}"); err == nil || errors.As(err, &pe) {
		t.Fatalf("bad answer: %v", err)
	}
}

func testRegistry() *Registry[*fakeCtx] {
	r := &Registry[*fakeCtx]{}
	record := func(c *fakeCtx, a Args) error { c.ran = append(c.ran, a); return nil }
	r.Register(Spec[*fakeCtx]{
		Name: "Go",
		Args: []ArgSpec{{Name: "UP", Kind: Flag}, {Name: "NEWTAB", Kind: Flag}, {Name: "PATH", Kind: Path}},
		CheckArgs: func(a Args) error {
			if a.Has("UP") && a.Has("PATH") {
				return errors.New("UP and PATH exclude each other")
			}
			return nil
		},
		Run: record,
	})
	r.Register(Spec[*fakeCtx]{
		Name: "Set",
		Args: []ArgSpec{{Name: "VIEW", Kind: Enum, Values: []string{"details", "list"}}, {Name: "N", Kind: Int}},
		Run:  record,
	})
	r.Register(Spec[*fakeCtx]{
		Name:       "Run",
		Args:       []ArgSpec{{Name: "FILES", Kind: Path, Files: true}},
		Positional: "FILES",
		Run:        record,
		Enabled: func(c *fakeCtx, a Args) error {
			if c.src == "" || slices.Contains(a.Values("FILES"), "none") {
				return Disabled("Run")
			}
			return nil
		},
	})
	return r
}

// In a virtual location the placeholders for the folder and the items
// fail, also per item of a line with the Each flag; the command itself
// still sees its items.
func TestExpandVirtual(t *testing.T) {
	a := filepath.Join("bin", "$RA1.txt")
	ctx := &fakeCtx{src: "::{bin}", dest: "dst", items: []string{a}, virtual: true}
	for _, tc := range []struct{ arg, want string }{
		{"{file}", "no file for {file} at 1"},
		{"{name}", "no file for {name} at 1"},
		{"{dir}", "no file for {dir} at 1"},
		{"{sel}", "no files for {sel} at 1"},
		{"{selpaths}", "no files for {selpaths} at 1"},
		{"{source}", "no folder for {source} at 1"},
	} {
		if _, err := Expand(ctx, "Cmd ARG", Arg{Value: tc.arg}); err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %q", tc.arg, err, tc.want)
		}
	}
	if got, err := Expand(ctx, "", Arg{Value: "{dest}"}); err != nil || !slices.Equal(got, []string{"dst"}) {
		t.Errorf("{dest}: %q, %v", got, err)
	}

	r := testRegistry()
	r.Register(Spec[*fakeCtx]{
		Name:       "Start",
		Each:       "EACH",
		Args:       []ArgSpec{{Name: "EACH", Kind: Flag}, {Name: "ARGS", Kind: String}},
		Positional: "ARGS",
		Run:        func(c *fakeCtx, a Args) error { c.ran = append(c.ran, a); return nil },
	})
	if err := r.Run(ctx, "Start EACH {file}"); err == nil || !strings.Contains(err.Error(), "no file for {file}") {
		t.Errorf("EACH {file}: %v", err)
	}
	if err := r.Run(ctx, "Start EACH x"); err != nil || len(ctx.ran) != 1 || len(ctx.ran[0].Each()) != 1 {
		t.Errorf("EACH without placeholders: %v %+v", err, ctx.ran)
	}
}

// TestBindEach: with the Each flag the line binds once per item, the
// placeholders standing for that item; without it once; without items the
// command is disabled; Check binds the first item only; prompts are
// answered from the line's context.
func TestBindEach(t *testing.T) {
	r := testRegistry()
	binds := 0
	r.Register(Spec[*fakeCtx]{
		Name:       "Start",
		Each:       "EACH",
		Args:       []ArgSpec{{Name: "EACH", Kind: Flag}, {Name: "ARGS", Kind: String}},
		Positional: "ARGS",
		CheckArgs:  func(Args) error { binds++; return nil },
		Run:        func(c *fakeCtx, a Args) error { c.ran = append(c.ran, a); return nil },
	})
	a, b, c := filepath.Join("src", "a.txt"), filepath.Join("src", "b.go"), filepath.Join("src", "c")
	ctx := &fakeCtx{src: "src", items: []string{a, b, c}, answers: map[string]string{"Q": "yes"}}
	if err := r.Run(ctx, "Start EACH {file} {name} {selpaths} {prompt:Q}"); err != nil {
		t.Fatal(err)
	}
	each := ctx.ran[0].Each()
	if len(each) != 3 {
		t.Fatalf("%d bindings", len(each))
	}
	for i, want := range [][]string{{a, "a", a, "yes"}, {b, "b", b, "yes"}, {c, "c", c, "yes"}} {
		if got := each[i].Values("ARGS"); !slices.Equal(got, want) {
			t.Errorf("item %d: %q, want %q", i, got, want)
		}
	}
	if got := ctx.ran[0].Values("ARGS"); !slices.Equal(got, []string{a, "a", a, "yes"}) || !ctx.ran[0].Has("EACH") {
		t.Errorf("first item: %q", got)
	}

	ctx.ran = nil
	if err := r.Run(ctx, "Start {file} {selpaths}"); err != nil {
		t.Fatal(err)
	}
	if each := ctx.ran[0].Each(); len(each) != 1 || !slices.Equal(each[0].Values("ARGS"), []string{a, a, b, c}) {
		t.Errorf("without EACH: %+v", each)
	}

	if err := r.Run(&fakeCtx{src: "src"}, "Start EACH {file}"); !errors.Is(err, ErrDisabled) || !strings.Contains(err.Error(), "Start EACH") {
		t.Errorf("no items: %v", err)
	}

	binds = 0
	if err := r.Check(ctx, "Start EACH {file}"); err != nil || binds != 1 {
		t.Errorf("Check: %v, %d bindings", err, binds)
	}
	if err := r.Validate("Start EACH {file} {prompt:Other}"); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

// TestRawArg: a Raw value keeps its braces, in Run and in Validate; other
// values of the line are still expanded.
func TestRawArg(t *testing.T) {
	r := testRegistry()
	r.Register(Spec[*fakeCtx]{
		Name: "Ren",
		Args: []ArgSpec{{Name: "PATTERN", Kind: String, Raw: true}, {Name: "TO", Kind: String}},
		Run:  func(c *fakeCtx, a Args) error { c.ran = append(c.ran, a); return nil },
	})
	ctx := &fakeCtx{src: "src", items: []string{filepath.Join("src", "a.txt")}}
	pattern := "{counter:2}_{name}{{x}{ext}{nope}"
	if err := r.Run(ctx, `Ren PATTERN="`+pattern+`" TO={name}`); err != nil {
		t.Fatal(err)
	}
	if got := ctx.ran[0].String("PATTERN"); got != pattern {
		t.Errorf("PATTERN = %q, want %q", got, pattern)
	}
	if got := ctx.ran[0].String("TO"); got != "a" {
		t.Errorf("TO = %q, want a (expanded)", got)
	}
	if err := r.Validate(`Ren PATTERN="` + pattern + `"`); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

// TestPositionalByName: the positional argument given by name is one more
// value, before or after the positional ones; other arguments stay single.
func TestPositionalByName(t *testing.T) {
	r := testRegistry()
	for _, line := range []string{"Run FILES=a b c", "Run b FILES=a c", "Run b c FILES=a", "Run FILES=a FILES=b c"} {
		ctx := &fakeCtx{src: "src"}
		if err := r.Run(ctx, line); err != nil {
			t.Errorf("%q: %v", line, err)
			continue
		}
		got := slices.Clone(ctx.ran[0].Values("FILES"))
		slices.Sort(got)
		if !slices.Equal(got, []string{"a", "b", "c"}) {
			t.Errorf("%q: FILES %q", line, got)
		}
	}
	if err := r.Check(&fakeCtx{src: "src"}, "Set N=1 N=2"); err == nil || !strings.Contains(err.Error(), "N given twice") {
		t.Errorf("Set N=1 N=2: %v", err)
	}
}

// TestRegistryCheck: Check reports what Run would without running, Enabled
// sees the arguments.
func TestRegistryCheck(t *testing.T) {
	r := testRegistry()
	ctx := &fakeCtx{src: "src"}
	for _, tc := range []struct {
		line     string
		disabled bool
		err      bool
	}{
		{"Run x", false, false},
		{"Run x none", true, false},
		{"Run x {dest}", false, true}, // a binding error, not disabled
		{"Go UP PATH=x", false, true}, // CheckArgs
	} {
		err := r.Check(ctx, tc.line)
		if errors.Is(err, ErrDisabled) != tc.disabled || (err != nil) != (tc.disabled || tc.err) {
			t.Errorf("%q: %v", tc.line, err)
		}
	}
	if len(ctx.ran) != 0 {
		t.Fatalf("Check ran the command: %+v", ctx.ran)
	}
	if err := r.Run(ctx, "Run none"); err == nil || err.Error() != "Run: not available here" {
		t.Errorf("Run with a disabled argument: %v", err)
	}
}

// TestRegistryValidate: Validate checks a line without a lister: names and
// values without placeholders, but not what only Run or Enabled checks.
func TestRegistryValidate(t *testing.T) {
	r := testRegistry()
	for _, tc := range []struct {
		line, err string // err: "" or a part of the error
	}{
		{"Go UP", ""},
		{"set view=LIST", ""},
		{"Run none", ""},  // Enabled is not asked
		{"Run {sel}", ""}, // placeholders get example values
		{"Go PATH={dest}\\x", ""},
		{"Set VIEW={prompt:View}", ""}, // the answer is not checked
		{"Set VIEW={prompt:View|{source}}", ""},
		{"Foo", `unknown command "Foo"`},
		{"Go DOWN", "unknown argument DOWN"},
		{"Go UP UP", "UP given twice"},
		{`Go UP PATH=c:\`, "UP and PATH exclude each other"}, // CheckArgs
		{"Go UP PATH={dest}", "UP and PATH exclude each other"},
		{"Set VIEW=huge", "VIEW:"},
		{"Set N=x", "N:"},
		{"Run {nope}", "unknown placeholder {nope}"},
		{"Set VIEW={prompt}", "prompt needs a label"},
		{`Go PATH="x`, "unterminated"},
		{"", "empty"},
	} {
		err := r.Validate(tc.line)
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%q: %v", tc.line, err)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%q: %v, want %q", tc.line, err, tc.err)
		}
	}
}

// TestQuote: a quoted value comes back unchanged, placeholders included.
func TestQuote(t *testing.T) {
	r := testRegistry()
	ctx := &fakeCtx{src: "src", dest: "dst"}
	for _, p := range []string{`C:\Program Files\a.txt`, `C:\x\{dest}\y`, `a "b" c`, `{{`, ``} {
		ctx.ran = nil
		line := "Run " + Quote(p)
		if p == "" {
			line = "Go PATH=" + Quote("x"+p)
			p = "x"
		}
		if err := r.Run(ctx, line); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		got := ctx.ran[0].String("FILES")
		if strings.HasPrefix(line, "Go") {
			got = ctx.ran[0].String("PATH")
		}
		if got != p {
			t.Errorf("%q: got %q, want %q", line, got, p)
		}
	}
}

func TestRegistryRun(t *testing.T) {
	r := testRegistry()
	ctx := &fakeCtx{src: "src", dest: "dst", items: []string{"a", "b"}}
	for _, tc := range []struct {
		line string
		want map[string][]string
	}{
		{"go up", map[string][]string{"UP": nil}},
		{"GO path={dest} newtab", map[string][]string{"PATH": {"dst"}, "NEWTAB": nil}},
		{"Set VIEW=LIST N=3", map[string][]string{"VIEW": {"list"}, "N": {"3"}}},
		{`Run x {selpaths} "UP"`, map[string][]string{"FILES": {"x", "a", "b", "UP"}}},
	} {
		ctx.ran = nil
		if err := r.Run(ctx, tc.line); err != nil {
			t.Errorf("%q: %v", tc.line, err)
			continue
		}
		if len(ctx.ran) != 1 || !reflect.DeepEqual(ctx.ran[0].vals, tc.want) {
			t.Errorf("%q: got %+v, want %v", tc.line, ctx.ran, tc.want)
		}
	}
	a := ctx.ran[0]
	if !a.Has("FILES") || a.String("FILES") != "x" || len(a.Values("FILES")) != 4 || a.Has("UP") {
		t.Errorf("accessors: %+v", a)
	}
	if err := r.Run(ctx, "Set N=7"); err != nil || ctx.ran[1].Int("N") != 7 {
		t.Errorf("Int: %v %+v", err, ctx.ran)
	}
}

func TestRegistryErrors(t *testing.T) {
	r := testRegistry()
	ctx := &fakeCtx{src: "src"}
	for _, tc := range []struct{ line, want string }{
		{"Selct ALL", `unknown command "Selct" at 1`},
		{"Go UPP", "unknown argument UPP for Go at 4"},
		{"Go FOO=1", "unknown argument FOO for Go at 4"},
		{`Go "UP"`, "unknown argument UP for Go at 4"},
		{"Go UP=1", "UP takes no value at 4"},
		{"Go UP up", "UP given twice at 7"},
		{"Go PATH=", "PATH: empty path at 4"},
		{"Go PATH={dest}", "no destination lister for {dest} at 4"},
		{"Set VIEW=tiles", `VIEW: "tiles" is not one of details, list at 5`},
		{"Set N=x", `N: "x" is not a number at 5`},
	} {
		err := r.Run(ctx, tc.line)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v, want %q", tc.line, err, tc.want)
		}
	}
	if err := r.Run(&fakeCtx{}, "Run x"); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled: %v", err)
	}
	if got := r.Names(); !reflect.DeepEqual(got, []string{"Go", "Run", "Set"}) {
		t.Errorf("names: %v", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("duplicate registration did not panic")
		}
	}()
	r.Register(Spec[*fakeCtx]{Name: "go"})
}

// TestRegistryChecked: Checked asks the command's Checked with the bound
// arguments, also when Enabled refuses; never for a line that does not
// bind, waits for a prompt or whose command has no Checked.
func TestRegistryChecked(t *testing.T) {
	r := testRegistry()
	s, _ := r.Lookup("Set")
	s.Checked = func(c *fakeCtx, a Args) bool { return a.String("VIEW") == "list" }
	s.Enabled = func(*fakeCtx, Args) error { return Disabled("Set") }
	ctx := &fakeCtx{src: "src"}
	for line, want := range map[string]bool{
		"Set VIEW=list":          true,
		"Set VIEW=LIST":          true,
		"Set VIEW=details":       false,
		"Set VIEW=foo":           false, // does not bind
		"Set VIEW={prompt:View}": false, // waits for an answer
		"Go UP":                  false, // no Checked
		"Set VIEW=list \"broken": false,
		"Nope VIEW=list":         false,
	} {
		if got := r.Checked(ctx, line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
	if len(ctx.ran) != 0 {
		t.Fatalf("Checked ran the command: %+v", ctx.ran)
	}
}

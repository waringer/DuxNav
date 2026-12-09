package theme

import (
	"reflect"
	"testing"
)

// TestBuiltinColors: the built-in themes by name, the default for others,
// and a light theme that is light in every token.
func TestBuiltinColors(t *testing.T) {
	if got := Names(); !reflect.DeepEqual(got, []string{Dark, Light}) {
		t.Fatalf("names %v", got)
	}
	for _, n := range Names() {
		if _, ok := Builtin(n); !ok {
			t.Fatalf("no theme %q", n)
		}
	}
	if _, ok := Builtin("neon"); ok {
		t.Fatal("theme neon")
	}
	if Named("neon") != DarkColors() || Named("") != DarkColors() || Named(Light) != LightColors() {
		t.Fatal("Named")
	}
	// Every token of the light theme differs from the dark one (none left
	// dark by mistake), but the text on the accent color.
	dark, light := reflect.ValueOf(DarkColors()), reflect.ValueOf(LightColors())
	for i := range dark.NumField() {
		name := dark.Type().Field(i).Name
		if name == "ContrastFg" {
			continue
		}
		if dark.Field(i).Interface() == light.Field(i).Interface() {
			t.Errorf("%s is the same in both themes", name)
		}
	}
}

// TestDarkBar: the title bar buttons follow the brightness of bar.
func TestDarkBar(t *testing.T) {
	if !DarkColors().DarkBar() || LightColors().DarkBar() {
		t.Fatal("dark or light")
	}
	c := DarkColors()
	c.Bar = rgb(0xf0e68c) // a light bar in a dark theme
	if c.DarkBar() {
		t.Error("light bar counts as dark")
	}
	c.Bar = rgb(0x5a2d82)
	if !c.DarkBar() {
		t.Error("purple bar counts as light")
	}
}

// TestSetColors: the colors of a theme reach the material widgets too.
func TestSetColors(t *testing.T) {
	th := New("")
	if th.Colors != DarkColors() || th.Theme.Fg != DarkColors().Fg {
		t.Fatal("New is not dark")
	}
	c := LightColors()
	c.ContrastFg = rgb(0x123456) // not the default of material
	th.SetColors(c)
	p := th.Theme.Palette
	if th.Colors != c || th.Bg != c.Bg || p.Fg != c.Fg || p.Bg != c.Bg || p.ContrastBg != c.Accent || p.ContrastFg != c.ContrastFg {
		t.Fatalf("palette %+v", p)
	}
}

// TestBarPressed: in the built-in themes a pressed button goes a step
// beyond the hover color, away from the bar (lighter in Dark, darker in
// Light).
func TestBarPressed(t *testing.T) {
	for _, c := range []struct {
		name    string
		cs      Colors
		lighter bool
	}{{Dark, DarkColors(), true}, {Light, LightColors(), false}} {
		bar, hover, pressed := int(c.cs.Bar.R), int(c.cs.BarHover.R), int(c.cs.BarPressed.R)
		if !c.lighter {
			bar, hover, pressed = -bar, -hover, -pressed
		}
		if !(bar < hover && hover < pressed) {
			t.Errorf("%s: bar %v, hover %v, pressed %v", c.name, c.cs.Bar, c.cs.BarHover, c.cs.BarPressed)
		}
	}
}

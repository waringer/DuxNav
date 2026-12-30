package theme

import "image/color"

// Colors are the color tokens of a theme. Widgets take their colors only
// from here, never hard-coded ones.
type Colors struct {
	Bg             color.NRGBA // list background
	BgAlt          color.NRGBA // alternating rows
	Bar            color.NRGBA // toolbars, header, status bar
	BarHover       color.NRGBA
	BarPressed     color.NRGBA // a button while pressed or while its menu is open
	Border         color.NRGBA
	Sel            color.NRGBA // selected rows
	SelInactive    color.NRGBA // selected rows of the inactive lister
	CursorInactive color.NRGBA // cursor frame of the inactive lister
	Cursor         color.NRGBA // frame of the cursor row
	Fg             color.NRGBA
	FgDim          color.NRGBA // secondary text, hidden files
	FgDir          color.NRGBA // folder names
	FgOff          color.NRGBA // disabled controls
	Accent         color.NRGBA
	ContrastFg     color.NRGBA // text on Accent (buttons of the material widgets)
	Error          color.NRGBA
	Attention      color.NRGBA // a tab waiting for an answer
	MeterBg        color.NRGBA
	MeterFull      color.NRGBA // free-space meter above 90 %
	Graph          color.NRGBA // background of the throughput graph
	GraphGrid      color.NRGBA // grid lines of the throughput graph
	Overlay        color.NRGBA // scrim behind dialogs
	Hover          color.NRGBA // over the row under the mouse (translucent)
}

// Names of the built-in themes.
//
//i18n:skip values, not shown
const (
	Dark  = "dark"
	Light = "light"
)

// Names returns the names of the built-in themes, the default first.
func Names() []string { return []string{Dark, Light} }

// Builtin returns the colors of the built-in theme name.
func Builtin(name string) (Colors, bool) {
	switch name {
	case Dark:
		return DarkColors(), true
	case Light:
		return LightColors(), true
	}
	return Colors{}, false
}

// Named returns the colors of the built-in theme name, or those of the
// default (dark) theme if there is none of that name (also for "").
func Named(name string) Colors {
	if c, ok := Builtin(name); ok {
		return c
	}
	return DarkColors()
}

// DarkColors are the colors of the default dark theme.
func DarkColors() Colors {
	return Colors{
		Bg:             rgb(0x1e1e1e),
		BgAlt:          rgb(0x232323),
		Bar:            rgb(0x2b2b2e),
		BarHover:       rgb(0x3a3a3e),
		BarPressed:     rgb(0x48484d),
		Border:         rgb(0x3c3c3c),
		Sel:            rgb(0x264f78),
		SelInactive:    rgb(0x3a3d41),
		CursorInactive: rgb(0x5a5a5a),
		Cursor:         rgb(0x8ab4e8),
		Fg:             rgb(0xd4d4d4),
		FgDim:          rgb(0x8c8c8c),
		FgDir:          rgb(0xe8c05a),
		FgOff:          rgb(0x5a5a5a),
		Accent:         rgb(0x3794ff),
		ContrastFg:     rgb(0xffffff),
		Error:          rgb(0xf48771),
		Attention:      rgb(0xcca700),
		MeterBg:        rgb(0x3c3c3c),
		MeterFull:      rgb(0xd9534f),
		Graph:          rgb(0x121212),
		GraphGrid:      rgb(0x2a2a2a),
		Overlay:        color.NRGBA{A: 0x80},
		Hover:          color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x14},
	}
}

// LightColors are the colors of the built-in light theme.
func LightColors() Colors {
	return Colors{
		Bg:             rgb(0xffffff),
		BgAlt:          rgb(0xf6f6f6),
		Bar:            rgb(0xebebed),
		BarHover:       rgb(0xdcdce0),
		BarPressed:     rgb(0xcdcdd2),
		Border:         rgb(0xc8c8c8),
		Sel:            rgb(0xb9d7f5),
		SelInactive:    rgb(0xe1e3e8),
		CursorInactive: rgb(0xa0a0a0),
		Cursor:         rgb(0x0060c0),
		Fg:             rgb(0x1f1f1f),
		FgDim:          rgb(0x6e6e6e),
		FgDir:          rgb(0x8a5a00),
		FgOff:          rgb(0xa8a8a8),
		Accent:         rgb(0x005fb8),
		ContrastFg:     rgb(0xffffff),
		Error:          rgb(0xc72e0f),
		Attention:      rgb(0xbf8803),
		MeterBg:        rgb(0xd6d6d6),
		MeterFull:      rgb(0xc9302c),
		Graph:          rgb(0xfafafa),
		GraphGrid:      rgb(0xe2e2e2),
		Overlay:        color.NRGBA{A: 0x40},
		Hover:          color.NRGBA{A: 0x0f},
	}
}

// DarkBar reports whether the bars are dark (luminance below one half):
// the title bars of the windows then get the dark buttons of the system.
func (c Colors) DarkBar() bool {
	y := 0.2126*float64(c.Bar.R) + 0.7152*float64(c.Bar.G) + 0.0722*float64(c.Bar.B)
	return y < 0.5*0xff
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

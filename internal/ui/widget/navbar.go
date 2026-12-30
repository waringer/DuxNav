package widget

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// NavAction is a button of the NavBar.
type NavAction uint8

const (
	NavBack NavAction = iota
	NavForward
	NavUp
	NavRefresh
	NavFavorite // opens the favorites menu
	navCount
)

// navIcons are the theme icons of the buttons; navSymbols the text
// fallback if the theme lacks one.
var (
	navIcons   = [navCount]string{uiicons.NavBack, uiicons.NavForward, uiicons.NavUp, uiicons.NavRefresh, uiicons.NavFavorite}
	navSymbols = [navCount]string{"←", "→", "↑", "⟳", "☆"}
	// navTips are the tooltips (Tip adds the clicks that open the history
	// and toggle the favorite).
	navTips = [navCount]i18n.Msg{"Back", "Forward", "Up to the parent folder", "Refresh", "Favorites"}
)

// NavBar holds the navigation buttons.
type NavBar struct {
	// Favorite shows the favorite button filled: the folder is a favorite.
	Favorite bool
	// FavoriteToggle is the click on the favorite button that adds or
	// removes the folder, as the tooltip names it ("right-click"); "" if
	// none does.
	FavoriteToggle string
	// BackMenu and ForwardMenu are the clicks on the back and forward
	// buttons that open the history menu ("right-click"); "" if none does.
	BackMenu, ForwardMenu string
	// Wake asks for a frame after d (for the tooltip delay).
	Wake func(d time.Duration)

	buttons  [navCount]widget.Clickable
	menuTags [navCount]int  // secondary and middle clicks
	off      [navCount]bool // greyed in the last layout
	pressed  NavAction      // drawn pressed in the last layout + 1, 0 for none
	tip      Tooltip
}

// Greyed reports whether button a was drawn greyed in the last layout.
func (n *NavBar) Greyed(a NavAction) bool { return n.off[a] }

// Pressed returns the button drawn pressed in the last layout; false if
// none was.
func (n *NavBar) Pressed() (NavAction, bool) { return n.pressed - 1, n.pressed > 0 }

// NavClick is a click on a button of the NavBar.
type NavClick struct {
	Action NavAction
	Button pointer.Buttons // ButtonPrimary, ButtonSecondary, ButtonTertiary, ButtonQuaternary or ButtonQuinary
	Mods   key.Modifiers
}

// OtherClicks reports the secondary and middle clicks and those of the
// mouse buttons 4 and 5 (presses) on the buttons since the last frame, on
// disabled buttons too.
func (n *NavBar) OtherClicks(gtx layout.Context) []NavClick {
	var cs []NavClick
	for i := range n.menuTags {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &n.menuTags[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			pe, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			for _, b := range []pointer.Buttons{pointer.ButtonSecondary, pointer.ButtonTertiary, pointer.ButtonQuaternary, pointer.ButtonQuinary} {
				if pe.Buttons.Contain(b) {
					n.tip.Reset() // no tooltip over a menu or what changed
					cs = append(cs, NavClick{Action: NavAction(i), Button: b, Mods: pe.Modifiers})
					break
				}
			}
		}
	}
	return cs
}

// Layout draws the buttons; enabled reports which are usable. It returns
// the (primary) click on an enabled button, if any.
func (n *NavBar) Layout(gtx layout.Context, th *theme.Theme, enabled func(NavAction) bool) (NavClick, bool) {
	var act NavClick
	var clicked bool
	hovered := 0 // hovered button + 1
	n.pressed = 0
	h := gtx.Dp(th.BarHeight)
	x := 0
	for i := range n.buttons {
		a := NavAction(i)
		on := enabled(a)
		n.off[a] = !on
		b := &n.buttons[i]
		for {
			c, ok := b.Update(gtx)
			if !ok {
				break
			}
			if on {
				act, clicked = NavClick{Action: a, Button: pointer.ButtonPrimary, Mods: c.Modifiers}, true
				n.tip.Reset() // no tooltip over what the click changed
			}
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		bgtx := gtx
		if !on {
			bgtx = gtx.Disabled()
		}
		bgtx.Constraints = layout.Exact(image.Pt(h, h))
		b.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &n.menuTags[a])
			area.Pop()
			hot := on && b.Hovered()
			pressed := hot && b.Pressed()
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			if pressed {
				n.pressed = a + 1
			}
			if hot {
				hovered = i + 1
				pointer.CursorPointer.Add(gtx.Ops)
			}
			c := th.Fg
			if !on {
				c = th.FgOff
			}
			id, sym := navIcons[a], navSymbols[a]
			if a == NavFavorite && n.Favorite {
				id, sym, c = uiicons.NavFavoriteOn, "★", th.FgDir
			}
			return iconOrText(gtx, th, id, sym, c)
		})
		st.Pop()
		x += h
	}
	n.tip.Wake = n.Wake
	var tip string
	var r image.Rectangle
	if i := hovered - 1; i >= 0 && !clicked {
		tip = n.Tip(NavAction(i))
		r = image.Rect(i*h, 0, (i+1)*h, h)
	} else {
		hovered = 0
	}
	n.tip.Layout(gtx, th, hovered, tip, r)
	return act, clicked
}

// Tip returns the tooltip of button a.
func (n *NavBar) Tip(a NavAction) string {
	switch {
	case a == NavBack && n.BackMenu != "":
		return i18n.Tf("%s (%s: history)", i18n.T(navTips[a]), n.BackMenu)
	case a == NavForward && n.ForwardMenu != "":
		return i18n.Tf("%s (%s: history)", i18n.T(navTips[a]), n.ForwardMenu)
	}
	if a == NavFavorite && n.FavoriteToggle != "" {
		if n.Favorite {
			return i18n.Tf("Favorites (%s: remove this folder)", n.FavoriteToggle)
		}
		return i18n.Tf("Favorites (%s: add this folder)", n.FavoriteToggle)
	}
	return i18n.T(navTips[a])
}

// TipShown returns the tooltip drawn by the last Layout, "" if none.
func (n *NavBar) TipShown() string { return n.tip.Drawn() }

// Width is the total width of the bar in pixels.
func (n *NavBar) Width(gtx layout.Context, th *theme.Theme) int {
	return int(navCount) * gtx.Dp(th.BarHeight)
}

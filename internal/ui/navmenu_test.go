package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestHistoryMenuCommand: Go BACK|FORWARD MENU opens the history below its
// button; an item goes there. MENU needs BACK or FORWARD and no COUNT;
// with OTHER it shows the other lister's history.
func TestHistoryMenuCommand(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	x := cmdTarget{p: u.pane(0)}
	if !u.commandDisabled(x, "Go BACK MENU") {
		t.Fatal("Go BACK MENU without history: enabled")
	}
	for line, want := range map[string]string{
		"Go UP MENU":           "MENU needs BACK or FORWARD",
		"Go BACK MENU COUNT=2": "MENU takes no COUNT",
	} {
		d.runBar(line)
		if h := d.tv().cmdBar.Hint; !strings.Contains(h, want) {
			t.Errorf("%s: hint %q", line, h)
		}
		d.closeBar()
	}

	dir := filepath.Join(root, "dir")
	l.Navigate(dir)
	d.settle()
	d.runBar("Go BACK MENU")
	d.frame()
	if !d.menuHas(root) || !d.menuAt(u.navMenuPos(d.gtx(), 0, widget.NavBack)) {
		t.Fatalf("Go BACK MENU: menu %v at %v, want %v", u.menu.IsOpen(), u.menu.Rect(0), u.navMenuPos(d.gtx(), 0, widget.NavBack))
	}
	u.menuActs[menuItem(t, u.menu.Menu(0).Items, root).ID](d.gtx())
	d.closeMenu()
	if !app.SamePath(l.Path, root) {
		t.Fatalf("history item: %q", l.Path)
	}
	d.runBar("Go FORWARD MENU")
	d.frame()
	if !d.menuHas(dir) || !d.menuAt(u.navMenuPos(d.gtx(), 0, widget.NavForward)) {
		t.Fatal("Go FORWARD MENU: no menu below →")
	}
	d.closeMenu()

	// OTHER: the history of the other lister.
	if !u.ws.Dual {
		u.ws.ToggleDual()
	}
	d.settle()
	o := u.ws.Panes[1].Lister()
	o.Navigate(root)
	d.settle()
	o.Navigate(dir)
	d.settle()
	back, _ := o.History()
	if len(back) == 0 {
		t.Fatal("other lister: no history")
	}
	d.runBar("Go BACK MENU OTHER")
	d.frame()
	// A menu too wide for the room beside ← (long paths) is moved left, at
	// most to the window's edge: it stays below ←.
	pos := u.navMenuPos(d.gtx(), 1, widget.NavBack)
	r := u.menu.Rect(0)
	movedLeft := r.Min.X == 0 && r.Max.X > pos.X && r.Min.Y == pos.Y
	if !d.menuHas(tabLabelFull(back[0])) || !d.menuAt(pos) && !movedLeft {
		t.Fatalf("Go BACK MENU OTHER: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
}

// TestFavoriteMenuCommand: Favorite MENU opens the favorites menu below ★;
// it takes no PATH.
func TestFavoriteMenuCommand(t *testing.T) {
	d, _ := newDirDriver(t, "dir")
	u := d.u
	d.runBar("Favorite MENU")
	d.frame()
	if !d.menuHas("Manage favorites…") || !d.menuAt(u.navMenuPos(d.gtx(), 0, widget.NavFavorite)) {
		t.Fatalf("Favorite MENU: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
	d.closeMenu()
	d.runBar("Favorite MENU PATH=x")
	if h := d.tv().cmdBar.Hint; !strings.Contains(h, "MENU takes no PATH") {
		t.Fatalf("Favorite MENU PATH: hint %q", h)
	}
}

// TestNavMenus: by default the right click on ← and the click on ★ open
// their menus at the pointer; bound otherwise, they run that, and the
// tooltips follow.
func TestNavMenus(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	dir := filepath.Join(root, "dir")
	l.Navigate(dir)
	d.settle()
	back, star := d.navPoint(widget.NavBack), d.navPoint(widget.NavFavorite)
	nav := &u.panes[0].nav

	d.clickMods(back, 0, true)
	d.frame()
	if !d.menuHas(root) || !d.menuAt(pt(back)) {
		t.Fatalf("right click on ←: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
	d.closeMenu()
	d.clickMods(star, 0, false)
	d.frame()
	if !d.menuHas("Manage favorites…") || !d.menuAt(pt(star)) {
		t.Fatal("click on ★: no favorites menu at the pointer")
	}
	d.closeMenu()
	if tip := nav.Tip(widget.NavBack); tip != "Back (right-click: history)" {
		t.Fatalf("tooltip of ←: %q", tip)
	}
	if nav.Greyed(widget.NavFavorite) {
		t.Fatal("★ greyed by default")
	}

	setMouse(t, u, map[string]*string{
		"Back RightClick":  ptr("Go UP"),
		"Favorites Click":  ptr("Favorite TOGGLE"),
		"Back MiddleClick": ptr("Go BACK MENU"),
	})
	d.clickMods(back, 0, true)
	d.settle()
	if u.menu.IsOpen() || !app.SamePath(l.Path, root) {
		t.Fatalf("right click on ← bound to Go UP: menu %v, %q", u.menu.IsOpen(), l.Path)
	}
	d.clickMods(star, 0, false)
	d.settle()
	if u.menu.IsOpen() || u.favorites.Index(l.Path) < 0 {
		t.Fatalf("click on ★ bound to Favorite TOGGLE: menu %v, %v", u.menu.IsOpen(), u.favorites.Items)
	}
	d.frame()
	if tip := nav.Tip(widget.NavFavorite); tip != "Favorites (click: remove this folder)" {
		t.Fatalf("tooltip of ★: %q", tip)
	}
	if tip := nav.Tip(widget.NavBack); tip != "Back (middle-click: history)" {
		t.Fatalf("tooltip of ← with the middle click: %q", tip)
	}

	setMouse(t, u, map[string]*string{"Back RightClick": nil, "Favorites Click": nil})
	d.frame()
	d.clickMods(back, 0, true)
	d.clickMods(star, 0, false)
	d.settle()
	if u.menu.IsOpen() || u.favorites.Index(l.Path) < 0 {
		t.Fatalf("unbound clicks: menu %v, favorite %v", u.menu.IsOpen(), u.favorites.Index(l.Path))
	}
	if tip := nav.Tip(widget.NavBack); tip != "Back" {
		t.Fatalf("tooltip of ← unbound: %q", tip)
	}
	if !nav.Greyed(widget.NavFavorite) {
		t.Fatal("★ without a click: not greyed")
	}
}

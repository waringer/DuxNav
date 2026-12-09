package ui

import (
	"testing"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// captionHook is a fakeHook that records the colors of the title bar.
type captionHook struct {
	fakeHook
	captions []theme.Colors
}

func (h *captionHook) setCaption(c theme.Colors) { h.captions = append(h.captions, c) }

// TestCaptionFollowsTheme: the title bar of the main window gets the colors
// of every theme chosen; an unknown theme keeps them.
func TestCaptionFollowsTheme(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	h := &captionHook{}
	u.hook = h
	u.setCaption() // as on attaching (viewEvent)
	if len(h.captions) != 1 || h.captions[0] != theme.DarkColors() {
		t.Fatalf("attached: %d captions", len(h.captions))
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "light"}}`)
	u.reloadSettings(readSettings())
	if n := len(h.captions); n != 2 || h.captions[1] != theme.LightColors() {
		t.Fatalf("light: %d captions", n)
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "neon"}}`)
	u.reloadSettings(readSettings())
	if n := len(h.captions); n != 2 {
		t.Fatalf("unknown theme (colors stay): %d captions", n)
	}
}

// TestSyncCaption: a job window colors its title bar once hooked and again
// only when the colors change.
func TestSyncCaption(t *testing.T) {
	var shown theme.Colors
	syncCaption(nil, theme.DarkColors(), &shown) // not hooked yet
	syncCaption(&fakeHook{}, theme.DarkColors(), &shown)
	if shown != (theme.Colors{}) {
		t.Fatal("caption shown without a hook that can")
	}
	h := &captionHook{}
	syncCaption(h, theme.DarkColors(), &shown)
	syncCaption(h, theme.DarkColors(), &shown)
	if len(h.captions) != 1 || shown != theme.DarkColors() {
		t.Fatalf("hooked: %d captions", len(h.captions))
	}
	syncCaption(h, theme.LightColors(), &shown)
	if len(h.captions) != 2 || h.captions[1] != theme.LightColors() {
		t.Fatalf("changed: %d captions", len(h.captions))
	}
}

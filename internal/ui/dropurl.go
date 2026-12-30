package ui

import (
	"image"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// urlZone reports whether a link from a browser may be dropped on z: into
// a real folder, not on an accept zone (icon panel, toolbars).
func urlZone(z dropZone) bool {
	return z.accept == nil && z.dir != "" && !app.IsPseudo(z.dir)
}

// OverURL implements dnd.Target: a link becomes an internet shortcut in
// the folder of the zone.
func (t *dropTarget) OverURL(_ dnd.URL, k dnd.Keys, pt image.Point) (dnd.Effect, dnd.Label) {
	t.setOver(pt, true, k&dnd.Alt != 0)
	z, ok := t.u.drop.zones.Load().at(pt)
	if !ok || !urlZone(z) {
		t.setHover(image.Rectangle{})
		return dnd.None, dnd.Label{}
	}
	t.setHover(z.r)
	return dnd.Link, dnd.Label{Name: folderName(z.dir)}
}

// DropURL implements dnd.Target: the job "New file" makes the shortcut
// (.url) in the folder of the zone, also with the right button (there is
// nothing to choose).
func (t *dropTarget) DropURL(link dnd.URL, _ dnd.Keys, pt image.Point, _ dnd.Effect) {
	t.setOver(image.Point{}, false, false)
	z, ok := t.u.drop.zones.Load().at(pt)
	if !ok || !urlZone(z) {
		return
	}
	u := t.u
	name, data, err := app.InternetShortcut(link.URL, link.Title)
	if err != nil {
		u.post(func() {
			u.tabError(z.l, i18n.T("Cannot drop"), i18n.Tf("The link %s cannot become a shortcut: %v.", link.URL, err))
		})
		return
	}
	u.post(func() {
		u.addJob(job.Spec{Kind: job.Create, Dest: z.dir, Names: []string{name}, Data: data}, jobFollow{l: z.l, dir: z.dir})
	})
}

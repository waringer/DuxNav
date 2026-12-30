package ui

import (
	"fmt"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
)

// reloadFavorites applies favorites.json as read after a change of the
// file: a missing file leaves no favorites; one that cannot be read keeps
// them, but they cannot be changed, with a dialog once until it can be
// read again. A file this window wrote changes nothing. While favorites
// are edited (favoritesBusy) it waits for that to end
// (applyPendingFavorites).
func (u *Window) reloadFavorites(r app.FavoritesRead) {
	if u.favorites.Own(r) {
		u.favoritesPending = nil // the file has what this window wrote again
		return
	}
	if u.favoritesBusy() {
		u.favoritesPending = &r
		return
	}
	u.favoritesPending = nil
	switch {
	case r.Err != nil:
		u.favoritesUnreadable(r)
	default:
		u.favorites.Apply(r)
		u.closeConfigError(app.FavoritesFile)
	}
	if p := &u.favPanel; p.show {
		p.setRows(p.loadRows())
		favDoc{u}.checkAll()
	}
	u.invalidate()
}

// favoritesUnreadable locks the favorites and reports why.
func (u *Window) favoritesUnreadable(r app.FavoritesRead) {
	dlog.Errorf("favorites: %v", r.Err)
	u.favorites.Apply(r)
	u.showConfigError(app.FavoritesFile, configErrRead, i18n.T("Favorites"), i18n.Tf("%s cannot be read:\n%v\nThe favorites stay as they were; changing them is off until the file can be read again.", app.FavoritesFile, r.Err))
}

// favoritesBusy reports whether something refers to a favorite by its
// place: the page "Favorites" edits or drags a row or has its menu open,
// or the tree renames a row. A reloaded favorites.json waits until it ends
// (favoritesPending).
func (u *Window) favoritesBusy() bool {
	p := &u.favPanel
	return p.edit.on || p.drag.on || u.favState.draft != nil || p.show && u.menu.IsOpen() ||
		u.treeVisible() && u.tree.view.Renaming()
}

// applyPendingFavorites applies a reloaded favorites.json that waited, once
// the favorites are no longer busy, and then lets them follow the folders
// moved meanwhile.
func (u *Window) applyPendingFavorites() {
	if r := u.favoritesPending; r != nil && !u.favoritesBusy() {
		u.reloadFavorites(*r)
	}
	u.favoritesFollow()
}

// folderMoves are the folders a job moved one after the other and those it
// renamed at once (a bulk rename).
type folderMoves struct{ inOrder, atOnce []app.Move }

// favoritesMoved lets the favorites follow the folders a job moved, now or
// once it is possible (favoritesFollow).
func (u *Window) favoritesMoved(m folderMoves) {
	if len(m.inOrder) == 0 && len(m.atOnce) == 0 {
		return
	}
	u.favoritesMoves = append(u.favoritesMoves, m)
	u.favoritesFollow()
}

// favoritesFollow lets the favorites follow the moved folders noted
// (favoritesMoved). It waits while they are edited; for a reloaded
// favorites.json that waits, which a change here would replace; and while
// the file cannot be read.
func (u *Window) favoritesFollow() {
	if len(u.favoritesMoves) == 0 || u.favoritesBusy() || u.favoritesPending != nil || u.favorites.Err != nil {
		return
	}
	ms := u.favoritesMoves
	u.favoritesMoves = nil
	for _, m := range ms {
		u.favorites.MovedInOrder(m.inOrder)
		u.favorites.MovedAll(m.atOnce)
	}
	if u.favPanel.show {
		favDoc{u}.checkAll()
	}
	u.invalidate()
}

// takePendingFavorites settles a reloaded favorites.json that waited while
// a favorite was changed here, before the change is saved: the change
// replaces it, with a message, unless it is missing (written again by the
// change) or cannot be read (locked: nothing is written).
func (u *Window) takePendingFavorites() {
	r := u.favoritesPending
	if r == nil {
		return
	}
	u.favoritesPending = nil
	switch {
	case !r.Exists:
	case r.Err != nil:
		u.favoritesUnreadable(*r)
	default:
		dlog.Printf("favorites: changed outside while changed here; replaced")
		u.showError(i18n.T("Favorites"), i18n.Tf("%s was changed outside DuxNav while the favorites were changed here.\nThe change made here replaces it.", app.FavoritesFile))
	}
}

// fileLocked is why command cmd is off while file cannot be read.
func fileLocked(cmd, file string) error {
	return fmt.Errorf("%s: %w", cmd, i18n.Errorf("%w: %s cannot be read", command.ErrDisabled, file))
}

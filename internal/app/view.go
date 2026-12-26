package app

// ViewMode is how a lister shows its entries.
type ViewMode uint8

const (
	ViewDetails     ViewMode = iota // one row per entry with columns
	ViewList                        // names in columns, top to bottom
	ViewIcons                       // tiles with medium icons
	ViewLargeIcons                  // tiles with large icons
	ViewXLargeIcons                 // tiles with extra large icons (M10a)
	ViewHugeIcons                   // tiles with huge icons (M10a)
	ViewPower                       // as ViewDetails, with large icons in higher rows (M10d)
)

var viewModeNames = [...]string{"details", "list", "icons", "largeIcons", "xlargeIcons", "hugeIcons", "power"}

// String is the name of v in the session ("details", "list", …).
func (v ViewMode) String() string {
	if int(v) < len(viewModeNames) {
		return viewModeNames[v]
	}
	return viewModeNames[0]
}

// ViewOf returns the view called name; unknown names give ViewDetails.
func ViewOf(name string) ViewMode {
	for i, n := range viewModeNames {
		if n == name {
			return ViewMode(i)
		}
	}
	return ViewDetails
}

// SetView switches how the lister shows its entries.
func (l *Lister) SetView(v ViewMode) {
	regroup := l.Sort.Group != GroupNone && v.ShowsGroups() != l.View.ShowsGroups()
	l.View = v
	if regroup {
		l.setSortSpec(l.Sort)
	}
}

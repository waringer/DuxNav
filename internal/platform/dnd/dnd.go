// Package dnd lets files from other applications be dropped onto a window
// (OLE drag & drop on Windows). On other systems Register is not supported.
package dnd

import (
	"errors"
	"image"
)

// ErrNotResponding: the system did not prepare a drag in time.
//
//lint:ignore ST1005 Windows is a name
var ErrNotResponding = errors.New("Windows is not responding")

// Effect is what a drop does (the DROPEFFECT values).
type Effect uint32

const (
	None Effect = 0
	Copy Effect = 1
	Move Effect = 2
	Link Effect = 4
)

// Keys are the modifier keys and mouse button of a drag.
type Keys uint8

const (
	Shift Keys = 1 << iota
	Ctrl
	Alt
	Right // dragged with the right mouse button
)

// Target receives the drags over a window. Its methods run on a drop
// thread of their own (one per window), not on the window's thread; they
// must not wait for the window's thread, which may be the drag source.
type Target interface {
	// Over returns what a drop of paths at pt (in window pixels) would do
	// and the label of the drag image's description. If the source does not
	// allow that effect but allows Link (a drive, as in Explorer), the drop
	// links.
	Over(paths []string, k Keys, pt image.Point) (Effect, Label)
	// Leave tells that the drag left the window or was cancelled.
	Leave()
	// Drop drops paths at pt with the effect e, which Over chose (or Link,
	// see there) and the source allows; it is never None. allowed are the
	// effects the source allows, for the menu of a right drag.
	Drop(paths []string, k Keys, pt image.Point, e, allowed Effect)
	// OverURL is Over for a link dragged from a browser (no paths).
	OverURL(u URL, k Keys, pt image.Point) (Effect, Label)
	// DropURL drops a link at pt; e is never None.
	DropURL(u URL, k Keys, pt image.Point, e Effect)
}

// Label describes a drop under the drag image: Name is the folder for the
// standard text of the effect ("Copy to Name"), Text a text of its own
// instead ("Use icons"); with the effect None a Text tells why not (or
// how). Both empty: the source's default.
type Label struct {
	Name string
	Text string
}

// ErrUnsupported is returned by Register on systems without drag & drop.
var ErrUnsupported = errors.New("drag and drop not supported")

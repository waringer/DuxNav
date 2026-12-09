//go:build !windows

package ui

import (
	"context"
	"image"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// nativeState is empty: there is no shell menu outside Windows.
type nativeState struct{}

func (u *Window) addShellMenu(*widget.Menu, *app.Lister, []string, bool, bool, image.Point) {}
func (u *Window) closeShellMenu()                                                           {}
func (u *Window) stopMenus() []stopper                                                      { return nil }
func (u *Window) stopOps() []stopper                                                        { return nil }

func (u *Window) hwnd() uintptr { return 0 }

// hasRecycleBin: the recycle bin is no location outside Windows yet.
const hasRecycleBin = false

// binItems: no recycle bin outside Windows yet.
func (u *Window) binItems(context.Context) ([]string, error) { return nil, nil }

// recycler: no recycle bin support outside Windows yet.
func (u *Window) recycler() func(context.Context, []string, func(orig, bin string)) error {
	return nil
}

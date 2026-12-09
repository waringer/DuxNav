//go:build !windows

package platform

import "context"

// SystemDarkMode reports whether the system asks apps for dark colors;
// ok is false if it does not say (not known on this platform yet).
func SystemDarkMode() (dark, ok bool) { return false, false }

// WatchSystemDarkMode calls changed whenever the light/dark choice of the
// system may have changed, until ctx ends; nothing on this platform yet.
func WatchSystemDarkMode(ctx context.Context, changed func()) error {
	<-ctx.Done()
	return nil
}

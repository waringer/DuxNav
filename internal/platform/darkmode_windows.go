package platform

import (
	"context"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// personalizeKey holds the light/dark choice of Windows for apps.
const personalizeKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// SystemDarkMode reports whether the system asks apps for dark colors;
// ok is false if it does not say (older Windows). Reads the registry:
// not on the UI goroutine, except at start.
func SystemDarkMode() (dark, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false, false
	}
	return v == 0, true
}

// WatchSystemDarkMode calls changed on its own goroutine whenever the
// light/dark choice of the system may have changed, until ctx ends.
func WatchSystemDarkMode(ctx context.Context, changed func()) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.NOTIFY)
	if err != nil {
		return err
	}
	defer k.Close()
	ev, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	// Polled so that the end of ctx is seen without another event.
	const poll = 250 * time.Millisecond
	for {
		if err := windows.RegNotifyChangeKeyValue(windows.Handle(k), false, windows.REG_NOTIFY_CHANGE_LAST_SET, ev, true); err != nil {
			return err
		}
		for {
			if ctx.Err() != nil {
				return nil
			}
			r, err := windows.WaitForSingleObject(ev, uint32(poll/time.Millisecond))
			if err != nil {
				return err
			}
			if r == windows.WAIT_OBJECT_0 {
				break
			}
		}
		changed()
	}
}

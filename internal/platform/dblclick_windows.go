//go:build windows

package platform

import (
	"time"

	"golang.org/x/sys/windows"
)

var procGetDoubleClickTime = windows.NewLazySystemDLL("user32.dll").NewProc("GetDoubleClickTime")

// DoubleClickTime is the user's double click interval.
func DoubleClickTime() time.Duration {
	ms, _, _ := procGetDoubleClickTime.Call()
	if ms == 0 {
		return 500 * time.Millisecond
	}
	return time.Duration(ms) * time.Millisecond
}

//go:build !windows

package platform

import (
	"context"
	"errors"
)

// WatchRecycleBin calls changed whenever the recycle bin changes, until
// ctx ends; there is no recycle bin on this platform yet.
func WatchRecycleBin(ctx context.Context, changed func()) error {
	return errors.ErrUnsupported
}

// NotifyRecycleBinChanged tells the system that the recycle bin changed;
// nothing on this platform yet.
func NotifyRecycleBinChanged() {}

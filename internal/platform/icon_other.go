//go:build !windows

package platform

import (
	"errors"
	"image"
)

// IconThread is a no-op outside Windows.
func IconThread() (func(), error) { return func() {}, nil }

// IconIndex is only supported on Windows yet.
func IconIndex(string, bool, bool) (IconID, error) { return 0, errors.ErrUnsupported }

// IconOverlay is only supported on Windows yet.
func IconOverlay(string) (IconID, error) { return 0, errors.ErrUnsupported }

// IconImage is only supported on Windows yet.
func IconImage(IconID, int) (*image.NRGBA, error) { return nil, errors.ErrUnsupported }

// IconCount is only supported on Windows yet.
func IconCount(string) (int, error) { return 0, nil }

// FileIconIndex is only supported on Windows yet.
func FileIconIndex(string, int) (IconID, error) { return 0, errors.ErrUnsupported }

// StockIconIndex returns the system image list index of a stock icon.
func StockIconIndex(int) (IconID, error) { return 0, errors.ErrUnsupported }

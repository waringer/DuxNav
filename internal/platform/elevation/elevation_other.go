//go:build !windows

package elevation

import (
	"context"

	"github.com/waringer/DuxNav/internal/elevate"
)

// Supported: jobs can run elevated on this system.
const Supported = false

func launchRunas(context.Context, uintptr) (*elevate.Client, error) { return nil, ErrUnsupported }

func currentOwner(main uintptr) uintptr { return main }

// RunHelper is the helper process; there is none on this system.
func RunHelper([]string, elevate.FS) error { return ErrUnsupported }

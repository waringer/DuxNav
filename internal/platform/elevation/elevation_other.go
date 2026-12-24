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
func RunHelper([]string, func() elevate.FS) int { return 1 }

// StartProgram is only supported on Windows.
func StartProgram(uintptr, string, string) error { return ErrUnsupported }

// RunStarter is only supported on Windows.
func RunStarter([]string) int { return 1 }

//go:build !windows

package autostart

// Status reports Off: there is no autostart outside Windows.
func (r Run) Status() (State, string, error) { return Off, "", ErrUnsupported }

// Enable is not supported outside Windows.
func (r Run) Enable(exe string) error { return ErrUnsupported }

// Disable is not supported outside Windows.
func (r Run) Disable() error { return ErrUnsupported }

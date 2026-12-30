//go:build !windows

package shellreg

// Status reports Off outside Windows.
func (c Classes) Status() (State, string, error) { return Off, "", ErrUnsupported }

// Enable is not available outside Windows.
func (c Classes) Enable(exe, label string) error { return ErrUnsupported }

// SetLabel is not available outside Windows.
func (c Classes) SetLabel(exe, label string) error { return ErrUnsupported }

// Disable is not available outside Windows.
func (c Classes) Disable() error { return ErrUnsupported }

// Hooks is not available outside Windows.
func (c Classes) Hooks() ([]string, error) { return nil, ErrUnsupported }

// Package win hooks into the native main window on Windows: it subclasses
// the window procedure of the Gio window to track and restore the window
// placement. On other systems the package is empty.
package win

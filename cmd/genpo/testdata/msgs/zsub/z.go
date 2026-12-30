// Package zsub is read before the package that imports it, but its file
// comes later by name.
package zsub

import "github.com/waringer/DuxNav/internal/i18n"

// Text is in msgs.go, too.
var Text i18n.Msg = "Direct"

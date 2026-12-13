//go:build !windows

package startup

import "time"

// begin is when the package was initialised.
var begin = time.Now()

// processStart is begin: the time of the process itself is not asked for.
func processStart() time.Time { return begin }

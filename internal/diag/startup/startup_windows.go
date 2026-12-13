package startup

import (
	"time"

	"golang.org/x/sys/windows"
)

// begin is the fallback start: when the package was initialised.
var begin = time.Now()

// processStart is when Windows created the process: loading the
// executable and a virus scan of it count too.
func processStart() time.Time {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return begin
	}
	if t := time.Unix(0, created.Nanoseconds()); t.Before(begin) {
		return t
	}
	return begin
}

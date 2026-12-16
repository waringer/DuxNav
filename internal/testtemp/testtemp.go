// Package testtemp gives tests a temp folder with long names and no hidden
// folder on its way, whatever the machine's TEMP is.
//
// Tests compare paths under t.TempDir() with paths the system reports and
// reveal them in the folder tree. Two settings break that, and both are
// Windows' defaults:
//   - TEMP given with 8.3 short names (C:\Users\RUNNER~1\..., as on GitHub
//     runners): the system reports the long names;
//   - TEMP below a hidden folder (%LOCALAPPDATA%\Temp, AppData being hidden
//     by default): the tree does not list hidden folders.
//
// Setup, called from TestMain, points TMP and TEMP at a suitable folder.
// If needed it makes one below %PUBLIC%; a run that is killed (a test
// timeout panics past the cleanup) leaves it behind, so Setup removes such
// folders once they are a day old. Its cleanup also removes the
// configuration directory config.Dir gives a test binary.
package testtemp

import (
	"os"

	"github.com/waringer/DuxNav/internal/config"
)

// Setup makes the temp folder of the tests (os.TempDir) one with long names
// and without hidden folders on its way, if it is not; the returned function
// removes the configuration directory of the tests (config.Dir makes one in
// the temp folder) and a folder Setup created. Call it in TestMain before
// m.Run.
func Setup() (cleanup func()) {
	dir, created := suitable(os.TempDir())
	if dir != "" {
		os.Setenv("TMP", dir)
		os.Setenv("TEMP", dir)
	}
	return func() {
		config.RemoveTestDir()
		if created {
			os.RemoveAll(dir)
		}
	}
}

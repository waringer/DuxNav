// Package testtemp gives tests a temp folder that behaves like the one on a
// developer machine, whatever the machine's TEMP is.
//
// Tests compare paths under t.TempDir() with paths the system reports and
// reveal them in the folder tree. Two common settings break that:
//   - TEMP given with 8.3 short names (C:\Users\RUNNER~1\..., as on GitHub
//     runners): the system reports the long names;
//   - TEMP below a hidden folder (%LOCALAPPDATA%\Temp, AppData being hidden
//     by default): the tree does not list hidden folders.
//
// Setup, called from TestMain, points TMP and TEMP at a suitable folder.
package testtemp

import "os"

// Setup makes the temp folder of the tests (os.TempDir) one with long names
// and without hidden folders on its way, if it is not; the returned function
// removes a folder Setup created. Call it in TestMain before m.Run.
func Setup() (cleanup func()) {
	dir, created := suitable(os.TempDir())
	if dir == "" {
		return func() {}
	}
	os.Setenv("TMP", dir)
	os.Setenv("TEMP", dir)
	if !created {
		return func() {}
	}
	return func() { os.RemoveAll(dir) }
}

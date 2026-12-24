package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/instance"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/version"
)

// updatedFromEnv names the version an update replaced; the new executable
// gets it and the window says so once. An environment variable, not a
// flag: the release installed may be older than this code, and an unknown
// flag ends it at once (flag.Parse), without a console to say so.
const updatedFromEnv = "DUXNAV_UPDATED_FROM"

// takeUpdatedFrom returns the version an update replaced ("" if none) and
// removes it from the environment, so programs DuxNav starts do not get it.
func takeUpdatedFrom() string {
	v := os.Getenv(updatedFromEnv)
	os.Unsetenv(updatedFromEnv)
	return v
}

// updateCommand starts exe with paths, after an update telling it the
// version from.
func updateCommand(exe, from string, paths []string) *exec.Cmd {
	var args []string
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	if from != "" {
		cmd.Env = append(cmd.Env, updatedFromEnv+"="+from)
	}
	return cmd
}

// Variables for tests.
var (
	runningVersion = version.Version
	runningExe     = os.Executable
	elevatedByUAC  = platform.ElevatedByUAC
)

// errAdminUpdate: every program of the account can change the stage, its
// checksum too, and must not get a program of its own run or put into a
// protected folder with administrator rights that way.
var errAdminUpdate = errors.New("DuxNav runs as administrator and does not install updates then. " +
	"Start it normally to update, or unpack the new version by hand if only administrators can change its folder")

// installUpdate replaces the running executable with a release that waits
// in the stage for it (see update.Pending), in a release build only: a dev
// build sharing the configuration must not put a release over itself, and not
// as administrator (errAdminUpdate). It returns the executable and the version
// replaced if it did. A failure is noted in the stage, so the window reports it
// and it is not tried again.
func installUpdate() (exe, from string, ok bool) {
	from = runningVersion()
	if !update.IsRelease(from) {
		return "", "", false
	}
	exe, err := runningExe()
	if err != nil {
		log.Printf("update: %v", err)
		return "", "", false
	}
	dir, err := update.StageDir()
	if err != nil {
		log.Printf("update: %v", err)
		return "", "", false
	}
	st, ok := update.Pending(dir, exe, from)
	if !ok {
		return "", "", false
	}
	if elevatedByUAC() {
		err = errAdminUpdate
	} else {
		err = st.Install(exe)
	}
	if err != nil {
		log.Printf("update: installing %s failed: %v", st.Tag, err)
		if err := st.MarkFailed(err); err != nil {
			log.Printf("update: %v", err)
		}
		return "", "", false
	}
	log.Printf("update: %s installed over %s", st.Tag, from)
	return exe, from, true
}

// startUpdated starts exe with paths, after an update telling it the
// version from; a failure is shown in a message box, the window is gone.
func startUpdated(exe, from string, paths []string) {
	cmd := updateCommand(exe, from, paths)
	if err := cmd.Start(); err != nil {
		log.Printf("update: starting %s: %v", exe, err)
		instance.Alert(fmt.Sprintf("DuxNav cannot be started again: %v", err))
		return
	}
	cmd.Process.Release()
}

// cleanupUpdate removes what the last update left next to the executable.
func cleanupUpdate() {
	if exe, err := os.Executable(); err == nil {
		update.Cleanup(exe)
	}
}

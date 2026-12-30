// Command duxnav is the DuxNav file manager.
//
// Usage:
//
//	duxnav [path ...]
//
// The last session is restored; each path opens in a tab of the active
// lister, the last one becomes current. A tab that shows the folder already
// is used again; a file opens its folder with the cursor on it. Without a
// session (first start) both listers show the first path or the home
// folder.
//
// Only one instance runs per configuration directory: a later start hands
// its paths to the running instance, which opens them the same way and
// comes to the front.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/diag/pprofsrv"
	"github.com/waringer/DuxNav/internal/diag/startup"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/platform/instance"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/ui"
)

// config.LogFile in the configuration directory gets the log; above
// logLimit bytes (also while running) it is moved to config.LogFile.1, so
// both together stay at about twice logLimit.
const logLimit = 1 << 20

// logFlushTimeout bounds the wait for the queued log lines on exit.
const logFlushTimeout = 2 * time.Second

// logTo sends the standard log to w, each line with date and time (local,
// with microseconds). Without a console Gio's init has taken the time off
// (it logs to OutputDebugString, whose viewers add it).
func logTo(w io.Writer) {
	log.SetOutput(w)
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
}

func main() {
	// The elevated helper (started by the main process with UAC) serves
	// file system calls and nothing else: no instance check, no window, no
	// file of its own (the folder of the user may lead anywhere).
	if len(os.Args) > 1 && os.Args[1] == elevation.HelperFlag {
		os.Exit(elevation.RunHelper(os.Args[2:], newHelperFS))
	}
	// Started the same way for one program in a folder only administrators
	// can read: starts it and ends.
	if len(os.Args) > 1 && os.Args[1] == elevation.StartFlag {
		os.Exit(elevation.RunStarter(os.Args[2:]))
	}
	startup.Mark("main") // loading the executable, a virus scan, the runtime
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: %s [path ...]\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	since := ui.Since{UpdatedFrom: takeEnv(updatedFromEnv), Restored: takeEnv(restoredEnv)}
	var atSignIn bool
	os.Args, atSignIn = takeAutostart(os.Args)
	flag.Parse()

	paths := startArgs(flag.Args())
	home, _ := os.UserHomeDir()

	key, err := config.Dir()
	if err != nil {
		key = "default"
	}
	// Built with -H windowsgui there is no console: log into a file too.
	// The file first, MultiWriter stops at the first failing writer.
	if f, err := config.OpenLog(config.LogFile, logLimit); err == nil {
		logTo(io.MultiWriter(f, os.Stderr))
		f.CrashOutput() // panics too, else lost without console
		defer f.Close()
	}
	startup.Mark("log")
	remote := make(chan []string, 16)
	primary, forwarded, err := instance.Start(key, instance.Message{Paths: paths, Quiet: atSignIn}, func(m instance.Message) {
		if p, ok := remotePaths(m); ok {
			remote <- p
		}
	})
	switch {
	case forwarded:
		return
	case errors.Is(err, instance.ErrUnreachable):
		// A second instance would overwrite the session and favorites of
		// the first one.
		instance.Alert("DuxNav is already running but does not respond.") //i18n:skip the settings with the language are not loaded yet
		os.Exit(1)
	case err != nil:
		log.Printf("instance: %v (running without single-instance check)", err)
	}
	startup.Mark("instance")
	// A release downloaded to install at this start replaces the
	// executable, which starts anew; the window has not opened yet.
	if exe, from, ok := installUpdate(); ok {
		if primary != nil {
			primary.Close()
		}
		startUpdated(exe, from, since.Restored, paths)
		dlog.Flush(logFlushTimeout)
		os.Exit(0)
	}
	startup.Mark("update")
	go cleanupUpdate()
	go func() {
		if err := stage.Sweep(); err != nil {
			log.Printf("stage: %v", err)
		}
	}()
	if addr := os.Getenv(pprofsrv.Env); addr != "" {
		startPprof(addr)
	}

	go func() {
		w := new(gioapp.Window)
		w.Option(
			gioapp.Title("DuxNav"), //i18n:skip the name of the program
			gioapp.Size(unit.Dp(1200), unit.Dp(800)),
			gioapp.MinSize(unit.Dp(ui.MinWindowWidth), unit.Dp(ui.MinWindowHeight)),
		)
		exit, err := ui.Run(w, paths, home, since, remote, atSignIn)
		restored := ""
		if exit.Restore != nil {
			// All is saved. Before primary closes: no other start may read
			// the configuration while it is replaced.
			restored = exit.Restore.Apply()
		}
		if primary != nil {
			primary.Close()
		}
		if err != nil {
			dlog.Errorf("%v", err)
		}
		if exit.Restart && err == nil {
			// Update, Restart now or a restore: install, then start the executable,
			// the new one or, if installing failed, the old one, which
			// reports why.
			exe, from, ok := installUpdate()
			if !ok {
				exe, _ = os.Executable()
				from = ""
			}
			startUpdated(exe, from, restored, nil)
		}
		dlog.Printf("DuxNav exits")
		dlog.Flush(logFlushTimeout)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}()
	gioapp.Main()
}

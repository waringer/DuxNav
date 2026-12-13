// Command duxnav is the DuxNav file manager.
//
// Usage:
//
//	duxnav [path]
//
// The last session is restored; a path opens as a new tab in the active
// lister. Without a session (first start) both listers show the path or
// the home folder.
//
// Only one instance runs per configuration directory: a later start hands
// its path to the running instance, which opens it as a new tab and comes
// to the front.
package main

import (
	"context"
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
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/platform/instance"
	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/ui"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// config.LogFile in the configuration directory gets the log; above
// logLimit bytes (also while running) it is moved to config.LogFile.1, so
// both together stay at about twice logLimit.
const logLimit = 1 << 20

// helperLogFile is the log of the elevated helper process.
const helperLogFile = "duxnav-helper.log"

// logFlushTimeout bounds the wait for the queued log lines on exit.
const logFlushTimeout = 2 * time.Second

// helperFS is what the elevated helper serves: the local file system,
// shortcuts and the recycle bin.
type helperFS struct {
	local.FS
	ops *shell.Lane
}

var (
	_ elevate.Linker   = (*helperFS)(nil)
	_ elevate.Recycler = (*helperFS)(nil)
)

func (*helperFS) Link(ctx context.Context, lnk, target string) error {
	return platform.CreateLink(ctx, lnk, target)
}

// Recycle moves paths into the recycle bin; the questions of the shell
// belong to owner, a window of the main process.
func (f *helperFS) Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	err := f.ops.Recycle(ctx, paths, owner, done)
	if errors.Is(err, shell.ErrAborted) && ctx.Err() == nil {
		return elevate.ErrDeclined
	}
	return err
}

// logTo sends the standard log to w, each line with date and time (local,
// with microseconds). Without a console Gio's init has taken the time off
// (it logs to OutputDebugString, whose viewers add it).
func logTo(w io.Writer) {
	log.SetOutput(w)
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
}

func main() {
	// The elevated helper (started by the main process with UAC) serves
	// file system calls and nothing else: no instance check, no window.
	if len(os.Args) > 1 && os.Args[1] == elevation.HelperFlag {
		if f, err := config.OpenLog(helperLogFile, logLimit); err == nil {
			logTo(f)
			defer f.Close()
		}
		if err := elevation.RunHelper(os.Args[2:], &helperFS{ops: shell.NewLane(nil)}); err != nil {
			log.Printf("elevated helper: %v", err)
		}
		dlog.Flush(logFlushTimeout) // lines of the platform code it ran
		return
	}
	startup.Mark("main") // loading the executable, a virus scan, the runtime
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: %s [path]\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	updatedFrom := takeUpdatedFrom()
	flag.Parse()

	start := flag.Arg(0)
	if start != "" {
		if abs, err := filepath.Abs(start); err == nil {
			start = abs
		}
	}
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
	var paths []string
	if start != "" {
		paths = []string{start}
	}
	remote := make(chan []string, 16)
	primary, forwarded, err := instance.Start(key, paths, func(m instance.Message) { remote <- m.Paths })
	switch {
	case forwarded:
		return
	case errors.Is(err, instance.ErrUnreachable):
		// A second instance would overwrite the session and favorites of
		// the first one.
		instance.Alert("DuxNav is already running but does not respond.")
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
		startUpdated(exe, from, paths)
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
			gioapp.Title("DuxNav"),
			gioapp.Size(unit.Dp(1200), unit.Dp(800)),
			gioapp.MinSize(unit.Dp(ui.MinWindowWidth), unit.Dp(ui.MinWindowHeight)),
		)
		restart, err := ui.Run(w, start, home, updatedFrom, remote)
		if primary != nil {
			primary.Close()
		}
		if err != nil {
			dlog.Errorf("%v", err)
		}
		if restart && err == nil {
			// Update or Restart now: install, then start the executable,
			// the new one or, if installing failed, the old one, which
			// reports why.
			exe, from, ok := installUpdate()
			if !ok {
				exe, _ = os.Executable()
				from = ""
			}
			startUpdated(exe, from, nil)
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

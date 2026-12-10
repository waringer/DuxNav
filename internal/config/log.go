package config

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
)

// Log is a log file in the configuration directory that stays small: once
// a write would take it over limit bytes, it is moved to name.1 (an older
// one is replaced) and a new file is begun. Together both hold at most
// about twice limit. It is safe for concurrent use.
type Log struct {
	mu    sync.Mutex
	path  string
	limit int64
	f     *os.File
	size  int64
	crash bool // the runtime writes fatal errors into f (CrashOutput)
}

// CrashOutput makes the runtime write the report of a fatal error (an
// unrecovered panic, a crash) into the log as well (debug.SetCrashOutput):
// a build without console has no other place for it. The report follows
// the log when it moves aside; Close ends it.
func (l *Log) CrashOutput() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.crash = true
	l.setCrashOutput(l.f)
}

// setCrashOutput hands f (nil: none) to the runtime if CrashOutput is on.
// The runtime holds its own handle of f, which keeps the file from being
// moved aside on Windows: it is released before the file is closed.
func (l *Log) setCrashOutput(f *os.File) {
	if l.crash {
		debug.SetCrashOutput(f, debug.CrashOptions{})
	}
}

// LogFile is the name of the log of DuxNav in the configuration directory.
const LogFile = "duxnav.log"

// LogPath returns the path of LogFile. It may touch the disk (Dir).
func LogPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, LogFile), nil
}

// OpenLog opens name in the configuration directory for appending,
// creating the directory if needed.
func OpenLog(name string, limit int64) (*Log, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Log{path: filepath.Join(dir, name), limit: limit}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Log) open() error {
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	l.f, l.size = f, 0
	if fi, err := f.Stat(); err == nil {
		l.size = fi.Size()
	}
	return nil
}

// Write appends p, moving the file aside first if p would take it over
// the limit.
func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return 0, os.ErrClosed
	}
	if l.size > 0 && l.size+int64(len(p)) > l.limit {
		l.rotate()
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

// rotate moves the file to name.1 and begins a new one. If another
// instance holds the file and it cannot be moved, writing goes on in it,
// and the next try comes after another limit bytes.
func (l *Log) rotate() {
	l.setCrashOutput(nil)
	l.f.Close()
	moved := os.Rename(l.path, l.path+".1") == nil
	if err := l.open(); err != nil {
		l.f = nil
		return
	}
	l.setCrashOutput(l.f)
	if !moved {
		l.size = 0
	}
}

// Close closes the file.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	l.setCrashOutput(nil)
	l.crash = false
	err := l.f.Close()
	l.f = nil
	return err
}

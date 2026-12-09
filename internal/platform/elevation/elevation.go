// Package elevation starts the elevated helper process and connects to it:
// the main process creates a pipe only the user (or administrators) can
// open, starts the helper with the "runas" verb (UAC), checks that the
// client of the pipe is that process and that it knows a random token,
// and then speaks the elevate protocol with it. The helper ends with the
// connection.
package elevation

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
)

// HelperFlag is the first argument of the helper process, followed by the
// pipe name and the token.
const HelperFlag = "--elevated-helper"

// DefaultIdle is how long the helper lives without an elevated job.
const DefaultIdle = 10 * time.Minute

var (
	// ErrDeclined: the user declined the UAC prompt.
	ErrDeclined = errors.New("elevation declined")
	// ErrUnsupported: there is no elevation on this system.
	ErrUnsupported = errors.New("elevation is not supported")
	errClosed      = errors.New("elevation: closed")
)

// Manager holds the connection to one helper process. Jobs lease it while
// they run elevated; once no job has leased it for Idle, the connection is
// closed and the helper ends.
type Manager struct {
	Idle   time.Duration
	launch func(ctx context.Context) (*elevate.Client, error)
	owner  func() uintptr // the window the questions of the shell belong to

	startMu sync.Mutex // one launch (one UAC prompt) at a time

	mu     sync.Mutex
	c      *elevate.Client
	leases int
	timer  *time.Timer
	closed bool
}

// NewManager returns a manager that starts the helper elevated; owner
// returns the window the UAC prompt belongs to.
func NewManager(owner func() uintptr) *Manager {
	return &Manager{Idle: DefaultIdle, launch: func(ctx context.Context) (*elevate.Client, error) {
		return launchRunas(ctx, owner())
	}, owner: func() uintptr { return currentOwner(owner()) }}
}

// ownedFS is the helper's file system with the window that owns the
// questions of the shell when it recycles.
type ownedFS struct {
	*elevate.Client
	owner func() uintptr
}

// Recycle moves paths into the recycle bin in the helper.
func (f ownedFS) Recycle(ctx context.Context, paths []string, done func(orig, bin string)) error {
	var owner uintptr
	if f.owner != nil {
		owner = f.owner()
	}
	return f.Client.Recycle(ctx, paths, owner, done)
}

// Get returns the helper's file system, starting the helper if it does not
// run; release ends the lease (it may be called more than once). Get blocks
// while the UAC prompt is shown. Besides elevate.FS the file system has
// Link(ctx, lnk, target) and Recycle(ctx, paths, done).
func (m *Manager) Get(ctx context.Context) (fsys elevate.FS, release func(), err error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, nil, errClosed
	}
	if m.c != nil && isDone(m.c) {
		m.c = nil // the helper ended on its own
	}
	c := m.c
	m.mu.Unlock()
	if c == nil {
		if c, err = m.launch(ctx); err != nil {
			return nil, nil, err
		}
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			c.Close()
			return nil, nil, errClosed
		}
		m.c = c
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.leases++
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.mu.Unlock()
	var once sync.Once
	return ownedFS{c, m.owner}, func() { once.Do(m.release) }, nil
}

func (m *Manager) release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases--
	if m.leases == 0 && m.c != nil && !m.closed {
		m.timer = time.AfterFunc(m.Idle, m.expire)
	}
}

// expire ends the helper if no job leased it meanwhile.
func (m *Manager) expire() {
	m.mu.Lock()
	var c *elevate.Client
	if m.leases == 0 {
		c, m.c = m.c, nil
	}
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

// Running reports whether a helper is connected.
func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c != nil && !isDone(m.c)
}

// Close ends the helper; later calls of Get fail.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	c := m.c
	m.c = nil
	if m.timer != nil {
		m.timer.Stop()
	}
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

func isDone(c *elevate.Client) bool {
	select {
	case <-c.Done():
		return true
	default:
		return false
	}
}

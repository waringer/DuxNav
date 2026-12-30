// Package elevation starts the elevated helper process and connects to it:
// the main process creates a pipe only the user (or administrators) can
// open, starts the helper with the "runas" verb (UAC), checks that the
// client of the pipe is that process and that it knows a random token,
// and then speaks the elevate protocol with it. The helper ends with the
// connection.
package elevation

import (
	"context"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// HelperFlag is the first argument of the helper process, followed by the
// pipe name and the token.
const HelperFlag = "--elevated-helper"

// StartFlag is the first argument of the process that starts one program
// elevated (StartProgram), followed by where the program really lies and
// its platform.HandleID.
const StartFlag = "--elevated-start"

// DefaultIdle is how long the helper lives without an elevated job if the
// manager has no Idle function.
const DefaultIdle = 30 * time.Second

var (
	// ErrDeclined: the user declined the UAC prompt.
	ErrDeclined = i18n.Errorf("elevation declined")
	// ErrBlocked: a policy of Windows forbids to start this program elevated,
	// no prompt was shown. The user reads it in the lister and in jobs.
	ErrBlocked = i18n.Errorf("blocked by a policy of your organization")
	// ErrUnsupported: there is no elevation on this system.
	ErrUnsupported = i18n.Errorf("elevation is not supported")
	errClosed      = i18n.Errorf("DuxNav is closing")
)

// Manager holds the connection to one helper process. Jobs lease it while
// they run elevated, each on its own folders, and tabs while they show a
// folder opened as admin (GetRead); once nothing has leased it for Idle(),
// the connection is closed and the helper ends.
type Manager struct {
	// Idle returns how long the helper lives without a job, read at the end
	// of each lease; 0 ends it with the last lease. nil: DefaultIdle.
	Idle   func() time.Duration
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
// returns the window the UAC prompt belongs to, idle how long the helper
// lives without a job (see Manager.Idle).
func NewManager(owner func() uintptr, idle func() time.Duration) *Manager {
	return &Manager{Idle: idle, launch: func(ctx context.Context) (*elevate.Client, error) {
		return launchRunas(ctx, owner())
	}, owner: func() uintptr { return currentOwner(owner()) }}
}

// ownedFS is the helper's file system with the window that owns the
// questions of the shell when it recycles.
type ownedFS struct {
	*elevate.Lease
	owner func() uintptr
}

// Recycle moves paths into the recycle bin in the helper.
func (f ownedFS) Recycle(ctx context.Context, paths []string, done func(orig, bin string)) error {
	var owner uintptr
	if f.owner != nil {
		owner = f.owner()
	}
	return f.Lease.Recycle(ctx, paths, owner, done)
}

// Get returns the helper's file system for roots and what is below them,
// starting the helper if it does not run; release ends the lease (it may be called more than once). Get blocks
// while the UAC prompt is shown. Besides elevate.FS the file system has
// Link(ctx, lnk, target) and Recycle(ctx, paths, done).
func (m *Manager) Get(ctx context.Context, roots elevate.Roots) (fsys elevate.FS, release func(), err error) {
	l, release, err := m.lease(ctx, func(c *elevate.Client) (*elevate.Lease, error) { return c.Lease(roots) })
	if err != nil {
		return nil, nil, err
	}
	return ownedFS{l, m.owner}, release, nil
}

// GetRead is Get for showing the folders roots: the file system only lists,
// stats and watches (vfs.Watcher; see elevate.Client.LeaseRead).
func (m *Manager) GetRead(ctx context.Context, roots []string) (fsys vfs.Provider, release func(), err error) {
	l, release, err := m.lease(ctx, func(c *elevate.Client) (*elevate.Lease, error) { return c.LeaseRead(roots) })
	if err != nil {
		return nil, nil, err
	}
	return l, release, nil
}

// lease takes a lease with take, starting the helper if it does not run.
func (m *Manager) lease(ctx context.Context, take func(*elevate.Client) (*elevate.Lease, error)) (l *elevate.Lease, release func(), err error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err // given up while another prompt was open: no prompt
	}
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
	if l, err = take(c); err != nil {
		m.release()
		return nil, nil, err
	}
	var once sync.Once
	return l, func() {
		once.Do(func() {
			l.Close()
			m.release()
		})
	}, nil
}

func (m *Manager) release() {
	idle := DefaultIdle
	if m.Idle != nil {
		idle = m.Idle()
	}
	m.mu.Lock()
	m.leases--
	last := m.leases == 0 && m.c != nil && !m.closed
	if last && idle > 0 {
		m.timer = time.AfterFunc(idle, m.expire)
	}
	m.mu.Unlock()
	if last && idle <= 0 {
		m.expire()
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

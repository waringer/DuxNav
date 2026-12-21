//go:build windows

package instance

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// maxMessage limits what a client may send. The paths of a full command
// line (32767 characters) must fit: JSON takes up to 6 bytes for one (&).
const maxMessage = 256 << 10

// Server is the primary instance.
type Server struct {
	name   string
	handle func(Message)

	mu     sync.Mutex
	listen windows.Handle // pipe instance waiting for the next client
	closed atomic.Bool
	done   chan struct{}
	conns  sync.WaitGroup
}

// Start makes this process the primary instance for key and calls handle
// (on its own goroutine) for every message of a later start. If another
// instance already runs, Start sends m (with the PID of this process) to
// it and returns forwarded.
// On ErrUnreachable the caller decides whether to start anyway.
func Start(key string, m Message, handle func(Message)) (s *Server, forwarded bool, err error) {
	name := pipeName(key)
	m.PID = os.Getpid()
	deadline := time.Now().Add(Timeout)
	for {
		h, err := createPipe(name, true)
		if err == nil {
			s := &Server{name: name, handle: handle, listen: h, done: make(chan struct{})}
			go s.serve()
			return s, false, nil
		}
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return nil, false, err
		}
		// Another instance owns the name.
		if err := send(name, m, deadline); err == nil {
			return nil, true, nil
		}
		if time.Now().After(deadline) {
			return nil, false, ErrUnreachable
		}
		time.Sleep(50 * time.Millisecond) // it may be just starting or exiting
	}
}

func createPipe(name string, first bool) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX)
	if first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	return windows.CreateNamedPipe(n, flags, mode, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, nil)
}

func (s *Server) serve() {
	defer close(s.done)
	for {
		s.mu.Lock()
		h := s.listen
		s.mu.Unlock()
		err := windows.ConnectNamedPipe(h, nil)
		if s.closed.Load() {
			windows.CloseHandle(h)
			return
		}
		if err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			dlog.Errorf("instance: connect: %v", err)
			windows.DisconnectNamedPipe(h)
			continue
		}
		// Keep the name taken: the next instance listens before this
		// client is answered.
		next, err := createPipe(s.name, false)
		if err != nil {
			dlog.Errorf("instance: %v", err)
			windows.CloseHandle(h)
			return
		}
		s.mu.Lock()
		s.listen = next
		s.mu.Unlock()
		s.conns.Add(1)
		go s.answer(h)
	}
}

// answer reads one message from a connected client and acknowledges it.
func (s *Server) answer(h windows.Handle) {
	defer s.conns.Done()
	f := os.NewFile(uintptr(h), s.name)
	defer f.Close()
	line, err := bufio.NewReader(io.LimitReader(f, maxMessage)).ReadBytes('\n')
	if err != nil || s.closed.Load() {
		return // also the wake-up connection of Close
	}
	var m Message
	if err := json.Unmarshal(line, &m); err != nil {
		dlog.Errorf("instance: bad message: %v", err)
		return
	}
	s.handle(m)
	f.Write([]byte("ok\n"))
}

// Close stops listening. Later starts become primary instances again.
func (s *Server) Close() {
	if s.closed.Swap(true) {
		return
	}
	// ConnectNamedPipe blocks; a connection of our own wakes it up.
	if f, err := os.OpenFile(s.name, os.O_RDWR, 0); err == nil {
		f.Close()
	}
	<-s.done
	s.conns.Wait()
}

// send delivers m to the instance listening on name and waits for its
// acknowledgement.
func send(name string, m Message, deadline time.Time) error {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	// The primary instance may bring its window to the front only with
	// our permission: we are the process the user just started.
	var pid uint32
	if windows.GetNamedPipeServerProcessId(windows.Handle(f.Fd()), &pid) == nil {
		procAllowSetForegroundWindow.Call(uintptr(pid))
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	reply := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(f).ReadString('\n')
		if err == nil && line != "ok\n" {
			err = errors.New("unexpected reply")
		}
		reply <- err
	}()
	select {
	case err := <-reply:
		return err
	case <-time.After(time.Until(deadline)):
		return ErrUnreachable
	}
}

// Alert shows text in a message box (there is no console).
func Alert(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("DuxNav")
	windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONWARNING)
}

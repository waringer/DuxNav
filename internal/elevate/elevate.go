// Package elevate carries file system calls to another process over a
// connection: the client side stands in for the file system of the job
// queue, the server side (Serve) runs in the elevated helper process. The
// package knows nothing about how the connection is made; see
// platform/elevation for the helper process and its pipe.
package elevate

import (
	"context"
	"encoding/gob"
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// FS is what both sides carry: the provider and writer of the job queue.
type FS interface {
	vfs.Provider
	vfs.Writer
}

// Linker is implemented by a file system that can also create shortcuts;
// the helper's does, the Client passes the call on. It must return soon
// after ctx ends: the helper waits for it before it exits.
type Linker interface {
	Link(ctx context.Context, lnk, target string) error
}

// Recycler is implemented by a file system that can also move entries into
// the recycle bin; the helper's does. owner is the window that owns the
// questions of the shell; done reports each of paths once it is gone, with
// the path it got in the recycle bin ("" if it was deleted permanently).
type Recycler interface {
	Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error
}

// ACLInheriter is implemented by a file system that can make an entry take
// the inherited rights of its folder again (after a restore from the
// recycle bin); local.FS does.
type ACLInheriter interface {
	InheritACL(path string) error
}

// ACLCreator is implemented by a file system that can create the empty file
// path with the access rights of the file model, so that a copy that
// replaces model keeps them; local.FS does. It creates nothing and returns
// false if model has no rights of its own.
type ACLCreator interface {
	CreateWithACL(path, model string) (bool, error)
}

// SameFiler is implemented by a file system that can tell whether replacing
// dst with src would lose dst: both are one file, or src is a link (link)
// that leads to dst; an error means that it cannot tell. local.FS does.
type SameFiler interface {
	SameFile(src, dst string, link bool) (bool, error)
}

// ErrGone is returned by calls after the connection to the helper ended.
var ErrGone = errors.New("the elevated helper has ended")

// ErrDevicePath, ErrOutsideJob and ErrNotLeased are the refusals of the
// helper: a path of a form no job uses (device and volume paths, relative
// paths, ".." elements), a path outside the folders of the job that leased
// the helper, a call without a valid lease.
var (
	ErrDevicePath = errors.New("path form not allowed in the elevated helper")
	ErrOutsideJob = errors.New("path is not part of the job")
	ErrNotLeased  = errors.New("no lease of the elevated helper")
)

// ErrDeclined is returned by Recycle when the user answered a question of
// the shell with no (delete permanently?); a Recycler returns it, or an
// error that matches it, for that.
var ErrDeclined = errors.New("declined")

// ErrNoBin is returned by Recycle when a path cannot go to the recycle bin
// and would be deleted permanently; a Recycler returns it, or an error that
// matches it, for that.
var ErrNoBin = errors.New("cannot go to the recycle bin")

type opCode uint8

const (
	opCancel opCode = iota + 1 // stop the call ID
	opStat
	opList
	opRemove
	opAck // the progress of the call ID was handled (CopyFile)
	opMkdir
	opRename
	opRenameReplace
	opCopyDirLink
	opCopyMeta
	opCreate
	opCopyFile
	opLink
	opRecycle
	opInheritACL
	opHardLink
	opSymlink
	opJunction
	opFlush
	opCreateWithACL // Path: the new file, Path2: the model
	opLease         // Paths: the folders of a job; the answer carries the lease
	opUnlease       // ends the lease
	opSameFile      // Path: the source, Path2: the target; only yes or no comes back
)

type request struct {
	ID          uint64
	Lease       uint64 // the lease the call runs under
	Op          opCode
	Path, Path2 string
	Data        []byte   // Create
	Flag        bool     // CopyFile: overwrite; Symlink: folder link; SameFile: Path is a link
	Paths       []string // Recycle
	Owner       uint64   // Recycle: the owner window
}

// response answers a request. A List sends its batches, a CopyFile its
// progress, a Recycle each entry gone as responses with Final unset before
// the final one.
type response struct {
	ID          uint64
	Final       bool
	Entry       vfs.Entry
	Entries     []vfs.Entry
	Done, Total int64  // progress of a CopyFile
	Orig, Bin   string // an entry gone in a Recycle
	Lease       uint64 // opLease: the new lease
	Made        bool   // CreateWithACL: the file was created
	Same        bool   // SameFile
	Err         *wireError
}

// progressEvery is the least time between two progress reports of a
// CopyFile. After each report the copy waits for the acknowledgement: the
// client's progress function blocks to pause the copy, and the copy in the
// helper has to stop with it.
var progressEvery = 100 * time.Millisecond

type errKind uint8

const (
	kindOther errKind = iota
	kindCanceled
	kindCrossVolume
	kindPermission
	kindNotExist
	kindExist
	kindUnsupported
	kindDeclined
	kindDevicePath
	kindOutsideJob
	kindNotLeased
	kindNoBin
)

// wireError is an error on the wire. The job queue tells errors apart
// with errors.Is, so the identities are carried along, not only the text.
type wireError struct {
	Kind  errKind
	Errno uint32 // the system error, 0 if none
	Op    string // of a PathError or LinkError
	Path  string
	Path2 string // the new path of a LinkError
	Msg   string
}

func toWire(err error) *wireError {
	if err == nil {
		return nil
	}
	w := &wireError{Msg: err.Error()}
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		w.Op, w.Path = pe.Op, pe.Path
	case errors.As(err, &le):
		w.Op, w.Path, w.Path2 = le.Op, le.Old, le.New
	}
	var en syscall.Errno
	if errors.As(err, &en) {
		w.Errno = uint32(en)
	}
	switch {
	case errors.Is(err, context.Canceled):
		w.Kind = kindCanceled
	case errors.Is(err, ErrDeclined):
		w.Kind = kindDeclined
	case errors.Is(err, ErrNoBin):
		w.Kind = kindNoBin
	case errors.Is(err, ErrDevicePath):
		w.Kind = kindDevicePath
	case errors.Is(err, ErrOutsideJob):
		w.Kind = kindOutsideJob
	case errors.Is(err, ErrNotLeased):
		w.Kind = kindNotLeased
	case errors.Is(err, vfs.ErrCrossVolume):
		w.Kind = kindCrossVolume
	case errors.Is(err, fs.ErrPermission):
		w.Kind = kindPermission
	case errors.Is(err, fs.ErrNotExist):
		w.Kind = kindNotExist
	case errors.Is(err, fs.ErrExist):
		w.Kind = kindExist
	case errors.Is(err, errors.ErrUnsupported):
		w.Kind = kindUnsupported
	}
	return w
}

// sentinelError is an error with a message of its own that matches a
// sentinel.
type sentinelError struct {
	msg string
	is  error
}

func (e *sentinelError) Error() string { return e.msg }
func (e *sentinelError) Unwrap() error { return e.is }

func (w *wireError) err() error {
	if w == nil {
		return nil
	}
	switch w.Kind {
	case kindCanceled:
		return context.Canceled
	case kindDeclined:
		return ErrDeclined
	case kindNoBin:
		return ErrNoBin
	case kindCrossVolume:
		return &sentinelError{w.Msg, vfs.ErrCrossVolume}
	case kindDevicePath:
		return &sentinelError{w.Msg, ErrDevicePath}
	case kindOutsideJob:
		return &sentinelError{w.Msg, ErrOutsideJob}
	case kindNotLeased:
		return &sentinelError{w.Msg, ErrNotLeased}
	}
	var inner error
	switch {
	case w.Errno != 0:
		inner = syscall.Errno(w.Errno)
	case w.Kind == kindPermission:
		inner = fs.ErrPermission
	case w.Kind == kindNotExist:
		inner = fs.ErrNotExist
	case w.Kind == kindExist:
		inner = fs.ErrExist
	case w.Kind == kindUnsupported:
		inner = errors.ErrUnsupported
	}
	switch {
	case inner == nil:
		return errors.New(w.Msg)
	case w.Op != "" && w.Path2 != "":
		return &os.LinkError{Op: w.Op, Old: w.Path, New: w.Path2, Err: inner}
	case w.Op != "":
		return &fs.PathError{Op: w.Op, Path: w.Path, Err: inner}
	case w.Errno == 0:
		return &sentinelError{w.Msg, inner}
	}
	return inner
}

// Client is the connection to the other side. Its file system is reached
// through a Lease, which binds the calls to the folders of one job.
type Client struct {
	conn io.Closer
	wmu  sync.Mutex
	enc  *gob.Encoder

	mu    sync.Mutex
	calls map[uint64]chan response
	next  uint64
	done  chan struct{} // closed when the connection ended
}

// NewClient starts reading the answers from conn.
func NewClient(conn io.ReadWriteCloser) *Client {
	c := &Client{conn: conn, enc: gob.NewEncoder(conn), calls: map[uint64]chan response{}, done: make(chan struct{})}
	go c.read(gob.NewDecoder(conn))
	return c
}

func (c *Client) read(dec *gob.Decoder) {
	defer close(c.done)
	for {
		var r response
		if err := dec.Decode(&r); err != nil {
			c.conn.Close()
			return
		}
		c.mu.Lock()
		ch := c.calls[r.ID]
		c.mu.Unlock()
		if ch != nil {
			ch <- r // the caller reads until Final
		}
	}
}

// Close ends the connection; the helper ends with it.
func (c *Client) Close() error {
	err := c.conn.Close()
	<-c.done
	return err
}

// Done is closed when the connection has ended.
func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) send(r request) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.enc.Encode(r); err != nil {
		return ErrGone
	}
	return nil
}

// call sends r and waits for its answer; part receives the batches of a
// List. Cancelling ctx asks the other side to stop.
func (c *Client) call(ctx context.Context, r request, part func(response)) (response, error) {
	ch := make(chan response, 16)
	c.mu.Lock()
	c.next++
	r.ID = c.next
	c.calls[r.ID] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.calls, r.ID)
		c.mu.Unlock()
	}()
	if err := c.send(r); err != nil {
		return response{}, err
	}
	stop := ctx.Done()
	for {
		select {
		case a := <-ch:
			if !a.Final {
				if part != nil {
					part(a)
				}
				continue
			}
			return a, a.Err.err()
		case <-stop:
			stop = nil // once; the answer follows
			if err := c.send(request{ID: r.ID, Op: opCancel}); err != nil {
				return response{}, err
			}
		case <-c.done:
			select { // an answer that came just before the end
			case a := <-ch:
				if a.Final {
					return a, a.Err.err()
				}
			default:
			}
			return response{}, ErrGone
		}
	}
}

// Lease is the file system of the other side for one job: the helper
// accepts only paths in the folders given to Client.Lease. Calls may run
// in parallel.
type Lease struct {
	c  *Client
	id uint64
}

var _ FS = (*Lease)(nil)

// Lease asks the other side for a lease on roots (absolute paths): calls
// through it may touch these paths and what lies below them.
func (c *Client) Lease(roots []string) (*Lease, error) {
	a, err := c.call(context.Background(), request{Op: opLease, Paths: roots}, nil)
	if err != nil {
		return nil, err
	}
	return &Lease{c: c, id: a.Lease}, nil
}

// Close ends the lease; the connection stays.
func (l *Lease) Close() error {
	_, err := l.c.call(context.Background(), request{Op: opUnlease, Lease: l.id}, nil)
	return err
}

// Done is closed when the connection has ended.
func (l *Lease) Done() <-chan struct{} { return l.c.done }

// call is Client.call under the lease.
func (l *Lease) call(ctx context.Context, r request, part func(response)) (response, error) {
	r.Lease = l.id
	return l.c.call(ctx, r, part)
}

func (l *Lease) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	_, err := l.call(ctx, request{Op: opList, Path: dir}, func(a response) { out(a.Entries) })
	return err
}

func (l *Lease) Stat(dir, name string) (vfs.Entry, error) {
	a, err := l.call(context.Background(), request{Op: opStat, Path: dir, Path2: name}, nil)
	return a.Entry, err
}

func (l *Lease) Remove(path string) error {
	_, err := l.call(context.Background(), request{Op: opRemove, Path: path}, nil)
	return err
}

func (l *Lease) Mkdir(path string) error { return l.simple(request{Op: opMkdir, Path: path}) }
func (l *Lease) Rename(from, to string) error {
	return l.simple(request{Op: opRename, Path: from, Path2: to})
}
func (l *Lease) RenameReplace(from, to string) error {
	return l.simple(request{Op: opRenameReplace, Path: from, Path2: to})
}
func (l *Lease) Flush(path string) error { return l.simple(request{Op: opFlush, Path: path}) }
func (l *Lease) CopyDirLink(src, dst string) error {
	return l.simple(request{Op: opCopyDirLink, Path: src, Path2: dst})
}
func (l *Lease) CopyMeta(src, dst string) error {
	return l.simple(request{Op: opCopyMeta, Path: src, Path2: dst})
}
func (l *Lease) Create(path string, data []byte) error {
	return l.simple(request{Op: opCreate, Path: path, Data: data})
}
func (l *Lease) HardLink(src, dst string) error {
	return l.simple(request{Op: opHardLink, Path: src, Path2: dst})
}
func (l *Lease) Symlink(target, dst string, dir bool) error {
	return l.simple(request{Op: opSymlink, Path: target, Path2: dst, Flag: dir})
}
func (l *Lease) Junction(target, dst string) error {
	return l.simple(request{Op: opJunction, Path: target, Path2: dst})
}

// Link creates the shortcut lnk to target in the helper; ErrUnsupported if
// the helper's file system cannot.
func (l *Lease) Link(ctx context.Context, lnk, target string) error {
	_, err := l.call(ctx, request{Op: opLink, Path: lnk, Path2: target}, nil)
	return err
}

// Recycle moves paths into the recycle bin in the helper; ErrUnsupported
// if the helper's file system cannot. done runs here.
func (l *Lease) Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	_, err := l.call(ctx, request{Op: opRecycle, Paths: paths, Owner: uint64(owner)}, func(a response) {
		if done != nil {
			done(a.Orig, a.Bin)
		}
	})
	return err
}

// InheritACL makes path take the inherited rights of its folder again in
// the helper; ErrUnsupported if the helper's file system cannot.
func (l *Lease) InheritACL(path string) error {
	return l.simple(request{Op: opInheritACL, Path: path})
}

// CreateWithACL creates the empty file path with the rights of model in the
// helper; false if model has none of its own or the helper's file system
// knows none.
func (l *Lease) CreateWithACL(path, model string) (bool, error) {
	a, err := l.call(context.Background(), request{Op: opCreateWithACL, Path: path, Path2: model}, nil)
	return a.Made, err
}

// SameFile asks the helper whether replacing dst with src would lose dst
// (see SameFiler); ErrUnsupported if its file system cannot tell.
func (l *Lease) SameFile(src, dst string, link bool) (bool, error) {
	a, err := l.call(context.Background(), request{Op: opSameFile, Path: src, Path2: dst, Flag: link}, nil)
	return a.Same, err
}

// simple is a call without a context or parts.
func (l *Lease) simple(r request) error {
	_, err := l.call(context.Background(), r, nil)
	return err
}

// CopyFile copies in the helper (the data does not pass the connection).
// progress runs here; while it blocks, the copy in the helper waits.
func (l *Lease) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	_, err := l.call(ctx, request{Op: opCopyFile, Path: src, Path2: dst, Flag: overwrite}, func(a response) {
		if progress != nil {
			progress(a.Done, a.Total)
		}
		if ctx.Err() != nil {
			return // the cancel follows; no step more after it
		}
		l.c.send(request{ID: a.ID, Op: opAck}) // a broken connection ends the call
	})
	return err
}

// serverCall is a call running in Serve.
type serverCall struct {
	cancel context.CancelFunc
	ack    chan struct{} // the client handled the last progress report
}

// Serve answers the requests from conn with fsys until conn ends; each call
// runs on its own goroutine. Calls still running are cancelled at the end.
func Serve(conn io.ReadWriteCloser, fsys FS) error { return serve(conn, fsys, platform.FinalPath) }

func serve(conn io.ReadWriteCloser, fsys FS, final resolver) error {
	dec, enc := gob.NewDecoder(conn), gob.NewEncoder(conn)
	var wmu sync.Mutex
	reply := func(r response) {
		wmu.Lock()
		defer wmu.Unlock()
		enc.Encode(r) // a broken connection ends the decode loop
	}
	var mu sync.Mutex
	calls := map[uint64]*serverCall{}
	leases := map[uint64]*folders{}
	var nextLease uint64
	var wg sync.WaitGroup
	defer func() {
		mu.Lock()
		for _, c := range calls {
			c.cancel()
		}
		mu.Unlock()
		wg.Wait()
	}()
	for {
		var r request
		if err := dec.Decode(&r); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
				return nil
			}
			return err
		}
		if r.Op == opCancel || r.Op == opAck {
			mu.Lock()
			if c := calls[r.ID]; c != nil {
				if r.Op == opCancel {
					c.cancel()
				} else {
					select {
					case c.ack <- struct{}{}:
					default:
					}
				}
			}
			mu.Unlock()
			continue
		}
		if r.Op == opUnlease {
			mu.Lock()
			delete(leases, r.Lease)
			mu.Unlock()
			reply(response{ID: r.ID, Final: true})
			continue
		}
		if r.Op == opLease {
			wg.Add(1)
			go func() { // resolving may take long (a dead share); the other calls go on
				defer wg.Done()
				a := response{ID: r.ID, Final: true}
				if err := validRoots(r.Paths); err != nil {
					a.Err = toWire(err)
				} else {
					dirs := newFolders(r.Paths, final)
					mu.Lock()
					nextLease++
					leases[nextLease] = dirs
					a.Lease = nextLease
					mu.Unlock()
				}
				reply(a)
			}()
			continue
		}
		mu.Lock()
		dirs := leases[r.Lease]
		mu.Unlock()
		ctx, cancel := context.WithCancel(context.Background())
		sc := &serverCall{cancel: cancel, ack: make(chan struct{}, 1)}
		mu.Lock()
		calls[r.ID] = sc
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			var a response
			if err := checkRequest(r, dirs, final); err != nil {
				a.Err = toWire(err)
			} else {
				a = handle(ctx, fsys, r, sc.ack, reply)
			}
			a.ID, a.Final = r.ID, true
			mu.Lock()
			delete(calls, r.ID)
			mu.Unlock()
			cancel()
			reply(a)
		}()
	}
}

func handle(ctx context.Context, fsys FS, r request, ack <-chan struct{}, reply func(response)) (a response) {
	defer func() {
		if p := recover(); p != nil {
			a = response{Err: &wireError{Msg: "internal error in the elevated helper"}}
		}
	}()
	var err error
	switch r.Op {
	case opStat:
		a.Entry, err = fsys.Stat(r.Path, r.Path2)
	case opList:
		err = fsys.List(ctx, r.Path, func(b []vfs.Entry) {
			reply(response{ID: r.ID, Entries: b}) // encoded before List reuses b
		})
	case opRemove:
		err = fsys.Remove(r.Path)
	case opMkdir:
		err = fsys.Mkdir(r.Path)
	case opRename:
		err = fsys.Rename(r.Path, r.Path2)
	case opRenameReplace:
		err = fsys.RenameReplace(r.Path, r.Path2)
	case opFlush:
		err = fsys.Flush(r.Path)
	case opCopyDirLink:
		err = fsys.CopyDirLink(r.Path, r.Path2)
	case opCopyMeta:
		err = fsys.CopyMeta(r.Path, r.Path2)
	case opCreate:
		err = fsys.Create(r.Path, r.Data)
	case opHardLink:
		err = fsys.HardLink(r.Path, r.Path2)
	case opSymlink:
		err = fsys.Symlink(r.Path, r.Path2, r.Flag)
	case opJunction:
		err = fsys.Junction(r.Path, r.Path2)
	case opLink:
		if l, ok := fsys.(Linker); ok {
			err = l.Link(ctx, r.Path, r.Path2)
		} else {
			err = &fs.PathError{Op: "link", Path: r.Path, Err: errors.ErrUnsupported}
		}
	case opRecycle:
		if rc, ok := fsys.(Recycler); ok {
			err = rc.Recycle(ctx, r.Paths, uintptr(r.Owner), func(orig, bin string) {
				reply(response{ID: r.ID, Orig: orig, Bin: bin})
			})
		} else {
			err = errors.ErrUnsupported
		}
	case opInheritACL:
		if ai, ok := fsys.(ACLInheriter); ok {
			err = ai.InheritACL(r.Path)
		} else {
			err = &fs.PathError{Op: "inheritacl", Path: r.Path, Err: errors.ErrUnsupported}
		}
	case opCreateWithACL:
		if ac, ok := fsys.(ACLCreator); ok {
			a.Made, err = ac.CreateWithACL(r.Path, r.Path2)
		}
	case opSameFile:
		if sf, ok := fsys.(SameFiler); ok {
			a.Same, err = sf.SameFile(r.Path, r.Path2, r.Flag)
		} else {
			err = errors.ErrUnsupported
		}
	case opCopyFile:
		var last time.Time
		err = fsys.CopyFile(ctx, r.Path, r.Path2, r.Flag, func(done, total int64) {
			if time.Since(last) < progressEvery {
				return
			}
			reply(response{ID: r.ID, Done: done, Total: total})
			select { // the client pauses the copy by not answering
			case <-ack:
			case <-ctx.Done():
			}
			last = time.Now()
		})
	default:
		err = errors.ErrUnsupported
	}
	a.Err = toWire(err)
	return a
}

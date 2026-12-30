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
	"path/filepath"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// FS is what both sides carry: the provider and writer of the job queue.
type FS interface {
	vfs.Provider
	vfs.Writer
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

// IntoChecker tells whether the folder that target lies in is the folder src
// or lies below it, by name or because a junction or link leads there. target
// and folders above it need not exist yet. The Lease implements it.
type IntoChecker interface {
	Into(target, src string) (bool, error)
}

// ExactRemover is implemented by a file system that can delete an entry only if
// it lies at exactly this place, not behind a link; local.FS does. See
// platform.RemoveExact. The helper deletes in no other way.
type ExactRemover interface {
	RemoveExact(path string) error
}

// RightsSetter is implemented by a file system that can change the access
// rights of the account sid (a SID) to a folder; local.FS does. See
// platform.GrantRead, platform.UserRights and platform.SetUserRights.
type RightsSetter interface {
	GrantRead(f platform.Folder, sid string) (before, after string, err error)
	UserRights(f platform.Folder, sid string) (string, error)
	SetUserRights(f platform.Folder, sid, rights string) error
}

// BackupReader is implemented by a file system that can read folders and files
// even administrators have no rights for (those of the system): f runs with the
// privilege to do so, on this goroutine. Only calls under a lease for reading
// (Client.LeaseRead) run in it; the helper's file system has it.
type BackupReader interface {
	WithBackup(f func())
}

// ListChecker is implemented by a file system that can list a folder only if
// the opened one is right: check gets where it really lies, whatever dir leads
// to by now, and with an error of check nothing is listed. local.FS does.
type ListChecker interface {
	ListChecked(ctx context.Context, dir string, check func(real string) error, out func([]vfs.Entry)) error
}

// WatchOpener is implemented by a file system that can watch a folder it
// opens on this goroutine, so also with the rights of BackupReader; run
// reports the changes without them (see local.FS.OpenWatch). It must be
// called once. check is that of ListChecker.
type WatchOpener interface {
	OpenWatch(dir string, check func(real string) error) (run func(ctx context.Context, out func(vfs.Changes)) error, err error)
}

// ReadOpener is implemented by a file system that can open files for reading,
// so also with the rights of BackupReader; local.FS does. real is where the
// opened file really lies, whatever path leads to by now.
type ReadOpener interface {
	OpenRead(path string) (f ReadFile, real string, err error)
}

// ZoneOpener is ReadOpener for the mark of a downloaded file (its stream
// Zone.Identifier); real is where the file lies, id its platform.HandleID. Both
// are set also if only the mark cannot be opened; without one the error is
// fs.ErrNotExist.
type ZoneOpener interface {
	OpenZone(path string) (f ReadFile, real, id string, err error)
}

// ReadFile is a file opened by a ReadOpener.
type ReadFile = vfs.ReadFile

// maxRead is the most bytes the helper reads for one opRead.
const maxRead = 1 << 20

// ErrGone is returned by calls after the connection to the helper ended.
var ErrGone = i18n.Errorf("the elevated helper has ended")

// ErrDevicePath, ErrOutsideJob, ErrNotLeased, ErrReadOnly and ErrForeignLink
// are the refusals of the helper: a path of a form no job uses (device and
// volume paths, relative paths, ".." elements), a path outside the folders of
// the job that leased the helper, a call without a valid lease, a call other
// than List, Stat, Watch, ReadRange and ReadZone under a lease for reading, a
// path through a link that any program may have put there
// (platform.BlockForeignJunctions).
var (
	ErrDevicePath  = i18n.Errorf("path form not allowed in the elevated helper")
	ErrOutsideJob  = i18n.Errorf("path is not part of the job")
	ErrNotLeased   = i18n.Errorf("no lease of the elevated helper")
	ErrReadOnly    = i18n.Errorf("the lease of the elevated helper is for reading only")
	ErrForeignLink = i18n.Errorf("the path leads through a link created without administrator rights")
)

// ErrDeclined is returned by Recycle when the user answered a question of
// the shell with no (delete permanently?); a Recycler returns it, or an
// error that matches it, for that.
var ErrDeclined = i18n.Errorf("declined")

// ErrNoBin is returned by Recycle when a path cannot go to the recycle bin
// and would be deleted permanently; a Recycler returns it, or an error that
// matches it, for that.
var ErrNoBin = i18n.Errorf("cannot go to the recycle bin")

type opCode uint8

const (
	opCancel opCode = iota + 1 // stop the call ID
	opStat
	opList
	opRemove
	opAck // the progress or changes of the call ID were handled (CopyFile, Watch)
	opMkdir
	opRename
	opRenameReplace
	opCopyDirLink
	opCopyMeta
	opCreate
	opCopyFile
	opRecycle
	opInheritACL
	opHardLink
	opSymlink
	opJunction
	opFlush
	opCreateWithACL // Path: the new file, Path2: the model
	opLease         // Paths: the folders of a job, Flag: for reading only; the answer carries the lease
	opUnlease       // ends the lease and its watches
	opSameFile      // Path: the source, Path2: the target; only yes or no comes back
	opWatch         // reports changes in Path until cancelled; only under a lease for reading
	opGrantRead     // Path2: the SID; the answer carries the own entries before and after
	opSetRights     // Path2: the SID, Data: its own entries from now on
	opRights        // Path2: the SID; the answer carries its own entries in Before
	opInto          // Path: the source, Path2: the target; only yes or no comes back
	opRead          // Off, N: the part of the file Path or, with Flag, of its mark as downloaded; only under a lease for reading
)

type request struct {
	ID          uint64
	Lease       uint64 // the lease the call runs under
	Op          opCode
	Path, Path2 string
	Data        []byte   // Create, SetRights
	Flag        bool     // CopyFile: overwrite; Symlink: folder link; SameFile: Path is a link; opLease: read only; opRead: the mark as downloaded
	Paths       []string // Recycle
	Owner       uint64   // Recycle: the owner window
	Off         int64    // Read
	N           int      // Read
	FolderID    string   // GrantRead, UserRights, SetRights: platform.Folder.ID of Path
}

// folder is the folder of a call for access rights.
func (r *request) folder() platform.Folder {
	return platform.Folder{Path: r.Path, ID: r.FolderID}
}

// response answers a request. A List sends its batches, a CopyFile its
// progress, a Recycle each entry gone, a Watch the changes as responses with
// Final unset before the final one.
type response struct {
	ID          uint64
	Final       bool
	Entry       vfs.Entry
	Entries     []vfs.Entry
	Done, Total int64  // progress of a CopyFile
	Orig, Bin   string // an entry gone in a Recycle
	Lease       uint64 // opLease: the new lease
	Made        bool   // CreateWithACL: the file was created
	Same        bool   // SameFile; Into: yes
	Changes     vfs.Changes
	Before      string // GrantRead, UserRights
	After       string
	Range       vfs.FileRange // Read
	Log         string        // a message for the log, of no call (ID 0); see Log
	Err         *wireError
}

// progressEvery is the least time between two progress reports of a
// CopyFile. After each report the copy waits for the acknowledgement: the
// client's progress function blocks to pause the copy, and the copy in the
// helper has to stop with it.
var progressEvery = 100 * time.Millisecond

// Client is the connection to the other side. Its file system is reached
// through a Lease, which binds the calls to the folders of one job.
type Client struct {
	conn  io.Closer
	wmu   sync.Mutex
	enc   *gob.Encoder
	final resolver // a field for tests

	mu    sync.Mutex
	calls map[uint64]chan response
	next  uint64
	done  chan struct{} // closed when the connection ended
}

// NewClient starts reading the answers from conn.
func NewClient(conn io.ReadWriteCloser) *Client {
	c := &Client{conn: conn, enc: gob.NewEncoder(conn), final: finalOrDenied, calls: map[uint64]chan response{}, done: make(chan struct{})}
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
		if r.Log != "" {
			logMessage(r.Log)
			continue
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
	at places // where the folders lie
}

var (
	_ FS              = (*Lease)(nil)
	_ vfs.Watcher     = (*Lease)(nil)
	_ vfs.RangeReader = (*Lease)(nil)
	_ IntoChecker     = (*Lease)(nil)
	_ ExactRemover    = (*Lease)(nil)
)

// Lease asks the other side for a lease on roots: calls through it may touch
// these paths and what lies below them, where they lay when roots were fixed.
func (c *Client) Lease(roots Roots) (*Lease, error) { return c.lease(roots, false) }

// LeaseRead is Lease for showing folders: only List, Stat, Watch and ReadRange
// work, others fail with ErrReadOnly. They read what BackupReader can.
func (c *Client) LeaseRead(roots []string) (*Lease, error) {
	return c.lease(Roots{roots, locate(roots, c.final)}, true)
}

func (c *Client) lease(roots Roots, readOnly bool) (*Lease, error) {
	a, err := c.call(context.Background(), request{Op: opLease, Paths: roots.at.roots(roots.names), Flag: readOnly}, nil)
	if err != nil {
		return nil, err
	}
	return &Lease{c: c, id: a.Lease, at: roots.at}, nil
}

// Close ends the lease; the connection stays.
func (l *Lease) Close() error {
	_, err := l.c.call(context.Background(), request{Op: opUnlease, Lease: l.id}, nil)
	return err
}

// Done is closed when the connection has ended.
func (l *Lease) Done() <-chan struct{} { return l.c.done }

// call is Client.call under the lease, with the paths where they really lie;
// the answers have them as the caller named them.
func (l *Lease) call(ctx context.Context, r request, part func(response)) (response, error) {
	r.Lease = l.id
	paths := l.at.resolve(&r)
	a, err := l.c.call(ctx, r, func(a response) {
		if part != nil {
			a.Orig = paths.named(a.Orig)
			part(a)
		}
	})
	return a, paths.err(err)
}

func (l *Lease) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	_, err := l.call(ctx, request{Op: opList, Path: dir}, func(a response) { out(a.Entries) })
	return err
}

func (l *Lease) Stat(dir, name string) (vfs.Entry, error) {
	a, err := l.call(context.Background(), request{Op: opStat, Path: dir, Path2: name}, nil)
	return a.Entry, err
}

// Watch reports the changes in dir (vfs.Watcher), only under a lease for
// reading; ErrUnsupported if the helper's file system cannot. out runs here
// and may call the lease: the helper reports the next changes only after it
// returned, so they cannot pile up and block the answers to other calls.
func (l *Lease) Watch(ctx context.Context, dir string, out func(vfs.Changes)) error {
	_, err := l.call(ctx, request{Op: opWatch, Path: dir}, func(a response) {
		if ctx.Err() != nil {
			return // the cancel follows
		}
		out(a.Changes)
		l.c.send(request{ID: a.ID, Op: opAck}) // a broken connection ends the call
	})
	return err
}

// ReadRange returns a part of the file path (vfs.RangeReader), only under a
// lease for reading; ErrUnsupported if the helper's file system cannot. The
// helper opens the file for each call and reads maxRead bytes at most.
func (l *Lease) ReadRange(path string, off int64, n int) (vfs.FileRange, error) {
	a, err := l.call(context.Background(), request{Op: opRead, Path: path, Off: off, N: n}, nil)
	return a.Range, err
}

// ReadZone returns the mark of the file path as downloaded (vfs.ZoneReader),
// under the conditions of ReadRange.
func (l *Lease) ReadZone(path string) (vfs.FileRange, error) {
	a, err := l.call(context.Background(), request{Op: opRead, Path: path, N: maxRead, Flag: true}, nil)
	return a.Range, err
}

func (l *Lease) Remove(path string) error {
	_, err := l.call(context.Background(), request{Op: opRemove, Path: path}, nil)
	return err
}

// RemoveExact is Remove for a path from Places: it is not resolved again, so
// what became a link before the roots were fixed leads nowhere.
func (l *Lease) RemoveExact(path string) error {
	_, err := l.call(context.Background(), request{Op: opRemove, Path: path, Flag: true}, nil)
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

// linkData is platform.LinkData; tests replace it.
var linkData = platform.LinkData

// Link creates the shortcut lnk to target; it fails if lnk exists. The shell
// makes its contents here, without administrator rights and by paths; the
// helper only writes the file.
func (l *Lease) Link(ctx context.Context, lnk, target string) error {
	data, err := linkData(ctx, lnk, target)
	if err != nil {
		return err
	}
	_, err = l.call(ctx, request{Op: opCreate, Path: lnk, Data: data}, nil)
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

// Into asks the helper whether the folder of target is src or lies in it (see
// IntoChecker).
func (l *Lease) Into(target, src string) (bool, error) {
	a, err := l.call(context.Background(), request{Op: opInto, Path: src, Path2: target}, nil)
	return a.Same, err
}

// GrantRead gives the account sid the right to read the folder f in the
// helper (platform.GrantRead); ErrUnsupported if its file system cannot. Unlike
// in other calls the path is taken as it is here and in the next two: it must
// be where the folder really lies.
func (l *Lease) GrantRead(f platform.Folder, sid string) (before, after string, err error) {
	a, err := l.call(context.Background(), request{Op: opGrantRead, Path: f.Path, FolderID: f.ID, Path2: sid}, nil)
	return a.Before, a.After, err
}

// UserRights returns the own entries of the account sid of f as the helper
// reads them (platform.UserRights); ErrUnsupported if its file system cannot.
func (l *Lease) UserRights(f platform.Folder, sid string) (string, error) {
	a, err := l.call(context.Background(), request{Op: opRights, Path: f.Path, FolderID: f.ID, Path2: sid}, nil)
	return a.Before, err
}

// SetUserRights makes rights the own entries of the account sid of f in the
// helper (platform.SetUserRights); ErrUnsupported if its file system cannot.
func (l *Lease) SetUserRights(f platform.Folder, sid, rights string) error {
	return l.simple(request{Op: opSetRights, Path: f.Path, FolderID: f.ID, Path2: sid, Data: []byte(rights)})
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
	ack    chan struct{} // the client handled the last progress report or changes
	watch  uint64        // of a Watch: its lease, with which it ends; else 0
}

// Serve answers the requests from conn with fsys until conn ends; each call
// runs on its own goroutine. Calls still running are cancelled at the end.
// Access rights are read and changed only for account (a SID), for "" not at
// all.
func Serve(conn io.ReadWriteCloser, fsys FS, account string) error {
	return ServeLog(conn, fsys, account, nil)
}

// ServeLog is Serve that also sends the messages of lines, if not nil, to the
// log of the client.
func ServeLog(conn io.ReadWriteCloser, fsys FS, account string, lines *Log) error {
	return serve(conn, fsys, account, platform.FinalPath, lines)
}

func serve(conn io.ReadWriteCloser, fsys FS, account string, final resolver, lines *Log) error {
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
	// reading runs f, for a lease for reading with the rights to do so.
	reading := func(readOnly bool, f func()) {
		if b, ok := fsys.(BackupReader); ok && readOnly {
			b.WithBackup(f)
			return
		}
		f()
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	if lines != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines.run(reply, stop)
		}()
	}
	defer func() {
		close(stop)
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
			if leases[r.Lease] != nil {
				delete(leases, r.Lease)
				for _, c := range calls {
					if c.watch == r.Lease {
						c.cancel()
					}
				}
			}
			mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				if lines != nil {
					lines.flush(reply) // the client may close right after the answer
				}
				reply(response{ID: r.ID, Final: true})
			}()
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
					var dirs *folders
					reading(r.Flag, func() { dirs = newFolders(r.Paths, final) })
					dirs.readOnly = r.Flag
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
		if r.Op == opWatch {
			sc.watch = r.Lease
		}
		mu.Lock()
		calls[r.ID] = sc
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			var a response
			var watch func() response
			reading(dirs != nil && dirs.readOnly, func() {
				if err := checkRequest(r, dirs, final); err != nil {
					a.Err = toWire(err)
				} else if err := checkAccount(r, account); err != nil {
					a.Err = toWire(err)
				} else if r.Op == opWatch {
					a, watch = openWatch(ctx, fsys, r, dirs, sc.ack, reply)
				} else if r.Op == opInto {
					a = into(r, final)
				} else {
					a = handle(ctx, fsys, r, dirs, sc.ack, reply)
				}
			})
			if watch != nil {
				a = watch() // may take hours: without the rights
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

var errAccount = i18n.Errorf("the elevated helper handles access rights only for the account DuxNav runs under")

// checkAccount returns an error if r is about the access rights of another
// account than account.
func checkAccount(r request, account string) error {
	switch r.Op {
	case opGrantRead, opRights, opSetRights:
		if account == "" || r.Path2 != account {
			return &fs.PathError{Op: "rights", Path: r.Path, Err: errAccount}
		}
	}
	return nil
}

var errInternal = i18n.Errorf("internal error in the elevated helper")

// recovered makes a panic of a call its answer a.
func recovered(a *response) {
	if p := recover(); p != nil {
		*a = response{Err: toWire(errInternal)}
	}
}

// into answers an opInto. Unlike the other calls it needs no file system,
// only where the paths lead to.
func into(r request, final resolver) (a response) {
	defer recovered(&a)
	src, _ := normalize(r.Path) // checked by checkRequest
	target, _ := normalize(r.Path2)
	src, err := final(winpath.Long(src))
	if err == nil {
		target, err = final.real(target, false)
	}
	if err != nil {
		return response{Err: toWire(err)}
	}
	a.Same = inRoots(filepath.Dir(target), []string{src})
	return a
}

// openWatch opens the folder of an opWatch. watch reports its changes until
// ctx ends and returns the answer; nil if the folder cannot be watched, for
// the reason in a.
func openWatch(ctx context.Context, fsys FS, r request, dirs *folders, ack <-chan struct{}, reply func(response)) (a response, watch func() response) {
	defer recovered(&a)
	o, ok := fsys.(WatchOpener)
	if !ok {
		return response{Err: toWire(errors.ErrUnsupported)}, nil
	}
	run, err := o.OpenWatch(r.Path, dirs.opened(r.Path))
	if err != nil {
		return response{Err: toWire(err)}, nil
	}
	return a, func() (a response) {
		defer recovered(&a)
		a.Err = toWire(run(ctx, func(c vfs.Changes) {
			reply(response{ID: r.ID, Changes: c})
			select { // see Lease.Watch
			case <-ack:
			case <-ctx.Done():
			}
		}))
		return a
	}
}

// readRange answers an opRead. The path was checked, but a folder on the way
// may have become a link since: what counts is where the opened file lies.
func readRange(fsys FS, r request, dirs *folders) (out vfs.FileRange, err error) {
	var open func(string) (f ReadFile, real, id string, err error)
	if o, ok := fsys.(ReadOpener); ok && !r.Flag {
		open = func(p string) (ReadFile, string, string, error) {
			f, real, err := o.OpenRead(p)
			return f, real, "", err
		}
	} else if o, ok := fsys.(ZoneOpener); ok && r.Flag {
		open = o.OpenZone
	} else {
		return out, errors.ErrUnsupported
	}
	if r.Off < 0 || r.N < 0 {
		return out, &fs.PathError{Op: "read", Path: r.Path, Err: fs.ErrInvalid}
	}
	f, real, id, err := open(r.Path)
	if f != nil {
		defer f.Close()
	}
	if real != "" {
		if err := dirs.opened(r.Path)(real); err != nil {
			return out, err
		}
	}
	if r.Flag {
		out.Place, out.ID = real, id
		if real != "" && errors.Is(err, fs.ErrNotExist) {
			return out, nil // no mark
		}
	}
	if err != nil {
		return out, err
	}
	fi, err := f.Stat()
	if err != nil {
		return out, err
	}
	out.Size, out.ModTime = fi.Size(), fi.ModTime().UnixNano()
	b := make([]byte, min(int64(r.N), maxRead, max(out.Size-r.Off, 0)))
	n, err := f.ReadAt(b, r.Off)
	if errors.Is(err, io.EOF) { // cut off since
		err = nil
	}
	out.Data = b[:n]
	return out, err
}

func handle(ctx context.Context, fsys FS, r request, dirs *folders, ack <-chan struct{}, reply func(response)) (a response) {
	defer recovered(&a)
	var err error
	switch r.Op {
	case opStat:
		a.Entry, err = fsys.Stat(r.Path, r.Path2)
	case opList:
		if lc, ok := fsys.(ListChecker); ok {
			err = lc.ListChecked(ctx, r.Path, dirs.opened(r.Path), func(b []vfs.Entry) {
				reply(response{ID: r.ID, Entries: b}) // encoded before b is reused
			})
		} else {
			err = errors.ErrUnsupported
		}
	case opRead:
		a.Range, err = readRange(fsys, r, dirs)
	case opRemove:
		if er, ok := fsys.(ExactRemover); ok {
			err = er.RemoveExact(r.Path)
		} else {
			err = &fs.PathError{Op: "remove", Path: r.Path, Err: errors.ErrUnsupported}
		}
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
	case opGrantRead:
		if rs, ok := fsys.(RightsSetter); ok {
			a.Before, a.After, err = rs.GrantRead(r.folder(), r.Path2)
		} else {
			err = errors.ErrUnsupported
		}
	case opRights:
		if rs, ok := fsys.(RightsSetter); ok {
			a.Before, err = rs.UserRights(r.folder(), r.Path2)
		} else {
			err = errors.ErrUnsupported
		}
	case opSetRights:
		if rs, ok := fsys.(RightsSetter); ok {
			err = rs.SetUserRights(r.folder(), r.Path2, string(r.Data))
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

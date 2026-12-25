package job

import (
	"sync"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// sharedFiles are the files with more than one name that a job with
// Spec.KeepHardLinks copies, by identity: the first name copied makes the
// copy, the others become hard links to it.
type sharedFiles struct {
	mu    sync.Mutex
	files map[platform.FileIdentity]*sharedFile
}

// sharedFile is one such file. done is closed once its first name is
// copied or failed; dst is then the copy, "" if there is none, and mark
// what a move copied (unchecked for a copy).
type sharedFile struct {
	done chan struct{}
	dst  string
	mark sourceMark
	left uint32 // names not seen yet; guarded by sharedFiles.mu
}

// finish reports the copy of the first name, "" for none, and what it was
// made of.
func (s *sharedFile) finish(dst string, mark sourceMark) {
	s.dst, s.mark = dst, mark
	close(s.done)
}

// sharedFile returns the shared file of the file it copies and whether it
// is its first name; nil without Spec.KeepHardLinks, for folders and links,
// sources on a network drive and files with one name. The first name must
// call finish.
func (j *job) sharedFile(it item) (*sharedFile, bool) {
	if !j.spec.KeepHardLinks || it.e.IsDir() || it.e.Has(vfs.AttrLink) ||
		it.sv.Kind == platform.VolumeNetwork || platform.IsNetworkPath(it.src) {
		return nil, false
	}
	id, n, err := j.q.cfg.FileID(it.src)
	if err != nil {
		return nil, false
	}
	s := &j.shared
	s.mu.Lock()
	defer s.mu.Unlock()
	// A move has removed the names before this one: the last has no other
	// left. Once all were seen, a file with one name is a new one that got
	// the same number (Linux gives it away again at once).
	if f := s.files[id]; f != nil && (n > 1 || f.left > 0) {
		if f.left > 0 {
			f.left--
		}
		return f, false
	}
	if n < 2 {
		return nil, false
	}
	if s.files == nil {
		s.files = map[platform.FileIdentity]*sharedFile{}
	}
	f := &sharedFile{done: make(chan struct{}), left: n - 1}
	s.files[id] = f
	return f, true
}

// linkShared makes dst, the target of the further name src of f, a hard link
// to the copy of its first name, waiting for it; overwrite replaces dst. It
// reports success; otherwise the name is copied as usual (no copy of the
// first name, a target without hard links, the job cancelled, a replaced file
// with rights of its own (rights: look for them), which a link would share,
// for a move a file changed since it was copied).
func (j *job) linkShared(f *sharedFile, src, dst string, overwrite, rights bool) bool {
	select {
	case <-f.done:
	case <-j.ctx.Done():
		return false
	}
	if f.dst == "" || j.gate() != nil || j.unchangedSince(src, f.mark) != nil {
		return false
	}
	if !overwrite {
		return j.fsys().HardLink(f.dst, dst) == nil
	}
	// Replacing dst: link under a temp name, then replace dst in one step.
	tmp, made, err := j.tempFor(dst, rights)
	if made {
		j.fsys().Remove(tmp)
	}
	if made || err != nil { // the copy asks about the error
		return false
	}
	if j.fsys().HardLink(f.dst, tmp) != nil {
		return false
	}
	if j.fsys().RenameReplace(tmp, dst) != nil {
		j.fsys().Remove(tmp)
		return false
	}
	return true
}

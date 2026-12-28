//go:build !windows

package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"syscall"

	"github.com/waringer/DuxNav/internal/vfs"
)

var _ vfs.Writer = FS{}

// Mkdir creates one folder.
func (FS) Mkdir(path string) error { return os.Mkdir(path, 0o777) }

// Rename moves from to to without replacing an existing entry. The check
// and the rename are not atomic; renameat2(RENAME_NOREPLACE) follows with
// real Linux support.
func (FS) Rename(from, to string) error {
	if fi, err := os.Lstat(to); err == nil {
		if ff, err := os.Lstat(from); err != nil || !os.SameFile(fi, ff) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: os.ErrExist}
		}
	}
	return rename(from, to)
}

// RenameReplace moves from to to, replacing a file to in one step.
func (FS) RenameReplace(from, to string) error { return rename(from, to) }

// Flush writes the content of the file at path to the disk. It is opened for
// reading, which is enough for fsync: a read-only file cannot be opened for
// writing.
func (FS) Flush(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func rename(from, to string) error {
	err := os.Rename(from, to)
	var le *os.LinkError
	if errors.As(err, &le) && errors.Is(le.Err, syscall.EXDEV) {
		le.Err = crossVolume{le.Err}
	}
	return err
}

// crossVolume is an error of the system that matches vfs.ErrCrossVolume.
type crossVolume struct{ error }

func (e crossVolume) Is(target error) bool { return target == vfs.ErrCrossVolume }
func (e crossVolume) Unwrap() error        { return e.error }

// Remove deletes a file, link or empty folder.
func (FS) Remove(path string) error { return os.Remove(path) }

// CopyFile copies src to dst in chunks, keeping mode and times.
func (FS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return copySymlink(src, dst, overwrite)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !overwrite {
		flag |= os.O_EXCL
	}
	out, err := os.OpenFile(dst, flag, fi.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	err = copyData(ctx, out, in, fi.Size(), progress)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	os.Chmod(dst, fi.Mode().Perm())
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}

func copyData(ctx context.Context, w io.Writer, r io.Reader, total int64, progress func(done, total int64)) error {
	buf := make([]byte, 1<<20)
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func copySymlink(src, dst string, overwrite bool) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	if overwrite {
		os.Remove(dst)
	}
	return os.Symlink(target, dst)
}

// CopyDirLink re-creates the symlink src as dst.
func (FS) CopyDirLink(src, dst string) error { return copySymlink(src, dst, false) }

// CopyMeta copies mode and times of folder src to dst.
func (FS) CopyMeta(src, dst string) error {
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	os.Chmod(dst, fi.Mode().Perm())
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}

// HardLink gives the file src the further name dst (os.Link).
func (FS) HardLink(src, dst string) error { return os.Link(src, dst) }

// Symlink creates the symbolic link dst to target (os.Symlink; dir does not
// matter here).
func (FS) Symlink(target, dst string, dir bool) error { return os.Symlink(target, dst) }

// Junction: there are none outside Windows.
func (FS) Junction(target, dst string) error {
	return &os.LinkError{Op: "junction", Old: target, New: dst, Err: errors.ErrUnsupported}
}

// CreateWithACL: the rights of a replaced file are not kept yet; CopyFile
// sets the mode of the source.
func (FS) CreateWithACL(path, model string) (bool, error) { return false, nil }

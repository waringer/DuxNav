package elevate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// The helper follows no junctions that were made without administrator rights
// (platform.BlockForeignJunctions), but the folders of a job may well lie
// behind some of the user's. So the folders are resolved here, for a job when it
// starts (FixRoots) and for reading when the lease is taken, and the client sends
// its calls with the paths they led to. What becomes a link afterwards, while the
// user is asked for administrator rights, say, is not followed.

// Roots are what a job may touch in the helper, and where it lay when they were
// fixed (FixRoots).
type Roots struct {
	names []string
	at    places
}

// FixRoots finds out where the roots of a job lie now. entries are touched
// themselves: links on the way to them are resolved, one at the entry is not,
// neither for the entry nor for what is below it. dirs are folders to work in,
// also behind a link. A path in both counts as one of dirs. None needs to exist.
func FixRoots(entries, dirs []string) Roots { return fixRoots(entries, dirs, finalOrDenied) }

func fixRoots(entries, dirs []string, final resolver) Roots {
	r := Roots{names: make([]string, 0, len(entries)+len(dirs)), at: locate(dirs, final)}
	seen := make(map[string]bool, cap(r.names))
	add := func(p string) (n string, ok bool) {
		if n, ok = normalize(p); !ok {
			n = p // the helper refuses the lease
		}
		if k := winpath.Key(n); !seen[k] {
			seen[k] = true
			r.names = append(r.names, p)
			return n, ok
		}
		return n, false
	}
	for _, p := range dirs {
		add(p)
	}
	// Most entries need no place of their own: they follow from the folder above.
	// Those do that are above other entries, and those right below such a one.
	type entry struct{ key, up, at string }
	var own []entry
	keys := make(map[string]bool, len(entries))
	for _, p := range entries {
		n, ok := add(p)
		if !ok {
			continue
		}
		dir, ok := parentOf(n)
		if !ok {
			r.at.add(n, final) // a drive or share
			continue
		}
		e := entry{winpath.Key(n), winpath.Key(dir), joinPath(r.at.add(dir, final).target, filepath.Base(n))}
		own, keys[e.key] = append(own, e), true
	}
	for _, e := range own {
		if _, above := r.at[e.key]; above || keys[e.up] {
			r.at[e.key] = place{e.at, e.at}
		}
	}
	return r
}

// With returns r with names as further roots, which lie where r tells.
func (r Roots) With(names ...string) Roots {
	r.names = slices.Concat(r.names, names)
	return r
}

// Names returns the roots as the job named them.
func (r Roots) Names() []string { return r.names }

// At returns where p lay when the roots were fixed: a root itself is the entry,
// not what it leads to. A path that is neither a root nor below or above one is
// returned as it is.
func (r Roots) At(p string) string { return r.at.real(p, false) }

// place is where a path really lies: entry is the entry itself, which may be a
// link, target what it leads to. Both are normalized.
type place struct{ entry, target string }

// places maps the roots of a lease and the folders above them (winpath.Key) to
// where they lie.
type places map[string]place

// parentOf returns the folder above the normalized path p, also normalized;
// ok is false for a root.
func parentOf(p string) (dir string, ok bool) {
	dir, ok = normalize(filepath.Dir(p))
	return dir, ok && len(dir) < len(p)
}

// locate finds out where roots lie, which may name links and need not exist.
func locate(roots []string, final resolver) places {
	m := places{}
	for _, r := range roots {
		if n, ok := normalize(r); ok {
			m.add(n, final)
		}
	}
	return m
}

// Places returns where the entries paths lie now: links on the way to them are
// resolved, one at the entry itself is not. What cannot be resolved stays as it
// is.
func Places(paths []string) []string { return placesOf(paths, finalOrDenied) }

func placesOf(paths []string, final resolver) []string {
	m := places{}
	out := slices.Clone(paths)
	for i, p := range paths {
		n, ok := normalize(p)
		if !ok {
			continue
		}
		dir, ok := parentOf(n)
		if !ok {
			continue
		}
		if at := joinPath(m.add(dir, final).target, filepath.Base(n)); !winpath.Same(at, n) {
			out[i] = at
		}
	}
	return out
}

// finalOrDenied is platform.FinalPath, also for a folder that denies the user
// everything.
func finalOrDenied(path string) (string, error) {
	p, err := platform.FinalPath(path)
	if errors.Is(err, fs.ErrPermission) {
		if r, rerr := platform.RealFolder(path); rerr == nil {
			return r.Path, nil
		}
	}
	return p, err
}

// add adds the normalized path p and the folders above it.
func (m places) add(p string, final resolver) place {
	if at, ok := m[winpath.Key(p)]; ok {
		return at
	}
	at := place{entry: p}
	if dir, ok := parentOf(p); ok {
		at.entry = joinPath(m.add(dir, final).target, filepath.Base(p))
	}
	at.target = at.entry // missing, or not to be seen without rights
	if t, err := final(winpath.Long(p)); err == nil {
		// Not from a drive to the share behind it: the helper has no
		// connection to it, or another account there.
		if t, ok := normalize(t); ok && (!windowsPaths || isDrive(t) || !isDrive(p)) {
			at.target = t
		}
	}
	m[winpath.Key(p)] = at
	return at
}

// joinPath returns the path of rest below the normalized folder dir.
func joinPath(dir, rest string) string {
	return strings.TrimSuffix(dir, sepOf()) + sepOf() + rest
}

// real returns where p lies: a path below a root in what the root leads to; a
// root itself is the entry or, with follow, its target. A path that stays the
// same or has a form the helper refuses is returned as it is.
func (m places) real(p string, follow bool) string {
	n, ok := normalize(p)
	if !ok {
		return p
	}
	for q := n; ; {
		if at, ok := m[winpath.Key(q)]; ok {
			to := at.entry
			if q != n {
				to = joinPath(at.target, strings.TrimPrefix(n[len(q):], sepOf()))
			} else if follow {
				to = at.target
			}
			if winpath.Same(to, n) {
				return p
			}
			return to
		}
		if q, ok = parentOf(q); !ok {
			return p
		}
	}
}

// roots returns what the lease on roots asks the helper for: the roots as
// named, since the folders above them may be looked at, and where they lie.
func (m places) roots(roots []string) []string {
	out := slices.Clone(roots)
	has := make(map[string]bool, len(roots))
	for _, r := range roots {
		has[r] = true
	}
	for _, r := range roots {
		for _, follow := range []bool{false, true} {
			if p := m.real(r, follow); !has[p] {
				has[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// moved is a path of a request that was sent as another.
type moved struct{ named, sent string }

// movedPaths are the paths of a request that were sent as others.
type movedPaths []moved

// resolve makes the paths of r those where they lie. Those of the calls for
// access rights stay: the user agreed to change the folder at exactly this
// place, and what became a link since must not lead elsewhere. So does that of
// Lease.RemoveExact.
func (m places) resolve(r *request) (out movedPaths) {
	if r.Op == opGrantRead || r.Op == opSetRights || r.Op == opRights || r.Op == opRemove && r.Flag {
		return nil
	}
	if r.Op == opStat && r.Path2 != "" {
		// Path2 is a name in Path: only together they are the entry.
		if !plainName(r.Path2) {
			return nil // refused by the helper
		}
		named := joinPath(r.Path, r.Path2)
		if sent := m.real(named, false); sent != named {
			r.Path = filepath.Dir(sent)
			out = append(out, moved{named, sent})
		}
		return out
	}
	r.Paths = slices.Clone(r.Paths) // those of the caller stay
	entries, through := r.paths()
	for i, p := range slices.Concat(entries, through) {
		if sent := m.real(*p, i >= len(entries)); sent != *p {
			out = append(out, moved{*p, sent})
			*p = sent
		}
	}
	return out
}

// named returns the path p from an answer as the caller named it.
func (ms movedPaths) named(p string) string {
	n, ok := normalize(p)
	if !ok {
		return p
	}
	for _, m := range ms {
		if winpath.Same(n, m.sent) {
			return m.named
		}
	}
	for _, m := range ms {
		sent, _ := normalize(m.sent)
		if rest, ok := winpath.Rest(n, sent); ok {
			return joinPath(m.named, rest)
		}
	}
	return p
}

// err returns err with the paths as the caller named them.
func (ms movedPaths) err(err error) error {
	if len(ms) == 0 {
		return err
	}
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		pe.Path = ms.named(pe.Path)
	case errors.As(err, &le):
		le.Old, le.New = ms.named(le.Old), ms.named(le.New)
	}
	return err
}

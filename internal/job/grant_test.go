package job

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// grantState is a folder whose rights only the helper may change (or, with
// owner, also the user).
type grantState struct {
	mu      sync.Mutex
	owner   bool
	denied  bool   // another entry denies whatever is granted
	rights  string // the own entries of the user
	sids    []string
	granted int
	set     int
	setErr  error
	lateErr error    // GrantRead fails with it after it wrote the entry
	paths   []string // of all calls
	ids     []string // of the calls for access rights
}

// call records a call for the access rights of dir.
func (s *grantState) call(dir platform.Folder) {
	s.paths, s.ids = append(s.paths, dir.Path), append(s.ids, dir.ID)
}

// grantFS is the file system of the user, or with admin the helper's.
type grantFS struct {
	local.FS
	s     *grantState
	admin bool
}

func (f grantFS) GrantRead(dir platform.Folder, sid string) (string, string, error) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.s.call(dir)
	if !f.admin && !f.s.owner {
		return "", "", &fs.PathError{Op: "grant", Path: dir.Path, Err: fs.ErrPermission}
	}
	before := f.s.rights
	if !strings.Contains(before, "read") {
		f.s.rights += "read"
	}
	f.s.granted++
	f.s.sids = append(f.s.sids, sid)
	return before, f.s.rights, f.s.lateErr
}

func (f grantFS) UserRights(dir platform.Folder, sid string) (string, error) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.s.call(dir)
	f.s.sids = append(f.s.sids, sid)
	if !f.admin && !f.s.owner && !strings.Contains(f.s.rights, "read") {
		return "", &fs.PathError{Op: "rights", Path: dir.Path, Err: fs.ErrPermission}
	}
	return f.s.rights, nil
}

func (f grantFS) SetUserRights(dir platform.Folder, sid, rights string) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.s.call(dir)
	f.s.sids = append(f.s.sids, sid)
	if !f.admin && !f.s.owner {
		return &fs.PathError{Op: "setrights", Path: dir.Path, Err: fs.ErrPermission}
	}
	f.s.set++
	if f.s.setErr == nil {
		f.s.rights = rights
	}
	return f.s.setErr
}

func (f grantFS) List(_ context.Context, dir string, _ func([]vfs.Entry)) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.s.paths = append(f.s.paths, dir)
	if !f.admin && (f.s.denied || !strings.Contains(f.s.rights, "read")) {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	return nil
}

func (f grantFS) ListChecked(ctx context.Context, dir string, check func(string) error, out func([]vfs.Entry)) error {
	if err := check(dir); err != nil {
		return err
	}
	return f.List(ctx, dir, out)
}

func grantQueue(t *testing.T, s *grantState, elevate func(context.Context, elevate.Roots) (FS, func(), error)) *Queue {
	return newQueue(t, Config{FS: grantFS{s: s}, Elevate: elevate, UserSID: func() (string, error) { return "S-1-5-21-7", nil }})
}

// The job gets administrator rights without a question, through the real
// protocol, for the account of the user; the owner needs none.
func TestGrant(t *testing.T) {
	for _, owner := range []bool{false, true} {
		s := &grantState{owner: owner, rights: "own,"}
		asked := 0
		helper := pipeElevateFS(t, grantFS{s: s, admin: true})
		q := grantQueue(t, s, func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
			asked++
			return helper(ctx, roots)
		})
		dir := t.TempDir()
		i := run(t, q, withAsk(GrantSpec(dir, placeOf(t, dir))))
		noErrors(t, i)
		if s.rights != "own,read" || s.set != 0 || len(s.sids) != 1 || s.sids[0] != "S-1-5-21-7" {
			t.Errorf("owner %v: rights %q, taken back %d, accounts %v", owner, s.rights, s.set, s.sids)
		}
		if (asked == 1) == owner || i.Elevated == owner || len(i.Touched) != 1 || i.Touched[0] != dir {
			t.Errorf("owner %v: asked %d, elevated %v, touched %v", owner, asked, i.Elevated, i.Touched)
		}
	}
}

// placeOf is dir where it lies, for grantFS; the temp folder may have a short
// name.
func placeOf(t *testing.T, dir string) platform.Folder {
	t.Helper()
	p, err := platform.FinalPath(filepath.Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	return platform.Folder{Path: filepath.Join(p, filepath.Base(dir)), ID: "id of " + filepath.Base(dir)}
}

// checkCalls: all calls were for place.
func (s *grantState) checkCalls(t *testing.T, place platform.Folder) {
	t.Helper()
	if len(s.ids) == 0 {
		t.Error("no calls")
	}
	for _, p := range s.paths {
		if p != place.Path {
			t.Errorf("a call for %s, want %s", p, place.Path)
		}
	}
	for _, id := range s.ids {
		if id != place.ID {
			t.Errorf("a call for the folder %q, want %q", id, place.ID)
		}
	}
}

func tempGrant(t *testing.T) Spec {
	dir := t.TempDir()
	return GrantSpec(dir, placeOf(t, dir))
}

func withAsk(s Spec) Spec {
	s.AskErrors = true
	return s
}

// Declining the prompt ends the job without an error or a question; another
// failure of the helper is asked about, with its reason.
func TestGrantNotElevated(t *testing.T) {
	s := &grantState{}
	i := run(t, grantQueue(t, s, func(context.Context, elevate.Roots) (FS, func(), error) { return nil, nil, ErrElevationDeclined }), withAsk(tempGrant(t)))
	if i.State != Cancelled || len(i.Errors) != 0 || s.granted != 0 || len(i.Touched) != 0 {
		t.Errorf("declined: %v, errors %v, granted %d", i.State, i.Errors, s.granted)
	}
	q := grantQueue(t, s, func(context.Context, elevate.Roots) (FS, func(), error) { return nil, nil, errors.New("no pipe") })
	id := q.Add(withAsk(tempGrant(t)))
	if f := failure(t, q, id); !strings.Contains(f.Error.Error(), "no pipe") || !f.CanRetry {
		t.Errorf("failure %v", f.Error)
	}
	q.Answer(id, SkipError)
	if i := wait(t, q, id); i.State != Done || len(i.Errors) != 1 || s.granted != 0 {
		t.Errorf("skipped: %v, errors %v", i.State, i.Errors)
	}
}

// A folder that stays denied gets its rights back, and the job says so.
func TestGrantStillDenied(t *testing.T) {
	for _, c := range []struct {
		rights string
		setErr error
		set    int
		want   string
		left   string
	}{
		{"own,", nil, 1, "nothing was changed", "own,"},
		{"read", nil, 0, "nothing was changed", "read"}, // had it already
		{"", errors.New("busy"), 1, "could not be removed: busy", "read"},
	} {
		s := &grantState{owner: true, denied: true, rights: c.rights, setErr: c.setErr}
		q := grantQueue(t, s, nil)
		id := q.Add(withAsk(tempGrant(t)))
		if f := failure(t, q, id); !strings.Contains(f.Error.Error(), c.want) || f.CanRetry {
			t.Errorf("%q: failure %v", c.rights, f.Error)
		}
		q.Answer(id, SkipError)
		wait(t, q, id)
		if s.rights != c.left || s.set != c.set {
			t.Errorf("%q: left %q, set %d", c.rights, s.rights, s.set)
		}
	}
}

// The helper may touch only the place of the folder, neither the one above nor
// what the name of the folder leads to by now.
func TestGrantRoots(t *testing.T) {
	dir, place := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	f := platform.Folder{Path: place, ID: "id"}
	if r, dirs := GrantSpec(dir, f).roots(); len(dirs) != 0 || len(r) != 1 || r[0] != place {
		t.Errorf("roots %v, %v", r, dirs)
	}
	u, _ := UndoSpec([]UndoStep{{Op: UndoGrant, To: dir, Rights: &GrantedRights{Place: f}}})
	if r, dirs := u.roots(); len(dirs) != 0 || len(r) != 1 || r[0] != place {
		t.Errorf("roots of the undo %v, %v", r, dirs)
	}
}

// The rights of a folder and of one in it were granted each on its own.
func TestCompactUndoGrant(t *testing.T) {
	steps := []UndoStep{{Op: UndoGrant, To: filepath.Join("a", "b")}, {Op: UndoGrant, To: "a"}}
	if out := compactUndo(steps); len(out) != 2 {
		t.Errorf("left %v", out)
	}
}

// Undo gives the account the entries it had before. It asks if they are
// others now than the job left them, not if somebody took them back already.
func TestUndoGrant(t *testing.T) {
	for _, c := range []struct {
		name    string
		owner   bool
		now     string // the entries when it is taken back; "": as the job left them
		answers []ErrorAction
		left    string
		set     int
	}{
		{"unchanged", true, "", nil, "own,", 1},
		{"unchanged/admin", false, "", []ErrorAction{RetryElevated}, "own,", 1},
		{"back already", true, "own,", nil, "own,", 0},
		{"changed/skip", true, "own,read,write", []ErrorAction{SkipError}, "own,read,write", 0},
		{"changed/force", true, "own,read,write", []ErrorAction{Force}, "own,", 1},
		{"changed/force/admin", false, "own,read,write", []ErrorAction{Force, RetryElevated}, "own,", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &grantState{owner: c.owner, rights: "own,"}
			q := grantQueue(t, s, pipeElevateFS(t, grantFS{s: s, admin: true}))
			dir := t.TempDir()
			i := run(t, q, withAsk(GrantSpec(dir, placeOf(t, dir))))
			noErrors(t, i)
			if len(i.Undo) != 1 {
				t.Fatalf("steps %v", i.Undo)
			}
			if c.now != "" {
				s.rights = c.now
			}
			s.sids = nil
			u, asked := undoAsked(t, q, i.Undo, c.answers...)
			if len(asked) != len(c.answers) {
				t.Fatalf("asked %d times, want %d", len(asked), len(c.answers))
			}
			for k, a := range c.answers {
				if changed := errors.Is(asked[k].Err, errChangedSince); changed == (a == RetryElevated) || asked[k].CanForce != changed {
					t.Errorf("question %d: %+v", k, asked[k])
				}
			}
			if s.rights != c.left || s.set != c.set {
				t.Errorf("left %q, set %d", s.rights, s.set)
			}
			for _, sid := range s.sids {
				if sid != "S-1-5-21-7" {
					t.Errorf("account %q", sid)
				}
			}
			if skipped := c.set == 0 && c.now == c.left && len(c.answers) > 0; skipped {
				if len(u.Errors) != 1 || u.Errors[0].Redo == nil || len(u.Touched) != 0 {
					t.Errorf("skipped: errors %v, touched %v", u.Errors, u.Touched)
				}
			} else if noErrors(t, u); len(u.Touched) != 1 || u.Touched[0] != dir {
				t.Errorf("touched %v", u.Touched)
			}
			if len(u.Undo) != 0 || u.Spec.Dest != dir || u.Files != 1 || u.FilesDone != 1 {
				t.Errorf("undo %v, dest %s, %d/%d", u.Undo, u.Spec.Dest, u.FilesDone, u.Files)
			}
		})
	}
}

// Entries that change while the prompt for administrator rights is open are
// asked about too.
func TestUndoGrantChangedMeanwhile(t *testing.T) {
	s := &grantState{}
	helper := pipeElevateFS(t, grantFS{s: s, admin: true})
	undoing := false
	q := grantQueue(t, s, func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
		if undoing {
			s.mu.Lock()
			s.rights = "read,write"
			s.mu.Unlock()
		}
		return helper(ctx, roots)
	})
	i := run(t, q, withAsk(tempGrant(t)))
	undoing = true
	_, asked := undoAsked(t, q, i.Undo, RetryElevated, SkipError)
	if len(asked) != 2 || !errors.Is(asked[1].Err, errChangedSince) || s.rights != "read,write" {
		t.Errorf("asked %d times, left %q", len(asked), s.rights)
	}
}

// "Retry failed" compares again: changed back meanwhile, nothing is asked.
func TestUndoGrantRetryFailed(t *testing.T) {
	s := &grantState{owner: true}
	q := grantQueue(t, s, nil)
	i := run(t, q, withAsk(tempGrant(t)))
	s.rights = "read,write"
	u, _ := undoAsked(t, q, i.Undo, SkipError)
	s.rights = "read"
	id, ok := q.RetryFailed(u.ID)
	if !ok {
		t.Fatal("cannot be repeated")
	}
	noErrors(t, wait(t, q, id))
	if s.rights != "" {
		t.Errorf("left %q", s.rights)
	}
}

// What changed nothing needs no Undo; an entry that could not be taken back
// again does.
func TestGrantUndoSteps(t *testing.T) {
	for _, c := range []struct {
		s    *grantState
		want int
	}{
		{&grantState{owner: true}, 1},
		{&grantState{owner: true, rights: "read"}, 0},
		{&grantState{owner: true, denied: true}, 0},
		{&grantState{owner: true, denied: true, setErr: errors.New("busy")}, 1},
	} {
		if i := run(t, grantQueue(t, c.s, nil), tempGrant(t)); len(i.Undo) != c.want {
			t.Errorf("%q, denied %v: steps %v", c.s.rights, c.s.denied, i.Undo)
		}
	}
}

// Whatever the job and its Undo do, they do it at the place of the folder; to
// the user they name it as the user did.
func TestGrantPlace(t *testing.T) {
	for _, owner := range []bool{true, false} {
		s := &grantState{owner: owner, denied: true, rights: "own,", setErr: errors.New("busy")}
		q := grantQueue(t, s, pipeElevateFS(t, grantFS{s: s, admin: true}))
		dir, place := t.TempDir(), placeOf(t, t.TempDir())
		i := run(t, q, GrantSpec(dir, place))
		if len(i.Undo) != 1 || i.Undo[0].To != dir || len(i.Touched) != 1 || i.Touched[0] != dir || len(i.Errors) != 1 || i.Errors[0].Path != dir {
			t.Fatalf("owner %v: undo %v, touched %v, errors %v", owner, i.Undo, i.Touched, i.Errors)
		}
		s.setErr = nil
		var answers []ErrorAction
		if !owner {
			answers = []ErrorAction{RetryElevated}
		}
		u, _ := undoAsked(t, q, i.Undo, answers...)
		noErrors(t, u)
		if s.rights != "own," || len(s.paths) < 5 {
			t.Errorf("owner %v: left %q, calls %v", owner, s.rights, s.paths)
		}
		s.checkCalls(t, place)
	}
}

// runSkip runs s, whose first error is skipped.
func runSkip(t *testing.T, q *Queue, s Spec) Info {
	t.Helper()
	id := q.Add(withAsk(s))
	failure(t, q, id)
	q.Answer(id, SkipError)
	return wait(t, q, id)
}

// "Retry failed" stays at the place the user agreed to.
func TestGrantRetryFailedPlace(t *testing.T) {
	s := &grantState{}
	q := grantQueue(t, s, func(context.Context, elevate.Roots) (FS, func(), error) { return nil, nil, errors.New("no pipe") })
	dir, place := t.TempDir(), placeOf(t, t.TempDir())
	i := runSkip(t, q, GrantSpec(dir, place))
	s.owner = true
	id, ok := q.RetryFailed(i.ID)
	if !ok {
		t.Fatalf("cannot be repeated: %v", i.Errors)
	}
	noErrors(t, wait(t, q, id))
	s.checkCalls(t, place)
}

// An entry written before GrantRead failed is taken back. If that fails too,
// the message says so and there is an Undo.
func TestGrantFailsLate(t *testing.T) {
	for _, c := range []struct {
		err    error
		setErr error
		want   string
		left   string
		undo   int
	}{
		{errors.New("no children"), nil, "no children", "own,", 0},
		{errors.New("no children"), errors.New("busy"), "could not be removed: busy", "own,read", 1},
		// Not elevated: the entry would seem to have been there before.
		{&fs.PathError{Op: "grant", Path: "x", Err: fs.ErrPermission}, nil, "", "own,", 0},
	} {
		s := &grantState{owner: true, rights: "own,", lateErr: c.err, setErr: c.setErr}
		q := grantQueue(t, s, func(context.Context, elevate.Roots) (FS, func(), error) {
			t.Error("elevated")
			return nil, nil, ErrElevationDeclined
		})
		i := runSkip(t, q, tempGrant(t))
		if len(i.Errors) != 1 || !strings.Contains(i.Errors[0].Error(), c.want) || s.rights != c.left || len(i.Undo) != c.undo {
			t.Errorf("%v, %v: errors %v, left %q, undo %v", c.err, c.setErr, i.Errors, s.rights, i.Undo)
		}
	}
}

// If writing the entries back failed, the folder itself may have them already
// but not what inherits from it: the Undo writes again.
func TestUndoGrantAgain(t *testing.T) {
	s := &grantState{owner: true, rights: "own,"}
	q := grantQueue(t, s, nil)
	i := run(t, q, tempGrant(t))
	s.setErr = errors.New("no children")
	u, asked := undoAsked(t, q, i.Undo, SkipError)
	if len(asked) != 1 || s.set != 1 {
		t.Fatalf("asked %v, set %d", asked, s.set)
	}
	s.rights, s.setErr = "own,", nil // the folder itself was written
	id, ok := q.RetryFailed(u.ID)
	if !ok {
		t.Fatal("cannot be repeated")
	}
	noErrors(t, wait(t, q, id))
	if s.set != 2 {
		t.Errorf("written %d times, want 2", s.set)
	}
}

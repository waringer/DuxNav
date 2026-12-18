package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// deniedFS denies removing anything.
type deniedFS struct{ local.FS }

func (deniedFS) Remove(string) error { return os.ErrPermission }

func TestJobViewRetryAsAdmin(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(p, []byte("x"), 0o644)
	q := job.New(job.Config{
		FS:     deniedFS{},
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Elevate: func(context.Context, []string) (job.FS, func(), error) {
			return local.FS{}, func() {}, nil // the helper, without UAC
		},
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Delete, AskErrors: true, Sources: []string{p}})
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	waitQuestion(t, q, id)
	d.frame()
	if !d.v.dlg.IsOpen() || !slices.Contains(d.v.dlg.Buttons, "Retry as admin") {
		t.Fatalf("question %v without Retry as admin", d.v.dlg.Buttons)
	}
	d.frame()                                                         // the dialog takes the focus
	d.router.Queue(key.Event{Name: key.NameReturn, State: key.Press}) // the default
	d.frame()
	d.state(job.Done)
	var i job.Info
	for _, s := range q.Snapshot() {
		if s.ID == id {
			i = s
		}
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("a.txt still there: %v", err)
	}
	if !strings.Contains(jobTitle(i), "(admin)") {
		t.Errorf("title %q does not show the elevated job", jobTitle(i))
	}
}

func TestFailureQuestionButtons(t *testing.T) {
	plain := failureQuestion(1, job.Delete, &job.Failure{CanRetry: true, Error: job.Error{Err: os.ErrPermission}})
	if slices.Contains(plain.dlg.Buttons, "Retry as admin") || plain.def != 0 {
		t.Errorf("without CanElevate: buttons %v, default %d", plain.dlg.Buttons, plain.def)
	}
	el := failureQuestion(1, job.Delete, &job.Failure{CanRetry: true, CanElevate: true, Error: job.Error{Err: os.ErrPermission}})
	if el.def >= len(el.dlg.Buttons) || el.dlg.Buttons[el.def] != "Retry as admin" {
		t.Errorf("with CanElevate: buttons %v, default %d", el.dlg.Buttons, el.def)
	}
}

// TestFailureQuestionForce: a step changed since its job offers Undo
// anyway, but Skip is the default.
func TestFailureQuestionForce(t *testing.T) {
	q := failureQuestion(1, job.Undo, &job.Failure{CanForce: true, Error: job.Error{Err: errors.New("changed since the job")}})
	if q.dlg.Buttons[0] != "Undo anyway" || q.dlg.Buttons[q.def] != "Skip" {
		t.Fatalf("buttons %v, default %d", q.dlg.Buttons, q.def)
	}
}

// unstampedUI returns steps without their stamps, for comparing paths.
func unstampedUI(steps []job.UndoStep) []job.UndoStep {
	out := slices.Clone(steps)
	for k := range out {
		out[k].Stamp = nil
	}
	return out
}

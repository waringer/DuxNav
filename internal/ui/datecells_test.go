package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// notAtMidnight skips a test that needs the day of its files to last until
// its end.
func notAtMidnight(t *testing.T) {
	t.Helper()
	if now := time.Now(); app.NextMidnight(now).Sub(now) < 2*time.Minute {
		t.Skip("the day is about to change")
	}
}

// With lister.relativeDates the date columns show Yesterday instead of the
// date, at once and saved; without it the date; a timer waits for midnight
// only while the setting is on.
func TestRelativeDates(t *testing.T) {
	notAtMidnight(t)
	d, file := setPanelDriver(t, `{"version": 1}`, "a.txt")
	u := d.u
	l := u.lister()
	now := time.Now()
	y, m, day := now.AddDate(0, 0, -1).Date()
	yesterday := time.Date(y, m, day, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(filepath.Join(l.Path, "a.txt"), yesterday, yesterday); err != nil {
		t.Fatal(err)
	}
	l.Refresh()
	d.settle()
	cs := d.tv().list.Columns
	col := slices.IndexFunc(cs, func(c widget.Column) bool { return c.ID == idModified })
	i := l.IndexOf("a.txt")
	if col < 0 || i < 0 {
		t.Fatalf("column %d, entry %d", col, i)
	}
	cell := func() string { return u.cell(l, cs, i, col).Text }
	if want := yesterday.Format("02.01.2006 15:04"); cell() != want || u.dates.wake != nil {
		t.Fatalf("default: %q, want %q, timer %v", cell(), want, u.dates.wake != nil)
	}

	d.runOK("Settings lister.relativeDates=true")
	d.frame()
	if cell() != "Yesterday 12:00" {
		t.Errorf("on: %q", cell())
	}
	if u.dates.wake == nil || !u.dates.wakeAt.Equal(app.NextMidnight(time.Now())) {
		t.Errorf("timer for %v", u.dates.wakeAt)
	}
	u.settingsSaver.wait()
	var doc struct {
		Lister map[string]any `json:"lister"`
	}
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &doc) != nil || doc.Lister["relativeDates"] != true {
		t.Errorf("saved %v: %v", err, doc.Lister)
	}

	d.runOK("Settings lister.relativeDates=false")
	d.frame()
	if want := yesterday.Format("02.01.2006 15:04"); cell() != want || u.dates.wake != nil {
		t.Errorf("off: %q, timer %v", cell(), u.dates.wake != nil)
	}
}

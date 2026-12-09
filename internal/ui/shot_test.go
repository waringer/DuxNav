package ui

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestScreenshot renders the main window headlessly into a PNG for visual
// inspection. It only runs when DUXNAV_SHOT names the output file;
// DUXNAV_SHOT_DIR selects the folder (default: working directory) and
// DUXNAV_SHOT_EDIT=1 shows the path editor, DUXNAV_SHOT_FILTER sets a quick
// filter DUXNAV_SHOT_TABS=1 adds tabs (one locked), DUXNAV_SHOT_MENU=1 opens
// the context menu (=single: of one entry instead of two),
// DUXNAV_SHOT_PICKER=1 the icon panel of a favorite (=file: with the icons
// of imageres.dll, =menu: with the source menu, =path: with path suggestions, =browse: with the mini browser) and
// DUXNAV_SHOT_CONFLICT=1 the conflict question.
func TestScreenshot(t *testing.T) {
	out := os.Getenv("DUXNAV_SHOT")
	if out == "" {
		t.Skip("set DUXNAV_SHOT=<file.png> to render a screenshot")
	}
	dir := os.Getenv("DUXNAV_SHOT_DIR")
	if dir == "" {
		dir, _ = os.Getwd()
	}
	const w, h = 1400, 700
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()

	dirty := make(chan struct{}, 1)
	u := New(func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	}, func(string) {})
	u.Open(dir)
	defer u.ws.Close()

	var ops op.Ops
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Metric:      unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25},
			Constraints: layout.Exact(image.Pt(w, h)),
			Now:         time.Now(),
		}
		u.Layout(gtx)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.After(20 * time.Second)
	for {
		frame()
		if !u.lister().Loading && !u.lister().Sorting {
			break
		}
		select {
		case <-dirty:
		case <-deadline:
			t.Fatal("listing did not finish")
		}
	}
	// Let the folder tree follow the lister (it loads the path in the background).
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		frame()
		if n := u.tree.model.CursorNode(); n != nil && n.Kind != app.NodeGroup && app.SamePath(n.Path, u.lister().Path) {
			break
		}
		select {
		case <-dirty:
		case <-time.After(50 * time.Millisecond):
		}
	}
	u.lister().Click(3, false, false)
	if os.Getenv("DUXNAV_SHOT_MENU") != "single" {
		u.lister().Click(5, true, false)
	}
	if f := os.Getenv("DUXNAV_SHOT_FILTER"); f != "" {
		u.lister().SetFilter(f)
		for u.lister().Sorting {
			frame()
			<-dirty
		}
	}
	if os.Getenv("DUXNAV_SHOT_TABS") == "1" {
		ws := u.ws
		ws.AddTab(0, filepath.Join(dir, "internal"), -1, false)
		ws.AddTab(0, filepath.VolumeName(dir)+string(filepath.Separator), -1, false).Lock = app.LockHard
		ws.AddTab(1, filepath.Dir(dir), -1, false)
	}
	if m := os.Getenv("DUXNAV_SHOT_MENU"); m == "1" || m == "single" {
		u.entryMenu(u.pane(0), 3, image.Pt(120, 160), false)
	}
	if os.Getenv("DUXNAV_SHOT_EDIT") == "1" {
		u.view(u.lister()).crumb.StartEdit(u.lister().Path)
	}
	switch os.Getenv("DUXNAV_SHOT_PICKER") {
	case "1":
		// A favorite with a chosen icon in the tree, the icon panel open on it.
		u.favorites.Add(filepath.Join(dir, "docs"))
		u.favorites.Add(dir)
		u.favorites.SetIcon(u.favorites.Index(dir), app.IconTabler+"folder-code")
		u.openIconPanel(dir)
	case "file":
		// The icons of imageres.dll in the panel.
		u.favorites.Add(dir)
		u.openIconPanel(dir)
		u.setIconSource(filepath.Join(os.Getenv("SystemRoot"), "System32", "imageres.dll"))
	case "path":
		// The path field with suggestions from System32.
		u.favorites.Add(dir)
		u.openIconPanel(dir)
		frame()
		u.iconPanel.path.Start("")
		frame()
		frame()
		parent := filepath.Join(os.Getenv("SystemRoot"), "System32") + string(filepath.Separator)
		u.iconPanel.path.SetText(parent + "sh")
		fs, _ := app.ListFolderFiles(context.Background(), local.FS{}, parent, app.Visibility{}, iconFileExts)
		u.iconPanel.path.SetSuggestions(matchFolders(parent, "sh", fs))
	case "browse":
		// The mini browser in System32, imageres.dll the source.
		u.favorites.Add(dir)
		u.openIconPanel(dir)
		u.setIconSource(filepath.Join(os.Getenv("SystemRoot"), "System32", "imageres.dll"))
		frame()
		u.toggleIconBrowser()
	case "menu":
		// The source menu below the source box.
		u.favorites.Add(dir)
		u.openIconPanel(dir)
		frame()
		u.iconSourceMenu()
	}
	if os.Getenv("DUXNAV_SHOT_CONFLICT") == "1" {
		now := time.Now()
		q := conflictQuestion(1, &job.Conflict{
			Dst:      filepath.Join(dir, "README.md"),
			SrcEntry: vfs.Entry{Size: 12_345, ModTime: now.Unix()},
			DstEntry: vfs.Entry{Size: 9_876, ModTime: now.Add(-time.Hour).Unix()},
		})
		u.ask(q.dlg, q.def, nil)
	}
	// Wait for the icons of the visible rows and the shell part of a menu.
	menuLoading := func() bool {
		m := u.menu.Menu(0)
		if m == nil {
			return false
		}
		for _, it := range m.Items {
			if it.Label == "Loading…" {
				return true
			}
		}
		return false
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		frame()
		if u.icons.Idle() && !menuLoading() && !u.iconPanel.browse.loading {
			break
		}
		select {
		case <-dirty:
		case <-time.After(50 * time.Millisecond):
		}
	}
	frame()
	frame()

	img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, h)})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d entries, path %q (%s)", out, u.lister().Len(), u.lister().Path, widget.RootLabel)
}

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestUpdateAsAdmin: started as administrator, DuxNav installs nothing. The
// line and the status say how a release that is ready gets installed; the
// button and Update INSTALL say why they do nothing, without a download or a
// restart, and the stage stays.
func TestUpdateAsAdmin(t *testing.T) {
	const want = "Start DuxNav normally to install it"
	for _, c := range []struct {
		name, settings, button string
		zips                   int32
	}{
		{"ready", `{"version": 1, "update": {"check": true, "install": "start"}}`, "Restart now", 1},
		{"found", askInstall, "Update", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			updateAsAdminHook.use(t, func() bool { return true })
			s, dir := installServer(t)
			d, closes := installDriver(t, c.settings)
			n := &d.u.upd.news
			ready := c.zips > 0
			d.waitFor("the release", func() bool {
				return d.u.upd.found.Tag != "" && (d.u.upd.inst.staged != "") == ready
			})
			d.frame()
			st, _, _, _ := d.u.updateStatus()
			if strings.Contains(n.text, want) != ready || strings.Contains(st, want) != ready || strings.Contains(n.text+st, "next start") {
				t.Fatalf("line %q, status %q", n.text, st)
			}
			if n.actText != c.button {
				t.Fatalf("button %q", n.actText)
			}
			for what, do := range map[string]func(){
				"button": func() { d.clickRect(c.button, n.actRect) },
				"command": func() {
					if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Update INSTALL", nil); err != nil {
						t.Fatal(err)
					}
				},
			} {
				do()
				d.waitFor("the dialog of the "+what, func() bool { return d.u.dlg.IsOpen() })
				d.idle(50 * time.Millisecond)
				if d.u.dlg.Text != i18n.T(adminUpdateText) || closes.Load() != 0 || d.u.upd.inst.restart || s.zips.Load() != c.zips || (staged(dir) == testNewer) != ready {
					t.Fatalf("%s: dialog %q, %d closes, %d downloads, stage %q", what, d.u.dlg.Text, closes.Load(), s.zips.Load(), staged(dir))
				}
				d.u.dlg.Close()
				d.frame()
			}
		})
	}
}

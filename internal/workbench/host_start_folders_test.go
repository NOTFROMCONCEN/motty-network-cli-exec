//go:build windows || darwin || linux

package workbench

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestHostStartFoldersEditor(t *testing.T) {
	state := newTestState(t, testOptions(t))
	target := hostByLabel(t, state, "Production")
	state.openEditHostID(target.ID)
	editor := &state.editor
	editor.transfer = transferSFTP
	var canvas gfx.Canvas
	paint := func() { state.Paint(&canvas, gfx.Size{Width: 1100, Height: 900}) }
	paint()
	b := &editor.form.body
	if !b.startHeader.Valid() || b.startBrowse.Valid() || b.startHeader.Rect().Y >= b.advancedHeader.Rect().Y {
		t.Fatal("unexpected collapsed section layout")
	}
	state.Click(hitStartFolders)
	paint()
	if !b.startBrowse.Valid() {
		t.Fatal("missing local folder picker")
	}
	local := t.TempDir()
	state.options.OpenDirectory = func(app.OpenDirectoryOptions) (string, error) { return local, nil }
	state.Click(hitStartBrowse)
	state.EditorFor(hitDialogRemoteStartFolder).Insert("/srv/project")
	host := editor.host(target.ID)
	var restored Host
	if !restored.applyTransport(host.transport()) {
		t.Fatal("invalid saved transport")
	}
	editor.load(restored)
	if editor.startFoldersOpen || editor.localStart.String() != local || editor.remoteStart.String() != "/srv/project" {
		t.Fatal("saved folders did not survive editing")
	}
	editor.transfer = transferAuto
	paint()
	if b.startHeader.Valid() {
		t.Fatal("startup section visible in automatic mode")
	}
}

func TestLocalStartupPathRequiresAnAbsolutePath(t *testing.T) {
	if _, err := localStartupPath("relative/dir"); err == nil {
		t.Fatal("a relative local startup folder was accepted")
	}
	dir := t.TempDir()
	if got, err := localStartupPath(dir); err != nil || got != dir {
		t.Fatalf("absolute startup folder = %q, %v; want %q", got, err, dir)
	}
}

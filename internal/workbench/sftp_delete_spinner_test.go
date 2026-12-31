package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/sftpclient"
)

// A deletion in a detached files window must look like work in progress: the
// status line animates a spinner beside the entry being deleted.
func TestDetachedSFTPWindowAnimatesWhileDeleting(t *testing.T) {
	state, _, _, _ := openTestSFTP(t)
	w := &sftpWindow{owner: state}
	tab := &sftpPaneTab{owner: w, kind: sftpPaneLocal, view: &sftpView{}}
	w.panes[0] = sftpWorkspacePane{mode: sftpPaneTabs, tabs: []*sftpPaneTab{tab}}
	w.activeSide = 0
	view := tab.view
	view.lfolder.path = filepath.Clean(os.TempDir())
	view.lfolder.rows = prepareSFTPRows(nil, []sftpclient.Entry{{Name: "local.txt"}})
	view.busy = true
	view.status = fmt.Sprintf(state.messages.SFTPDeletingFmt, "notes.txt")

	var canvas gfx.Canvas
	w.paint(&canvas, gfx.Size{Width: 1200, Height: 800})
	if _, animating := canvas.NextFrame(); !animating {
		t.Fatal("the deleting status line does not animate a spinner")
	}
	if !canvasHasText(&canvas, view.status) {
		t.Fatal("the deleting status line does not name the entry")
	}
}

package workbench

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestFileServerWindow_KeepAliveOnCloseAndLogs(t *testing.T) {
	dir := t.TempDir()
	firmwarePath := filepath.Join(dir, "switch-v2.bin")
	if err := os.WriteFile(firmwarePath, []byte("firmware-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	var copied string
	opts := testOptions(t)
	opts.SetClipboardText = func(text string) error { copied = text; return nil }
	state := newTestState(t, opts)
	t.Cleanup(func() { state.Close() })

	state.httpFile.host = "127.0.0.1"
	state.httpFile.root = dir
	state.httpFile.port = 18923
	state.tftpFile.host = "127.0.0.1"
	state.tftpFile.root = dir

	// Headless fallback (OpenContentWindow == nil) still switches to embedded sectionHTTPFile.
	state.click(hitForkFileServer, false)
	if state.activeSection != sectionHTTPFile {
		t.Fatalf("expected fallback to sectionHTTPFile, got %v", state.activeSection)
	}

	// Simulate standalone window presenter bound to owner.
	w := &fileServerWindow{owner: state}
	state.fileServerWindow = w
	w.refreshFiles(true)

	if len(w.files) != 1 || w.files[0].Name != "switch-v2.bin" {
		t.Fatalf("expected 1 file in listing, got %+v", w.files)
	}

	// Start HTTP server via standalone window action.
	state.httpFileSyncFields()
	w.act(hitHTTPFileStart)
	if !state.httpFileRunning() {
		t.Fatalf("expected HTTP server running, notice=%q", state.httpFile.notice)
	}

	// Toolbar button should report active style while server is running.
	tool := state.windowDockTool(toolbarSpec{key: "file-server", id: hitForkFileServer, icon: iconHTTPFile})
	if tool.style != iconButtonActive {
		t.Fatalf("expected toolbar button active while server is running, got %v", tool.style)
	}

	// Copy HTTP URL for the file.
	w.act(hitFileServerFileCopies.At(0))
	if !strings.HasSuffix(copied, "/switch-v2.bin") || !strings.HasPrefix(copied, "http://") {
		t.Fatalf("unexpected HTTP copy payload: %q", copied)
	}

	// Switch to TFTP tab and verify copy command format.
	w.act(hitFileServerTabTFTP)
	w.act(hitFileServerFileCopies.At(0))
	if !strings.HasPrefix(copied, "tftp ") || !strings.HasSuffix(copied, " get switch-v2.bin") {
		t.Fatalf("unexpected TFTP copy payload: %q", copied)
	}

	// Paint standalone window layout to verify no panics in UI declaration.
	var canvas gfx.Canvas
	w.paint(&canvas, gfx.Size{Width: 960, Height: 680})

	// Close standalone window: HTTP server MUST stay alive in background.
	w.dispose()
	if state.fileServerWindow != nil {
		t.Fatalf("expected fileServerWindow cleared on dispose")
	}
	if !state.httpFileRunning() {
		t.Fatalf("expected HTTP server to stay alive after closing standalone window")
	}

	// Perform a real HTTP GET against the background server and verify live log capture.
	resp, err := http.Get("http://127.0.0.1:18923/switch-v2.bin")
	if err != nil {
		t.Fatalf("HTTP GET failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	logs := state.fileServerLog.snapshot()
	if len(logs) == 0 {
		t.Fatalf("expected at least 1 transfer log entry")
	}
	last := logs[len(logs)-1]
	if last.Proto != "HTTP" || last.Op != "GET" || last.Path != "/switch-v2.bin" || last.Err != "" {
		t.Fatalf("unexpected log entry: %+v", last)
	}

	// Closing main workbench stops the background server.
	state.Close()
	if state.httpFileRunning() {
		t.Fatalf("expected HTTP server stopped after workbench Close")
	}
}

package workbench

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"motty/internal/httpfile"
	"motty/internal/tftpfile"
)

const (
	fileServerWinWidth     = 960
	fileServerWinHeight    = 680
	fileServerWinMinWidth  = 760
	fileServerWinMinHeight = 520
	fileServerLogCap       = 200
)

var fileServerWindowPageSeq atomic.Uint32

var fileServerWinHits = tree.Feature("file-server-window")

var (
	hitForkFileServer       = tree.ID(fileServerWinHits, "open-window")
	hitFileServerOpenDir    = tree.ID(fileServerWinHits, "open-folder")
	hitFileServerRefresh    = tree.ID(fileServerWinHits, "refresh-files")
	hitFileServerClearLog   = tree.ID(fileServerWinHits, "clear-log")
	hitFileServerFileCopies = tree.Sub(fileServerWinHits, tree.Name("copy-file"))
)

// fileServerLogEntry is one completed HTTP or TFTP transfer event shown in the
// live transfer log panel of the standalone File Server window.
type fileServerLogEntry struct {
	Time   time.Time
	Proto  string // "HTTP" or "TFTP"
	Client string
	Op     string
	Path   string
	Bytes  int64
	Err    string
}

type fileServerLogBuffer struct {
	mu      sync.Mutex
	entries []fileServerLogEntry
}

func (b *fileServerLogBuffer) append(entry fileServerLogEntry) {
	b.mu.Lock()
	if len(b.entries) >= fileServerLogCap {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = entry
	} else {
		b.entries = append(b.entries, entry)
	}
	b.mu.Unlock()
}

func (b *fileServerLogBuffer) snapshot() []fileServerLogEntry {
	b.mu.Lock()
	out := append([]fileServerLogEntry(nil), b.entries...)
	b.mu.Unlock()
	return out
}

func (b *fileServerLogBuffer) clear() {
	b.mu.Lock()
	b.entries = nil
	b.mu.Unlock()
}

type fileServerDirEntry struct {
	Name    string
	IsDir   bool
	Size    int64
	ModTime time.Time
}

// fileServerWindow is a standalone native ContentWindow parasitic on the Motty
// process. Closing it destroys only the UI window and leaves running HTTP/TFTP
// servers alive in the background.
type fileServerWindow struct {
	owner  *State
	window *app.ContentWindow
	page   *ui.Page
	root   string
	closed bool

	// Directory listing cache for the currently active protocol root.
	listedRoot string
	listedAt   time.Time
	files      []fileServerDirEntry
	listErr    string
	copyNotice string

	filesList   ui.ListState
	logList     ui.ListState
	logSnapshot []fileServerLogEntry
}

// fileServerAnyRunning reports whether either HTTP or TFTP server is active.
func (state *State) fileServerAnyRunning() bool {
	return state.httpFileRunning() || state.tftpFileRunning()
}

// openFileServerWindow opens or focuses the process-wide standalone File Server
// window. When OpenContentWindow is unavailable (e.g., headless unit tests), it
// falls back to the embedded sectionHTTPFile page.
func (state *State) openFileServerWindow() {
	if state.options.OpenContentWindow == nil {
		if session, ok := state.sessionByIDPointer(state.activeSessionID); ok {
			state.releaseIdleSFTP(session)
		}
		state.clearBroadcast()
		state.activeSection = sectionHTTPFile
		state.httpFileEntered()
		state.save()
		return
	}

	// Single-instance check across all workbench windows in the process.
	owners := []*State{state}
	if group := state.options.Group; group != nil {
		group.mu.Lock()
		owners = append(owners, group.members...)
		group.mu.Unlock()
	}
	for _, owner := range owners {
		if owner != nil && owner.fileServerWindow != nil && !owner.fileServerWindow.closed {
			w := owner.fileServerWindow
			w.refreshFiles(true)
			if w.window != nil {
				w.window.Show()
				w.window.Invalidate()
			}
			return
		}
	}

	state.httpFileEntered()
	w := &fileServerWindow{owner: state}
	w.refreshFiles(true)

	window, err := state.options.OpenContentWindow(w.config(), nil)
	if err != nil {
		w.dispose()
		return
	}
	w.window = window
	if w.closed || window.Closed() {
		w.close()
		return
	}
	state.fileServerWindow = w
}

func (w *fileServerWindow) pageRoot() string {
	if w.root == "" {
		w.root = fmt.Sprintf("file-server-window-%d", fileServerWindowPageSeq.Add(1))
	}
	return w.root
}

func (w *fileServerWindow) config() app.Config {
	owner := w.owner
	base := app.Config{
		Title:          owner.messages.Fork.FileServerWindowTitle,
		Icon:           AppIcon(),
		Width:          fileServerWinWidth,
		Height:         fileServerWinHeight,
		MinWidth:       fileServerWinMinWidth,
		MinHeight:      fileServerWinMinHeight,
		Tree:           &tree,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: TitlebarHeight,
		ClearColor:     windowClearColor(owner.pal.workspace),
		WindowBorderColor: func() app.Color {
			return windowClearColor(w.owner.pal.workspace)
		},
		Paint:    w.paint,
		OnKey:    w.key,
		OnClosed: w.dispose,
	}
	config := desktop.Configure(w.windowPage(), base)
	config.Paint = w.paint
	config.OnScroll = w.scroll
	return config
}

func (w *fileServerWindow) windowPage() *ui.Page {
	if w.page == nil {
		w.page = ui.NewPage(ui.PageConfig{
			Tree:     &tree,
			Root:     w.pageRoot(),
			Theme:    &w.owner.theme,
			EditMenu: &w.owner.editMenu,
			View:     w.declareWindow,
		})
	}
	return w.page
}

// dispose releases only the UI window; running HTTP/TFTP servers stay alive in
// the background until Motty exits.
func (w *fileServerWindow) dispose() {
	if w.closed {
		return
	}
	w.closed = true
	if w.owner != nil && w.owner.fileServerWindow == w {
		w.owner.fileServerWindow = nil
		if w.owner.options.Invalidate != nil {
			w.owner.options.Invalidate()
		}
	}
}

func (w *fileServerWindow) close() {
	w.dispose()
	if w.window != nil {
		w.window.Close()
	}
}

func (state *State) closeFileServerWindow() {
	if state.fileServerWindow != nil {
		state.fileServerWindow.close()
	}
}

func (state *State) invalidateFileServerWindow() {
	if w := state.fileServerWindow; w != nil && !w.closed && w.window != nil {
		w.window.Invalidate()
	}
}

func (state *State) onHTTPFileEvent(ev httpfile.Event) {
	state.fileServerLog.append(fileServerLogEntry{
		Time:   ev.Time,
		Proto:  "HTTP",
		Client: ev.Client,
		Op:     ev.Op,
		Path:   ev.Path,
		Bytes:  ev.Bytes,
		Err:    ev.Err,
	})
	state.notifyFileServerWindowUpdate(ev.Op == "PUT" || ev.Op == "POST" || ev.Op == "DELETE")
}

func (state *State) onTFTPFileEvent(ev tftpfile.Event) {
	state.fileServerLog.append(fileServerLogEntry{
		Time:   ev.Time,
		Proto:  "TFTP",
		Client: ev.Client,
		Op:     ev.Op,
		Path:   ev.Path,
		Bytes:  ev.Bytes,
		Err:    ev.Err,
	})
	state.notifyFileServerWindowUpdate(ev.Op == "WRQ")
}

func (state *State) notifyFileServerWindowUpdate(refreshDir bool) {
	w := state.fileServerWindow
	if w == nil || w.closed || w.window == nil {
		return
	}
	if w.owner == nil || w.owner.options.Post == nil {
		return
	}
	w.owner.options.Post(func() {
		if w.closed {
			return
		}
		if refreshDir {
			w.refreshFiles(true)
		}
		w.window.Invalidate()
	})
}

func (w *fileServerWindow) activeRoot() string {
	if w.owner.fileServerModeTFTP {
		return strings.TrimSpace(w.owner.tftpFile.root)
	}
	return strings.TrimSpace(w.owner.httpFile.root)
}

func (w *fileServerWindow) refreshFiles(force bool) {
	root := w.activeRoot()
	if !force && root == w.listedRoot && time.Since(w.listedAt) < 3*time.Second {
		return
	}
	w.listedRoot = root
	w.listedAt = time.Now()
	w.files = nil
	w.listErr = ""
	if root == "" {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		w.listErr = err.Error()
		return
	}
	out := make([]fileServerDirEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".motty-tftp-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, fileServerDirEntry{
			Name:    name,
			IsDir:   entry.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	w.files = out
}

// fileCopyPayload returns the HTTP download URL or TFTP device command for a
// file in the shared root directory.
func (w *fileServerWindow) fileCopyPayload(name string) string {
	if w.owner.fileServerModeTFTP {
		snap := w.owner.tftpFileSnapshot()
		addr := tftpPrimaryAddress(snap.Addresses)
		if addr == "" {
			port := w.owner.tftpFile.port
			if port == 0 {
				port = tftpfile.DefaultPort
			}
			addr = tftpPrimaryAddress(tftpfile.Addresses(port))
		}
		ip := tftpHostOnly(addr)
		if ip == "" {
			ip = "127.0.0.1"
		}
		return fmt.Sprintf("tftp %s get %s", ip, name)
	}
	snap := w.owner.httpFileSnapshot()
	base := httpFilePrimaryAddress(snap.Addresses)
	if base == "" {
		port := w.owner.httpFile.port
		if port == 0 {
			port = httpfile.DefaultPort
		}
		base = httpFilePrimaryAddress(httpfile.Addresses(port))
		if base == "" {
			base = fmt.Sprintf("http://127.0.0.1:%d", port)
		}
	}
	return strings.TrimRight(base, "/") + "/" + url.PathEscape(name)
}

func (w *fileServerWindow) paint(canvas *gfx.Canvas, size gfx.Size) {
	if w.closed {
		return
	}
	w.refreshFiles(false)
	w.windowPage().Paint(canvas, size)
}

func (w *fileServerWindow) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	return w.windowPage().RouteWheel(event)
}

func (w *fileServerWindow) key(event gfx.KeyEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if event.Release || event.Repeat {
		return gfx.EventResult{}
	}
	if event.Key == gfx.KeyEnter {
		switch event.Target {
		case hitHTTPFilePort:
			w.owner.startHTTPServer()
			w.invalidateBoth()
			return gfx.EventResult{Handled: true, Repaint: true}
		case hitTFTPPort:
			w.owner.startTFTPServer()
			w.invalidateBoth()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

func (w *fileServerWindow) invalidateBoth() {
	if w.window != nil {
		w.window.Invalidate()
	}
	if w.owner != nil && w.owner.options.Invalidate != nil {
		w.owner.options.Invalidate()
	}
}

func (w *fileServerWindow) act(id gfx.ID) {
	if w.closed {
		return
	}
	w.copyNotice = ""
	switch id {
	case hitFileServerTabHTTP:
		w.owner.fileServerModeTFTP = false
		w.refreshFiles(true)
	case hitFileServerTabTFTP:
		w.owner.fileServerModeTFTP = true
		w.refreshFiles(true)
	case hitHTTPFileStart:
		w.owner.startHTTPServer()
		w.refreshFiles(true)
	case hitHTTPFileStop:
		w.owner.stopHTTPServer()
	case hitHTTPFileCopy:
		w.owner.httpFileCopyAddress()
	case hitHTTPFileOpen:
		w.owner.httpFileOpenAddress()
	case hitHTTPFileBrowse:
		w.owner.httpFileBrowse()
		w.refreshFiles(true)
	case hitTFTPStart:
		w.owner.startTFTPServer()
		w.refreshFiles(true)
	case hitTFTPStop:
		w.owner.stopTFTPServer()
	case hitTFTPCopyCmd:
		w.owner.tftpFileCopyCommand()
	case hitTFTPBrowse:
		w.owner.tftpFileBrowse()
		w.refreshFiles(true)
	case hitFileServerOpenDir:
		if root := w.activeRoot(); root != "" && w.owner.options.OpenURL != nil {
			if abs, err := filepath.Abs(root); err == nil {
				_ = w.owner.options.OpenURL(abs)
			}
		}
	case hitFileServerRefresh:
		w.refreshFiles(true)
	case hitFileServerClearLog:
		w.owner.fileServerLog.clear()
	default:
		if id.Scope() == hitFileServerFileCopies {
			idx := item(id)
			if idx >= 0 && idx < len(w.files) {
				payload := w.fileCopyPayload(w.files[idx].Name)
				if w.owner.options.SetClipboardText != nil {
					_ = w.owner.options.SetClipboardText(payload)
				}
				w.copyNotice = fmt.Sprintf(w.owner.messages.Fork.FileServerCopiedItemFmt, payload)
			}
		}
	}
	w.invalidateBoth()
}

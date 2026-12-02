package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/httpfile"
)

// httpFileState is the HTTP file-server page's half of the window: what is
// shared, the switches a visitor's rights hang on, and the server they run.
// The root, the port and the switches survive a restart; everything else is
// view state of one window.
type httpFileState struct {
	root string
	port uint16
	// host pins the listener to one address; "" is every interface. Production
	// leaves it empty — the share faces the network — and the tests pin the
	// loopback, so a fresh test binary never asks the firewall for a pass.
	host         string
	allowUpload  bool
	allowDelete  bool
	allowListing bool

	// The two fields the page declares, each bound to an editor the state
	// keeps, so a start can read them and a restore can fill them.
	dirEditor  text.Editor
	portEditor text.Editor
	dirField   ui.Field
	portField  ui.Field
	dirBound   bool
	portBound  bool
	// fieldsSynced says the two editors hold the stored choices of this visit;
	// entering the page and a start both ask for a sync again.
	fieldsSynced bool

	// notice is what the last action reported, and noticeBad whether it was a
	// failure.
	notice    string
	noticeBad bool

	// server is made on first use and keeps the listener across repaints.
	// stopping says a stop is running in the background: Stop waits for the
	// requests in flight, and while it waits neither another stop nor a start
	// on the same server makes sense.
	server   *httpfile.Server
	serverMu sync.Mutex
	stopping bool
	// newErr is why no server could be made from the stored configuration;
	// the page's status line shows it instead of a bare "stopped".
	newErr error
}

// defaultHTTPFileRoot is where a fresh window points the shared folder: the
// user's home directory, so the first start has something real to share.
func defaultHTTPFileRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return home
}

// httpFileServer returns the page's server, making it on first use. The wake
// function lets a background change ask the window to repaint; this server has
// none, so it is only there for a future that does.
func (state *State) httpFileServer() *httpfile.Server {
	state.httpFile.serverMu.Lock()
	defer state.httpFile.serverMu.Unlock()
	if state.httpFile.server == nil {
		state.httpFile.server, state.httpFile.newErr = httpfile.New(state.httpFileConfig())
	}
	return state.httpFile.server
}

// httpFileNewError is why no server exists yet — a stored configuration that
// cannot describe one, an empty root say — or nil once a server is made.
func (state *State) httpFileNewError() error {
	state.httpFile.serverMu.Lock()
	defer state.httpFile.serverMu.Unlock()
	if state.httpFile.server != nil {
		return nil
	}
	return state.httpFile.newErr
}

// httpFileConfig is the configuration the page's current choices describe.
func (state *State) httpFileConfig() httpfile.Config {
	return httpfile.Config{
		Root:         state.httpFile.root,
		Port:         state.httpFile.port,
		Host:         state.httpFile.host,
		AllowUpload:  state.httpFile.allowUpload,
		AllowDelete:  state.httpFile.allowDelete,
		AllowListing: state.httpFile.allowListing,
		// fork: stream transfer events to the standalone File Server window log.
		OnEvent: state.onHTTPFileEvent,
	}
}

// httpFileRunning reports whether the listener is up. The server is the truth;
// this is what a paint reads.
func (state *State) httpFileRunning() bool {
	server := state.httpFileServer()
	return server != nil && server.Running()
}

// httpFileSnapshot is the server's state and counters, or a zero snapshot when
// no server has been made yet.
func (state *State) httpFileSnapshot() httpfile.Snapshot {
	server := state.httpFileServer()
	if server == nil {
		return httpfile.Snapshot{}
	}
	return server.Snapshot()
}

// httpFilePortValue reads the port field. An empty field means the default.
func (state *State) httpFilePortValue() (uint16, bool) {
	value := strings.TrimSpace(state.httpFile.portEditor.String())
	if value == "" {
		return httpfile.DefaultPort, true
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return uint16(port), true
}

// httpFileRootValue reads the directory field, or the stored root when the
// field is empty.
func (state *State) httpFileRootValue() string {
	value := strings.TrimSpace(state.httpFile.dirEditor.String())
	if value == "" {
		return state.httpFile.root
	}
	return value
}

// startHTTPServer takes the choices on the page and brings the listener up.
// The fields are read first, so a typo is reported before anything changes.
func (state *State) startHTTPServer() {
	port, ok := state.httpFilePortValue()
	if !ok {
		state.httpFileNotice(state.messages.HTTPFile.InvalidPort, true)
		return
	}
	root := state.httpFileRootValue()
	if root == "" {
		state.httpFileNotice(state.messages.HTTPFile.InvalidRoot, true)
		return
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		state.httpFileNotice(state.messages.HTTPFile.InvalidRoot, true)
		return
	}
	state.httpFile.root = root
	state.httpFile.port = port
	state.httpFileNotice("", false)
	server := state.httpFileServer()
	state.httpFile.serverMu.Lock()
	stopping := state.httpFile.stopping
	state.httpFile.serverMu.Unlock()
	if stopping {
		state.httpFileNotice(state.messages.HTTPFile.Stopping, true)
		return
	}
	if server != nil && server.Running() {
		// A server that is already up is stopped first: its root or port may
		// be exactly what changed. Stop waits for the requests in flight —
		// work for the background, not for the window thread — and the start
		// continues on the window loop once the listener is free.
		state.httpFile.serverMu.Lock()
		state.httpFile.stopping = true
		state.httpFile.serverMu.Unlock()
		state.httpFileNotice(state.messages.HTTPFile.Stopping, false)
		go func() {
			err := server.Stop()
			state.aiPost(func(state *State) {
				state.httpFile.serverMu.Lock()
				state.httpFile.stopping = false
				state.httpFile.serverMu.Unlock()
				if err != nil {
					state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.StartFailedFmt, err), true)
					return
				}
				state.startHTTPServer()
			})
		}()
		return
	}
	state.httpFile.serverMu.Lock()
	state.httpFile.server, err = httpfile.New(state.httpFileConfig())
	state.httpFile.serverMu.Unlock()
	if err != nil {
		state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.StartFailedFmt, err), true)
		return
	}
	if err := state.httpFile.server.Start(); err != nil {
		state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.StartFailedFmt, httpFileError(err)), true)
		return
	}
	state.httpFile.fieldsSynced = false
	state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.StartedFmt, httpFilePrimaryAddress(state.httpFileSnapshot().Addresses)), false)
	state.save()
}

// stopHTTPServer closes the listener and keeps the choices for the next start.
// Stop waits for the requests in flight, up to five seconds, and a visitor
// mid-download would hold the window thread that long — so the wait happens in
// the background, and the answer comes back through the window loop.
func (state *State) stopHTTPServer() {
	server := state.httpFileServer()
	if server == nil || !server.Running() {
		return
	}
	state.httpFile.serverMu.Lock()
	if state.httpFile.stopping {
		state.httpFile.serverMu.Unlock()
		return
	}
	state.httpFile.stopping = true
	state.httpFile.serverMu.Unlock()
	state.httpFileNotice(state.messages.HTTPFile.Stopping, false)
	go func() {
		err := server.Stop()
		state.aiPost(func(state *State) {
			state.httpFile.serverMu.Lock()
			state.httpFile.stopping = false
			state.httpFile.serverMu.Unlock()
			if err != nil {
				state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.StopFailedFmt, err), true)
				return
			}
			state.httpFileNotice(state.messages.HTTPFile.Stopped, false)
			state.save()
		})
	}()
}

// httpFileApplySwitches pushes the page's switches into the running server, so
// an upload, delete or listing switch takes effect without a restart.
func (state *State) httpFileApplySwitches() {
	server := state.httpFileServer()
	if server != nil && server.Running() {
		server.SetSwitches(state.httpFile.allowUpload, state.httpFile.allowDelete, state.httpFile.allowListing)
	}
	state.save()
}

// httpFilePrimaryAddress is the address to show first: loopback when that is
// all there is, otherwise the first address of a real interface. It reads the
// addresses a snapshot already carries — the walk behind them is the run's
// cache, taken once on Start and refreshed when the interfaces change, so a
// repaint of the page never pays for it again.
func httpFilePrimaryAddress(addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}
	for _, address := range addresses {
		if !strings.HasPrefix(address, "http://127.0.0.1") {
			return address
		}
	}
	return addresses[0]
}

// httpFileCopyAddress puts the primary address on the clipboard.
func (state *State) httpFileCopyAddress() {
	address := httpFilePrimaryAddress(state.httpFileSnapshot().Addresses)
	if address == "" {
		return
	}
	if err := state.options.SetClipboardText(address); err != nil {
		state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.OpenFailedFmt, err), true)
		return
	}
	state.httpFileNotice(state.messages.HTTPFile.AddressCopied, false)
}

// httpFileOpenAddress opens the primary address in the system browser.
func (state *State) httpFileOpenAddress() {
	address := httpFilePrimaryAddress(state.httpFileSnapshot().Addresses)
	if address == "" {
		return
	}
	if err := state.options.OpenURL(address); err != nil {
		state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.OpenFailedFmt, err), true)
	}
}

// httpFileBrowse asks the system for a directory to share.
func (state *State) httpFileBrowse() {
	chosen, err := state.options.OpenDirectory(app.OpenDirectoryOptions{Title: state.messages.HTTPFile.DirectoryLabel})
	if err != nil {
		state.httpFileNotice(fmt.Sprintf(state.messages.HTTPFile.BrowseFailedFmt, err), true)
		return
	}
	if chosen == "" {
		return
	}
	state.httpFileNotice("", false)
	state.httpFile.dirEditor = text.Editor{}
	state.httpFile.dirEditor.Insert(filepath.Clean(chosen))
}

// httpFileNotice records what the last action reported.
func (state *State) httpFileNotice(text string, bad bool) {
	state.httpFile.notice, state.httpFile.noticeBad = text, bad
}

// httpFileError turns a listener failure into something a user can act on: a
// port already taken is the one they will hit, and its wording names the port.
func httpFileError(err error) error {
	var opErr *os.SyscallError
	if errors.As(err, &opErr) {
		return fmt.Errorf("%s (%s)", opErr.Err, opErr.Syscall)
	}
	return err
}

// closeHTTPServer stops the listener when the window closes. The choices stay
// in the saved state; the next run starts from them again.
func (state *State) closeHTTPServer() {
	state.httpFile.serverMu.Lock()
	server := state.httpFile.server
	state.httpFile.server = nil
	state.httpFile.serverMu.Unlock()
	if server != nil && server.Running() {
		server.Stop()
	}
}

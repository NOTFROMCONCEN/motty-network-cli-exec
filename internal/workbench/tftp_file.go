package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/httpfile"
	"motty/internal/i18n"
	"motty/internal/tftpfile"
)

var tftpFileHits = tree.Feature("tftp-file")

var (
	hitFileServerTabHTTP = tree.ID(tftpFileHits, "tab-http")
	hitFileServerTabTFTP = tree.ID(tftpFileHits, "tab-tftp")
	hitTFTPStart         = tree.ID(tftpFileHits, "start")
	hitTFTPStop          = tree.ID(tftpFileHits, "stop")
	hitTFTPCopyCmd       = tree.ID(tftpFileHits, "copy-cmd")
	hitTFTPBrowse        = tree.ID(tftpFileHits, "browse")
	hitTFTPDir           = tree.ID(tftpFileHits, "directory")
	hitTFTPPort          = tree.ID(tftpFileHits, "port")
)

type tftpFileState struct {
	root        string
	port        uint16
	host        string // non-empty only in tests (127.0.0.1) to avoid firewall prompts
	allowUpload bool

	dirEditor    text.Editor
	portEditor   text.Editor
	dirField     ui.Field
	portField    ui.Field
	dirBound     bool
	portBound    bool
	fieldsSynced bool

	notice    string
	noticeBad bool

	server   *tftpfile.Server
	serverMu sync.Mutex
	stopping bool
	newErr   error
}

func (state *State) tftpFileEntered() {
	state.tftpFile.fieldsSynced = false
	state.tftpFile.notice, state.tftpFile.noticeBad = "", false
}

func (state *State) tftpFileSyncFields() {
	view := &state.tftpFile
	if view.fieldsSynced {
		return
	}
	view.fieldsSynced = true
	view.dirEditor = text.Editor{}
	if view.root != "" {
		view.dirEditor.Insert(view.root)
	}
	view.portEditor = text.Editor{}
	if view.port != 0 {
		view.portEditor.Insert(strconv.Itoa(int(view.port)))
	}
}

func (state *State) tftpFileServer() *tftpfile.Server {
	state.tftpFile.serverMu.Lock()
	defer state.tftpFile.serverMu.Unlock()
	if state.tftpFile.server == nil {
		state.tftpFile.server, state.tftpFile.newErr = tftpfile.New(state.tftpFileConfig())
	}
	return state.tftpFile.server
}

func (state *State) tftpFileNewError() error {
	state.tftpFile.serverMu.Lock()
	defer state.tftpFile.serverMu.Unlock()
	if state.tftpFile.server != nil {
		return nil
	}
	return state.tftpFile.newErr
}

func (state *State) tftpFileConfig() tftpfile.Config {
	return tftpfile.Config{
		Root:        state.tftpFile.root,
		Port:        state.tftpFile.port,
		Host:        state.tftpFile.host,
		AllowUpload: state.tftpFile.allowUpload,
		// fork: stream transfer events to the standalone File Server window log.
		OnEvent: state.onTFTPFileEvent,
	}
}

func (state *State) tftpFileRunning() bool {
	server := state.tftpFileServer()
	return server != nil && server.Running()
}

func (state *State) tftpFileSnapshot() tftpfile.Snapshot {
	server := state.tftpFileServer()
	if server == nil {
		return tftpfile.Snapshot{}
	}
	return server.Snapshot()
}

func (state *State) tftpFilePortValue() (uint16, bool) {
	value := strings.TrimSpace(state.tftpFile.portEditor.String())
	if value == "" {
		return tftpfile.DefaultPort, true
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return uint16(port), true
}

func (state *State) tftpFileRootValue() string {
	value := strings.TrimSpace(state.tftpFile.dirEditor.String())
	if value == "" {
		return state.tftpFile.root
	}
	return value
}

func (state *State) startTFTPServer() {
	f := state.messages.Fork
	m := state.messages.HTTPFile
	port, ok := state.tftpFilePortValue()
	if !ok {
		state.tftpFileNotice(m.InvalidPort, true)
		return
	}
	root := state.tftpFileRootValue()
	if root == "" {
		state.tftpFileNotice(m.InvalidRoot, true)
		return
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		state.tftpFileNotice(m.InvalidRoot, true)
		return
	}
	state.tftpFile.root = root
	state.tftpFile.port = port
	state.tftpFileNotice("", false)

	server := state.tftpFileServer()
	state.tftpFile.serverMu.Lock()
	stopping := state.tftpFile.stopping
	state.tftpFile.serverMu.Unlock()
	if stopping {
		state.tftpFileNotice(f.TFTPStopping, true)
		return
	}
	if server != nil && server.Running() {
		state.tftpFile.serverMu.Lock()
		state.tftpFile.stopping = true
		state.tftpFile.serverMu.Unlock()
		state.tftpFileNotice(f.TFTPStopping, false)
		go func() {
			err := server.Stop()
			state.aiPost(func(state *State) {
				state.tftpFile.serverMu.Lock()
				state.tftpFile.stopping = false
				state.tftpFile.serverMu.Unlock()
				if err != nil {
					state.tftpFileNotice(fmt.Sprintf(state.messages.Fork.TFTPStartFailedFmt, err), true)
					return
				}
				state.startTFTPServer()
			})
		}()
		return
	}

	state.tftpFile.serverMu.Lock()
	state.tftpFile.server, err = tftpfile.New(state.tftpFileConfig())
	state.tftpFile.serverMu.Unlock()
	if err != nil {
		state.tftpFileNotice(fmt.Sprintf(f.TFTPStartFailedFmt, err), true)
		return
	}
	if err := state.tftpFile.server.Start(); err != nil {
		state.tftpFileNotice(fmt.Sprintf(f.TFTPStartFailedFmt, httpFileError(err)), true)
		return
	}
	state.tftpFile.fieldsSynced = false
	state.tftpFileNotice(fmt.Sprintf(f.TFTPStartedFmt, tftpPrimaryAddress(state.tftpFileSnapshot().Addresses)), false)
	state.save()
}

func (state *State) stopTFTPServer() {
	server := state.tftpFileServer()
	if server == nil || !server.Running() {
		return
	}
	state.tftpFile.serverMu.Lock()
	if state.tftpFile.stopping {
		state.tftpFile.serverMu.Unlock()
		return
	}
	state.tftpFile.stopping = true
	state.tftpFile.serverMu.Unlock()
	state.tftpFileNotice(state.messages.Fork.TFTPStopping, false)
	go func() {
		err := server.Stop()
		state.aiPost(func(state *State) {
			state.tftpFile.serverMu.Lock()
			state.tftpFile.stopping = false
			state.tftpFile.serverMu.Unlock()
			if err != nil {
				state.tftpFileNotice(fmt.Sprintf(state.messages.Fork.TFTPStopFailedFmt, err), true)
				return
			}
			state.tftpFileNotice(state.messages.Fork.TFTPStopped, false)
			state.save()
		})
	}()
}

func (state *State) tftpFileApplySwitches() {
	if server := state.tftpFileServer(); server != nil && server.Running() {
		server.SetAllowUpload(state.tftpFile.allowUpload)
	}
	state.save()
}

func tftpPrimaryAddress(addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}
	for _, address := range addresses {
		if !strings.HasPrefix(address, "127.0.0.1:") {
			return address
		}
	}
	return addresses[0]
}

func tftpHostOnly(addr string) string {
	host, _, ok := strings.Cut(addr, ":")
	if ok && host != "" {
		return host
	}
	return addr
}

func (state *State) tftpFileCopyCommand() {
	addr := tftpPrimaryAddress(state.tftpFileSnapshot().Addresses)
	if addr == "" {
		return
	}
	ip := tftpHostOnly(addr)
	cmd := fmt.Sprintf("tftp %s get <filename>", ip)
	if err := state.options.SetClipboardText(cmd); err != nil {
		state.tftpFileNotice(err.Error(), true)
		return
	}
	state.tftpFileNotice(state.messages.Fork.TFTPCopiedCommand, false)
}

func (state *State) tftpFileBrowse() {
	chosen, err := state.options.OpenDirectory(app.OpenDirectoryOptions{Title: state.messages.HTTPFile.DirectoryLabel})
	if err != nil {
		state.tftpFileNotice(fmt.Sprintf(state.messages.HTTPFile.BrowseFailedFmt, err), true)
		return
	}
	if chosen == "" {
		return
	}
	state.tftpFileNotice("", false)
	state.tftpFile.dirEditor = text.Editor{}
	state.tftpFile.dirEditor.Insert(filepath.Clean(chosen))
}

func (state *State) tftpFileNotice(msg string, bad bool) {
	state.tftpFile.notice, state.tftpFile.noticeBad = msg, bad
}

func (state *State) closeTFTPServer() {
	state.tftpFile.serverMu.Lock()
	server := state.tftpFile.server
	state.tftpFile.server = nil
	state.tftpFile.serverMu.Unlock()
	if server != nil && server.Running() {
		_ = server.Stop()
	}
}

func (state *State) declareFileServerProtocolTabs(c ui.C) {
	f := state.messages.Fork
	ui.Row(c).Height(32).Gap(8).MarginSides(0, 0, 8, 0).Items(ui.Center).Children(func() {
		state.declareButtonSized(c, hitFileServerTabHTTP, f.FileServerTabHTTP, iconFolderOpen, !state.fileServerModeTFTP, false, true, toolbarFont, false).
			Height(30).Shrink(0)
		state.declareButtonSized(c, hitFileServerTabTFTP, f.FileServerTabTFTP, iconDownload, state.fileServerModeTFTP, false, true, toolbarFont, false).
			Height(30).Shrink(0)
	})
}

func (state *State) declareTFTPServerBody(c ui.C) {
	m, f, pal := state.messages.HTTPFile, state.messages.Fork, state.pal
	view := &state.tftpFile
	state.tftpFileSyncFields()
	snapshot := state.tftpFileSnapshot()
	running := snapshot.Running

	if !view.dirBound {
		view.dirField.Bind(&view.dirEditor)
		view.dirBound = true
	}
	if !view.portBound {
		view.portField.Bind(&view.portEditor)
		view.portBound = true
	}

	// Header
	ui.Row(c).MinHeight(56).Gap(10).MarginSides(0, 0, 12, 0).Items(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).MarginSides(2, 0, 0, 0).Children(func() {
			ui.Text(c, f.TFTPTitle).FontSize(18).Weight(gfx.WeightSemibold).Color(pal.text).Ellipsis()
			ui.Paragraph(c, f.TFTPDescription, 2).FontSize(metrics.FontSizeS).Color(pal.muted).LineHeight(19)
		})
		if running {
			state.declareButtonSized(c, hitTFTPStop, f.TFTPStop, iconStop, false, true, true, toolbarFont, false).
				Height(toolbarHeight).Shrink(0)
		} else {
			state.declareButtonSized(c, hitTFTPStart, f.TFTPStart, iconPlay, true, false, true, toolbarFont, false).
				Height(toolbarHeight).Shrink(0)
		}
	})

	// Status card
	state.declareTFTPStatusCard(c, m, f, pal, snapshot, running)
	// Settings card
	state.declareTFTPSettingsCard(c, m, f, pal, running)

	if running {
		c.Canvas().RequestFrameIn(time.Second)
	}
}

func (state *State) declareTFTPStatusCard(c ui.C, m i18n.HTTPFileMessages, f i18n.ForkMessages, pal *palette, snapshot tftpfile.Snapshot, running bool) {
	view := &state.tftpFile
	ui.Column(c).FillWidth().Gap(10).MarginSides(0, 0, 12, 0).PadSides(14, 16, 14, 16).
		Radius(radius.popup).Background(pal.surface).Children(func() {
		ui.Row(c).Height(22).Gap(8).Items(ui.Center).Children(func() {
			dot, stateText := pal.faint, m.StatusStopped
			if running {
				dot, stateText = pal.success, m.StatusRunning
			} else if err := state.tftpFileNewError(); err != nil {
				stateText = err.Error()
			}
			ui.Text(c, "●").FontSize(13).Color(dot)
			ui.Text(c, stateText).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Spacer(c).Grow(1)
			if running && !snapshot.StartedAt.IsZero() {
				ui.Text(c, fmt.Sprintf(m.SinceFmt, snapshot.StartedAt.Format("15:04:05"))).
					FontSize(metrics.FontSizeS).Color(pal.faint)
			}
		})

		ui.Row(c).Height(36).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, m.AddressLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			address := tftpPrimaryAddress(snapshot.Addresses)
			if address == "" {
				address = "—"
			}
			ui.Text(c, address).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(pal.text).
				MonoFace(state.terminalFontFace).Grow(1).Ellipsis()
			if running {
				state.declareButtonSized(c, hitTFTPCopyCmd, f.TFTPCopyCommand, iconCopy, false, false, true, toolbarFont, false).
					Height(32).Shrink(0)
			}
		})

		if running {
			address := tftpPrimaryAddress(snapshot.Addresses)
			if address != "" {
				ui.Text(c, fmt.Sprintf(f.TFTPCommandHintFmt, tftpHostOnly(address))).FontSize(metrics.FontSizeS).
					Color(pal.faint).MonoFace(state.terminalFontFace).MaxWidth(560).Ellipsis()
			}
			if snapshot.LastFile != "" {
				ui.Text(c, fmt.Sprintf(f.TFTPLastFileFmt, snapshot.LastFile)).FontSize(metrics.FontSizeS).
					Color(pal.muted).MaxWidth(560).Ellipsis()
			}
		}

		ui.Row(c).Height(46).Gap(10).MarginSides(2, 0, 0, 0).Children(func() {
			state.declareHTTPFileStat(c, pal, fmt.Sprintf(m.RequestsFmt, snapshot.Requests), m.StatsRequests)
			state.declareHTTPFileStat(c, pal, httpfile.HumanSize(int64(snapshot.Uploaded)), m.StatsUploaded)
			state.declareHTTPFileStat(c, pal, httpfile.HumanSize(int64(snapshot.Downloaded)), m.StatsDownloaded)
			state.declareHTTPFileStat(c, pal, fmt.Sprintf(m.ActiveFmt, snapshot.Active), m.StatsActive)
		})

		if view.notice != "" {
			color := pal.muted
			if view.noticeBad {
				color = pal.danger
			}
			ui.Text(c, view.notice).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(color).
				MaxWidth(620).Ellipsis()
		}
	})
}

func (state *State) declareTFTPSettingsCard(c ui.C, m i18n.HTTPFileMessages, f i18n.ForkMessages, pal *palette, running bool) {
	view := &state.tftpFile
	ui.Column(c).FillWidth().Gap(12).PadSides(14, 16, 16, 16).
		Radius(radius.popup).Background(pal.surface).Children(func() {
		ui.Text(c, m.SettingsTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
		if running {
			state.declareHTTPFileReadOnlyRow(c, pal, m.DirectoryLabel, view.root)
			state.declareHTTPFileReadOnlyRow(c, pal, m.PortLabel, strconv.Itoa(int(view.port)))
			ui.Text(c, m.LockedHint).FontSize(metrics.FontSizeS).Color(pal.faint)
		} else {
			ui.Row(c).Height(36).Gap(8).Items(ui.Center).Children(func() {
				ui.TextField(c, &view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitTFTPDir)).
					Height(36).Grow(1).Shrink(0).NavigationKeys()
				state.declareButtonSized(c, hitTFTPBrowse, m.Browse, iconFolderOpen, false, false, true, toolbarFont, false).
					Height(toolbarHeight).Shrink(0)
			})
			ui.Row(c).Height(36).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(c, m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				ui.TextField(c, &view.portField, m.PortLabel, "69", ui.WithID(hitTFTPPort)).
					Width(130).Height(36).Shrink(0).NavigationKeys()
				ui.Spacer(c).Grow(1)
				ui.Text(c, f.TFTPPortHint).FontSize(metrics.FontSizeS).Color(pal.faint).Ellipsis()
			})
		}
		ui.Divider(c).Background(pal.line).MarginSides(2, 0, 2, 0)
		ui.Row(c).MinHeight(36).Gap(10).Items(ui.Center).Children(func() {
			if ui.Switch(c, &view.allowUpload, "").Changed() {
				state.tftpFileApplySwitches()
			}
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, f.TFTPAllowUpload).FontSize(metrics.FontSizeM).Color(pal.text)
				ui.Text(c, f.TFTPAllowUploadHint).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
		})
	})
}

func (state *State) clickTFTPServer(id gfx.ID) bool {
	if state.activeSection != sectionHTTPFile || state.modal != modalNone {
		return false
	}
	switch id {
	case hitFileServerTabHTTP:
		state.fileServerModeTFTP = false
	case hitFileServerTabTFTP:
		state.fileServerModeTFTP = true
	case hitTFTPStart:
		state.startTFTPServer()
	case hitTFTPStop:
		state.stopTFTPServer()
	case hitTFTPCopyCmd:
		state.tftpFileCopyCommand()
	case hitTFTPBrowse:
		state.tftpFileBrowse()
	default:
		return false
	}
	return true
}

func (state *State) tftpFileKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if state.activeSection != sectionHTTPFile || !state.fileServerModeTFTP || state.modal != modalNone || event.Release || event.Repeat {
		return gfx.EventResult{}, false
	}
	if event.Key != gfx.KeyEnter {
		return gfx.EventResult{}, false
	}
	switch event.Target {
	case hitTFTPPort:
		state.startTFTPServer()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case hitTFTPDir:
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

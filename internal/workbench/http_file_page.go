package workbench

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/httpfile"
	"motty/internal/i18n"
)

// The page's own hit identities: the two actions of the header, the three of
// the address row and the browse button of the settings card.
var httpFileHits = tree.Feature("http-file")

var (
	hitHTTPFileStart  = tree.ID(httpFileHits, "start")
	hitHTTPFileStop   = tree.ID(httpFileHits, "stop")
	hitHTTPFileCopy   = tree.ID(httpFileHits, "copy-address")
	hitHTTPFileOpen   = tree.ID(httpFileHits, "open-address")
	hitHTTPFileBrowse = tree.ID(httpFileHits, "browse")
	hitHTTPFileDir    = tree.ID(httpFileHits, "directory")
	hitHTTPFilePort   = tree.ID(httpFileHits, "port")
)

// httpFileEntered is called when the page is opened, so the two fields show
// the stored choices rather than whatever the last visit left in them.
func (state *State) httpFileEntered() {
	state.httpFile.fieldsSynced = false
	state.httpFile.notice, state.httpFile.noticeBad = "", false
	state.tftpFileEntered()
}

// httpFileSyncFields fills the two editors from the stored choices once per
// visit. A start normalizes them (an empty port becomes the default), so it
// asks for a sync again.
func (state *State) httpFileSyncFields() {
	view := &state.httpFile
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

// declareHTTPServerWorkspace declares the HTTP file-server page in the
// workbench page: the header with its one action, the listener's state and
// counters, and the settings a start reads. The directory and the port are
// read-only while the server runs: changing either means a restart, so the
// page says so instead of taking an edit that would not take effect.
func (state *State) declareHTTPServerWorkspace() {
	m, pal := state.messages.HTTPFile, state.pal
	view := &state.httpFile
	state.httpFileSyncFields()
	snapshot := state.httpFileSnapshot()
	running := snapshot.Running

	if !view.dirBound {
		view.dirField.Bind(&view.dirEditor)
		view.dirBound = true
	}
	if !view.portBound {
		view.portField.Bind(&view.portEditor)
		view.portBound = true
	}

	body := ui.Column().Fill().PadSides(14, 20, 0, 20)
	body.Clip().Children(func() {
		state.declareFileServerProtocolTabs()
		if state.fileServerModeTFTP {
			state.declareTFTPServerBody()
			return
		}
		state.declareHTTPFileHeader(m, running)
		state.declareHTTPFileStatus(m, pal, snapshot, running)
		state.declareHTTPFileSettings(m, pal, running)
	})
	if state.fileServerModeTFTP {
		return
	}
	// The counters move while the listener is up; one frame a second keeps
	// them honest without a timer of the page's own.
	if running {
		ui.Canvas().RequestFrameIn(time.Second)
	}
}

// declareHTTPFileHeader is the page's title, what it is for, and the one
// action the listener's state allows.
func (state *State) declareHTTPFileHeader(m i18n.HTTPFileMessages, running bool) {
	pal := state.pal
	ui.Row().MinHeight(56).Gap(10).MarginSides(0, 0, 12, 0).Items(ui.Center).Children(func() {
		ui.Column().Grow(1).Gap(3).MarginSides(2, 0, 0, 0).Children(func() {
			ui.Text(m.Title).FontSize(18).Weight(gfx.WeightSemibold).Color(pal.text).Ellipsis()
			ui.Paragraph(m.Description, 2).FontSize(metrics.FontSizeS).Color(pal.muted).LineHeight(19)
		})
		if running {
			state.declareButtonSized(hitHTTPFileStop, m.Stop, iconStop, false, true, true, toolbarFont, false).
				Height(toolbarHeight).Shrink(0)
			return
		}
		state.declareButtonSized(hitHTTPFileStart, m.Start, iconPlay, true, false, true, toolbarFont, false).
			Height(toolbarHeight).Shrink(0)
	})
}

// declareHTTPFileStatus is the card that says whether the listener is up, what
// it answers on, and what it has done so far.
func (state *State) declareHTTPFileStatus(m i18n.HTTPFileMessages, pal *palette, snapshot httpfile.Snapshot, running bool) {
	view := &state.httpFile
	ui.Column().FillWidth().Gap(10).MarginSides(0, 0, 12, 0).PadSides(14, 16, 14, 16).
		Radius(radius.popup).Background(pal.surface).Children(func() {
		// The state line: a coloured dot, the state in words, and when this
		// run began.
		ui.Row().Height(22).Gap(8).Items(ui.Center).Children(func() {
			dot, stateText := pal.faint, m.StatusStopped
			if running {
				dot, stateText = pal.success, m.StatusRunning
			} else if err := state.httpFileNewError(); err != nil {
				// No server could be made from the stored configuration; say
				// why instead of a bare "stopped".
				stateText = err.Error()
			}
			ui.Text("●").FontSize(13).Color(dot)
			ui.Text(stateText).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Spacer().Grow(1)
			if running && !snapshot.StartedAt.IsZero() {
				ui.Text(fmt.Sprintf(m.SinceFmt, snapshot.StartedAt.Format("15:04:05"))).
					FontSize(metrics.FontSizeS).Color(pal.faint)
			}
		})
		// The address row: the one the page offers first, with the two things
		// done with it, then the rest of this machine's addresses quietly.
		ui.Row().Height(36).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(m.AddressLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			address := httpFilePrimaryAddress(snapshot.Addresses)
			if address == "" {
				address = "—"
			}
			ui.Text(address).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(pal.text).
				MonoFace(state.terminalFontFace).Grow(1).Ellipsis()
			if running {
				state.declareButtonSized(hitHTTPFileCopy, m.CopyAddress, iconCopy, false, false, true, toolbarFont, true).
					Size(36, 32).Shrink(0)
				state.declareButtonSized(hitHTTPFileOpen, m.OpenAddress, iconExternal, false, false, true, toolbarFont, true).
					Size(36, 32).Shrink(0)
			}
		})
		if running {
			if rest := httpFileOtherAddresses(snapshot.Addresses); rest != "" {
				ui.Text(rest).FontSize(metrics.FontSizeS).Color(pal.faint).MonoFace(state.terminalFontFace).
					MaxWidth(560).Ellipsis()
			}
			ui.Paragraph(m.ExternalHint, 2).FontSize(metrics.FontSizeS).Color(pal.faint).LineHeight(18)
		}
		// The counters of this run.
		ui.Row().Height(46).Gap(10).MarginSides(2, 0, 0, 0).Children(func() {
			state.declareHTTPFileStat(pal, fmt.Sprintf(m.RequestsFmt, snapshot.Requests), m.StatsRequests)
			state.declareHTTPFileStat(pal, httpfile.HumanSize(int64(snapshot.Uploaded)), m.StatsUploaded)
			state.declareHTTPFileStat(pal, httpfile.HumanSize(int64(snapshot.Downloaded)), m.StatsDownloaded)
			state.declareHTTPFileStat(pal, fmt.Sprintf(m.ActiveFmt, snapshot.Active), m.StatsActive)
		})
		// What the last action said.
		if view.notice != "" {
			color := pal.muted
			if view.noticeBad {
				color = pal.danger
			}
			ui.Text(view.notice).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(color).
				MaxWidth(620).Ellipsis()
		}
	})
}

// declareHTTPFileStat is one counter of the status card: its value over its name.
func (state *State) declareHTTPFileStat(pal *palette, value, label string) {
	ui.Column().Grow(1).Gap(2).MinWidth(90).Children(func() {
		ui.Text(value).FontSize(15).Weight(gfx.WeightSemibold).Color(pal.text).Ellipsis()
		ui.Text(label).FontSize(metrics.FontSizeS).Color(pal.faint).Ellipsis()
	})
}

// declareHTTPFileSettings is the card of what is shared and what a visitor may
// do with it. The switches apply to a running server at once; the directory and
// the port belong to the next start.
func (state *State) declareHTTPFileSettings(m i18n.HTTPFileMessages, pal *palette, running bool) {
	view := &state.httpFile
	ui.Column().FillWidth().Gap(12).PadSides(14, 16, 16, 16).
		Radius(radius.popup).Background(pal.surface).Children(func() {
		ui.Text(m.SettingsTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
		if running {
			// The values in effect are shown as text: an edit here would not
			// reach the listener that is up.
			state.declareHTTPFileReadOnlyRow(pal, m.DirectoryLabel, view.root)
			state.declareHTTPFileReadOnlyRow(pal, m.PortLabel, strconv.Itoa(int(view.port)))
			ui.Text(m.LockedHint).FontSize(metrics.FontSizeS).Color(pal.faint)
		} else {
			ui.Row().Height(36).Gap(8).Items(ui.Center).Children(func() {
				ui.TextField(&view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitHTTPFileDir)).
					Height(36).Grow(1).Shrink(0).NavigationKeys()
				state.declareButtonSized(hitHTTPFileBrowse, m.Browse, iconFolderOpen, false, false, true, toolbarFont, false).
					Height(toolbarHeight).Shrink(0)
			})
			ui.Row().Height(36).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				ui.TextField(&view.portField, m.PortLabel, m.PortPlaceholder, ui.WithID(hitHTTPFilePort)).
					Width(130).Height(36).Shrink(0).NavigationKeys()
				ui.Spacer().Grow(1)
				ui.Text(m.PortHint).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
		}
		ui.Divider().Background(pal.line).MarginSides(2, 0, 2, 0)
		state.declareHTTPFileSwitch(m.AllowUpload, m.AllowUploadHint, &view.allowUpload)
		state.declareHTTPFileSwitch(m.AllowDelete, m.AllowDeleteHint, &view.allowDelete)
		state.declareHTTPFileSwitch(m.AllowListing, m.AllowListingHint, &view.allowListing)
	})
}

// declareHTTPFileReadOnlyRow is one setting shown as text while the server
// runs: its name, then its value in effect.
func (state *State) declareHTTPFileReadOnlyRow(pal *palette, label, value string) {
	ui.Row().Height(30).Gap(10).Items(ui.Center).Children(func() {
		ui.Text(label).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(value).FontSize(metrics.FontSizeS).Color(pal.text).MonoFace(state.terminalFontFace).
			Grow(1).Ellipsis()
	})
}

// declareHTTPFileSwitch is one right a visitor has: the switch, its name and
// what it means. A change is pushed into the running server at once, so the
// switches never need a restart.
func (state *State) declareHTTPFileSwitch(label, hint string, value *bool) {
	pal := state.pal
	ui.Row().MinHeight(36).Gap(10).Items(ui.Center).Children(func() {
		if ui.Switch(value, "").Changed() {
			state.httpFileApplySwitches()
		}
		ui.Column().Grow(1).Gap(1).Children(func() {
			ui.Text(label).FontSize(metrics.FontSizeM).Color(pal.text)
			ui.Text(hint).FontSize(metrics.FontSizeS).Color(pal.faint)
		})
	})
}

// httpFileOtherAddresses is the addresses the primary one is not, joined for
// one quiet line under the address row.
func httpFileOtherAddresses(addresses []string) string {
	primary := ""
	if len(addresses) > 0 {
		primary = addresses[0]
	}
	var rest []string
	for _, address := range addresses {
		if address != primary && !strings.HasPrefix(address, "http://127.0.0.1") {
			rest = append(rest, address)
		}
	}
	return strings.Join(rest, "   ·   ")
}

// clickHTTPServer applies the page's own controls: the two header actions, the
// address row's two, and the browse button. It answers only while the page is
// the one on show and no dialog owns the pointer.
func (state *State) clickHTTPServer(id gfx.ID) bool {
	if state.activeSection != sectionHTTPFile || state.modal != modalNone {
		return false
	}
	if state.clickTFTPServer(id) {
		return true
	}
	switch id {
	case hitHTTPFileStart:
		state.startHTTPServer()
	case hitHTTPFileStop:
		state.stopHTTPServer()
	case hitHTTPFileCopy:
		state.httpFileCopyAddress()
	case hitHTTPFileOpen:
		state.httpFileOpenAddress()
	case hitHTTPFileBrowse:
		state.httpFileBrowse()
	default:
		return false
	}
	return true
}

// httpFileKey gives the page's fields the keys the framework leaves to the
// application: Enter in the port field starts the server, the way the header's
// button does.
func (state *State) httpFileKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if result, handled := state.tftpFileKey(event); handled {
		return result, true
	}
	if state.activeSection != sectionHTTPFile || state.fileServerModeTFTP || state.modal != modalNone || event.Release || event.Repeat {
		return gfx.EventResult{}, false
	}
	if event.Key != gfx.KeyEnter {
		return gfx.EventResult{}, false
	}
	switch event.Target {
	case hitHTTPFilePort:
		state.startHTTPServer()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case hitHTTPFileDir:
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

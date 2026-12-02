package workbench

import (
	"fmt"
	"strconv"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/httpfile"
	"motty/internal/tftpfile"
)

const (
	fileServerRowHeight    = float32(28)
	fileServerLogRowHeight = float32(24)
)

func (w *fileServerWindow) declareWindow(c ui.C) {
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	httpSnap := owner.httpFileSnapshot()
	tftpSnap := owner.tftpFileSnapshot()
	httpRun, tftpRun := httpSnap.Running, tftpSnap.Running
	activeRun := httpRun
	if owner.fileServerModeTFTP {
		activeRun = tftpRun
	}

	subtitle := w.titlebarSubtitle(httpRun, tftpRun)

	ui.Column(c).Fill().Background(pal.workspace).Children(func() {
		declareWindowTitlebar(c, pal, f.FileServerWindowTitle, subtitle)
		ui.Column(c).Grow(1).Shrink(1).Gap(10).PadSides(8, 16, 12, 16).Children(func() {
			w.declareTopToolbar(c, httpRun, tftpRun, httpSnap.Addresses, tftpSnap.Addresses)
			w.declareConfigCard(c, activeRun)
			w.declareFilesPanel(c)
			w.declareLogPanel(c)
			w.declareStatusStrip(c, httpSnap, tftpSnap)
		})
	})

	if httpRun || tftpRun {
		c.Canvas().RequestFrameIn(time.Second)
	}
}

func (w *fileServerWindow) titlebarSubtitle(httpRun, tftpRun bool) string {
	switch {
	case httpRun && tftpRun:
		return "HTTP ● · TFTP ●"
	case httpRun:
		return "HTTP ●"
	case tftpRun:
		return "TFTP ●"
	default:
		return "HTTP / TFTP"
	}
}

func (w *fileServerWindow) declareTopToolbar(c ui.C, httpRun, tftpRun bool, httpAddrs, tftpAddrs []string) {
	owner := w.owner
	pal := owner.pal
	m := owner.messages.HTTPFile
	f := owner.messages.Fork
	isTFTP := owner.fileServerModeTFTP
	running := httpRun
	if isTFTP {
		running = tftpRun
	}

	httpLabel := f.FileServerTabHTTP
	if httpRun {
		httpLabel = "● " + httpLabel
	}
	tftpLabel := f.FileServerTabTFTP
	if tftpRun {
		tftpLabel = "● " + tftpLabel
	}

	ui.Row(c).Height(36).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
		httpBtn := ui.Button(c, httpLabel).Small().Shrink(0)
		if isTFTP {
			httpBtn = httpBtn.Secondary()
		}
		if httpBtn.Clicked() {
			c.After(func() { w.act(hitFileServerTabHTTP) })
		}

		tftpBtn := ui.Button(c, tftpLabel).Small().Shrink(0)
		if !isTFTP {
			tftpBtn = tftpBtn.Secondary()
		}
		if tftpBtn.Clicked() {
			c.After(func() { w.act(hitFileServerTabTFTP) })
		}

		ui.Divider(c).Width(1).Height(20).Background(pal.line).Shrink(0)

		// Start / Stop button
		if isTFTP {
			if running {
				if ui.Button(c, f.TFTPStop).Icon(lucideIcons[iconStop]).Destructive().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitTFTPStop) })
				}
			} else {
				if ui.Button(c, f.TFTPStart).Icon(lucideIcons[iconPlay]).Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitTFTPStart) })
				}
			}
		} else {
			if running {
				if ui.Button(c, m.Stop).Icon(lucideIcons[iconStop]).Destructive().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitHTTPFileStop) })
				}
			} else {
				if ui.Button(c, m.Start).Icon(lucideIcons[iconPlay]).Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitHTTPFileStart) })
				}
			}
		}

		// Primary address display
		addr := ""
		if isTFTP {
			addr = tftpPrimaryAddress(tftpAddrs)
		} else {
			addr = httpFilePrimaryAddress(httpAddrs)
		}
		if addr == "" {
			addr = "—"
		}
		ui.Text(c, addr).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()

		// Quick actions
		if running {
			if isTFTP {
				if ui.Button(c, f.TFTPCopyCommand).Icon(lucideIcons[iconCopy]).Secondary().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitTFTPCopyCmd) })
				}
			} else {
				if ui.Button(c, m.CopyAddress).Icon(lucideIcons[iconCopy]).IconOnly().Secondary().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitHTTPFileCopy) })
				}
				if ui.Button(c, m.OpenAddress).Icon(lucideIcons[iconExternal]).IconOnly().Secondary().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitHTTPFileOpen) })
				}
			}
		}
		if ui.Button(c, f.FileServerOpenFolder).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
			c.After(func() { w.act(hitFileServerOpenDir) })
		}
	})
}

func (w *fileServerWindow) declareConfigCard(c ui.C, running bool) {
	owner := w.owner
	pal := owner.pal
	m := owner.messages.HTTPFile
	f := owner.messages.Fork
	isTFTP := owner.fileServerModeTFTP

	if isTFTP {
		owner.tftpFileSyncFields()
		view := &owner.tftpFile
		if !view.dirBound {
			view.dirField.Bind(&view.dirEditor)
			view.dirBound = true
		}
		if !view.portBound {
			view.portField.Bind(&view.portEditor)
			view.portBound = true
		}
		ui.Column(c).FillWidth().Shrink(0).Gap(8).PadSides(10, 12, 10, 12).
			Radius(radius.control).Background(pal.surface).Children(func() {
			ui.Row(c).Height(32).Gap(8).Items(ui.Center).Children(func() {
				ui.Text(c, m.DirectoryLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				if running {
					ui.Text(c, view.root).FontSize(metrics.FontSizeS).Color(pal.text).
						MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
				} else {
					ui.TextField(c, &view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitTFTPDir)).
						Height(32).Grow(1).Shrink(1).NavigationKeys()
					if ui.Button(c, m.Browse).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
						c.After(func() { w.act(hitTFTPBrowse) })
					}
				}
				ui.Text(c, m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				if running {
					ui.Text(c, strconv.Itoa(int(view.port))).FontSize(metrics.FontSizeS).Color(pal.text).
						MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
				} else {
					ui.TextField(c, &view.portField, m.PortLabel, "69", ui.WithID(hitTFTPPort)).
						Width(84).Height(32).Shrink(0).NavigationKeys()
				}
			})
			ui.Row(c).Height(24).Gap(16).Items(ui.Center).Children(func() {
				if ui.Switch(c, &view.allowUpload, f.TFTPAllowUpload).Changed() {
					owner.tftpFileApplySwitches()
				}
				ui.Spacer(c).Grow(1)
				w.declareNoticeInline(c, view.notice, view.noticeBad)
			})
		})
		return
	}

	owner.httpFileSyncFields()
	view := &owner.httpFile
	if !view.dirBound {
		view.dirField.Bind(&view.dirEditor)
		view.dirBound = true
	}
	if !view.portBound {
		view.portField.Bind(&view.portEditor)
		view.portBound = true
	}
	ui.Column(c).FillWidth().Shrink(0).Gap(8).PadSides(10, 12, 10, 12).
		Radius(radius.control).Background(pal.surface).Children(func() {
		ui.Row(c).Height(32).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, m.DirectoryLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			if running {
				ui.Text(c, view.root).FontSize(metrics.FontSizeS).Color(pal.text).
					MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
			} else {
				ui.TextField(c, &view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitHTTPFileDir)).
					Height(32).Grow(1).Shrink(1).NavigationKeys()
				if ui.Button(c, m.Browse).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitHTTPFileBrowse) })
				}
			}
			ui.Text(c, m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			if running {
				ui.Text(c, strconv.Itoa(int(view.port))).FontSize(metrics.FontSizeS).Color(pal.text).
					MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
			} else {
				ui.TextField(c, &view.portField, m.PortLabel, m.PortPlaceholder, ui.WithID(hitHTTPFilePort)).
					Width(84).Height(32).Shrink(0).NavigationKeys()
			}
		})
		ui.Row(c).Height(24).Gap(14).Items(ui.Center).Children(func() {
			if ui.Switch(c, &view.allowUpload, m.AllowUpload).Changed() {
				owner.httpFileApplySwitches()
			}
			if ui.Switch(c, &view.allowDelete, m.AllowDelete).Changed() {
				owner.httpFileApplySwitches()
			}
			if ui.Switch(c, &view.allowListing, m.AllowListing).Changed() {
				owner.httpFileApplySwitches()
			}
			ui.Spacer(c).Grow(1)
			w.declareNoticeInline(c, view.notice, view.noticeBad)
		})
	})
}

func (w *fileServerWindow) declareNoticeInline(c ui.C, notice string, bad bool) {
	pal := w.owner.pal
	text := w.copyNotice
	color := pal.success
	if text == "" {
		text = notice
		color = pal.muted
		if bad {
			color = pal.danger
		}
	}
	if text == "" {
		return
	}
	ui.Text(c, text).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(color).
		MaxWidth(360).Ellipsis()
}

func (w *fileServerWindow) declareFilesPanel(c ui.C) {
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	ui.Column(c).Grow(3).Shrink(1).MinHeight(150).FillWidth().
		Radius(radius.control).Background(pal.surface).PadSides(8, 12, 8, 12).Gap(6).Children(func() {
		// Section header
		ui.Row(c).Height(26).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, f.FileServerFilesTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Text(c, fmt.Sprintf("(%d)", len(w.files))).FontSize(metrics.FontSizeS).Color(pal.faint)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, f.FileServerRefreshFiles).Icon(lucideIcons[iconRefresh]).Ghost().Small().Shrink(0).Clicked() {
				c.After(func() { w.act(hitFileServerRefresh) })
			}
		})

		// Column header
		ui.Row(c).Height(22).Shrink(0).Gap(8).Items(ui.Center).PadSides(0, 6, 0, 6).Children(func() {
			ui.Text(c, f.FileServerColName).FontSize(metrics.FontSizeS).Color(pal.faint).Grow(1).Shrink(1)
			ui.Text(c, f.FileServerColSize).FontSize(metrics.FontSizeS).Color(pal.faint).Width(84).TextEnd().Shrink(0)
			ui.Text(c, f.FileServerColModified).FontSize(metrics.FontSizeS).Color(pal.faint).Width(130).TextEnd().Shrink(0)
			ui.Text(c, f.FileServerColAction).FontSize(metrics.FontSizeS).Color(pal.faint).Width(88).TextEnd().Shrink(0)
		})
		ui.Divider(c).Background(pal.line).Shrink(0)

		if len(w.files) == 0 {
			emptyText := f.FileServerFilesEmpty
			if w.listErr != "" {
				emptyText = w.listErr
			}
			ui.Column(c).Grow(1).FillWidth().Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, emptyText).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
			return
		}

		ui.List(c, &w.filesList, len(w.files), w.declareFileRow).
			Grow(1).Shrink(1).FillWidth().AlwaysScrollbars().ScrollbarSize(8).Label(f.FileServerFilesTitle)
	})
}

func (w *fileServerWindow) declareFileRow(row ui.ListRow) {
	if row.Index < 0 || row.Index >= len(w.files) {
		return
	}
	entry := w.files[row.Index]
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	name := entry.Name
	sizeText := httpfile.HumanSize(entry.Size)
	if entry.IsDir {
		name += "/"
		sizeText = "—"
	}
	modText := entry.ModTime.Format("2006-01-02 15:04")

	elem := row.Element.Height(fileServerRowHeight).Shrink(0).FillWidth().Items(ui.Center).PadSides(0, 6, 0, 6).Gap(8)
	if row.Selected() {
		elem = elem.Background(owner.Theme().Muted)
	} else {
		elem = elem.Hover(ui.Look{}.Background(owner.Theme().Hover))
	}
	elem.Children(func() {
		ui.Text(row.C, name).FontSize(metrics.FontSizeS).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
		ui.Text(row.C, sizeText).FontSize(metrics.FontSizeS).Color(pal.muted).
			Width(84).TextEnd().Shrink(0)
		ui.Text(row.C, modText).FontSize(metrics.FontSizeS).Color(pal.faint).
			Width(130).TextEnd().Shrink(0)

		actionLabel := f.FileServerCopyURL
		if owner.fileServerModeTFTP {
			actionLabel = f.FileServerCopyCmd
		}
		if entry.IsDir {
			ui.Spacer(row.C).Width(88).Shrink(0)
		} else {
			btnID := hitFileServerFileCopies.At(row.Index)
			if ui.Button(row.C, actionLabel).Ghost().Small().Width(88).Shrink(0).Clicked() {
				row.C.After(func() { w.act(btnID) })
			}
		}
	})
}

func (w *fileServerWindow) declareLogPanel(c ui.C) {
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	w.logSnapshot = owner.fileServerLog.snapshot()

	ui.Column(c).Grow(2).Shrink(1).MinHeight(120).FillWidth().
		Radius(radius.control).Background(pal.surface).PadSides(8, 12, 8, 12).Gap(6).Children(func() {
		ui.Row(c).Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, f.FileServerLogTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Text(c, fmt.Sprintf("(%d)", len(w.logSnapshot))).FontSize(metrics.FontSizeS).Color(pal.faint)
			ui.Spacer(c).Grow(1)
			if len(w.logSnapshot) > 0 {
				if ui.Button(c, f.FileServerLogClear).Icon(lucideIcons[iconTrash]).Ghost().Small().Shrink(0).Clicked() {
					c.After(func() { w.act(hitFileServerClearLog) })
				}
			}
		})
		ui.Divider(c).Background(pal.line).Shrink(0)

		if len(w.logSnapshot) == 0 {
			ui.Column(c).Grow(1).FillWidth().Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, f.FileServerLogEmpty).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
			return
		}

		ui.List(c, &w.logList, len(w.logSnapshot), w.declareLogRow).
			Grow(1).Shrink(1).FillWidth().AlwaysScrollbars().ScrollbarSize(8).Label(f.FileServerLogTitle)
	})
}

func (w *fileServerWindow) declareLogRow(row ui.ListRow) {
	n := len(w.logSnapshot)
	if row.Index < 0 || row.Index >= n {
		return
	}
	// Newest entry at the top.
	entry := w.logSnapshot[n-1-row.Index]
	owner := w.owner
	pal := owner.pal

	statusText := "OK"
	statusColor := pal.success
	if entry.Err != "" {
		statusText = entry.Err
		statusColor = pal.danger
	}
	sizeText := ""
	if entry.Bytes > 0 {
		sizeText = httpfile.HumanSize(entry.Bytes)
	}

	row.Element.Height(fileServerLogRowHeight).Shrink(0).FillWidth().Items(ui.Center).PadSides(0, 6, 0, 6).Gap(8).Children(func() {
		ui.Text(row.C, entry.Time.Format("15:04:05")).FontSize(metrics.FontSizeS).Color(pal.faint).
			MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
		ui.Text(row.C, entry.Proto).FontSize(metrics.FontSizeS).Weight(gfx.WeightSemibold).Color(pal.accent).
			Width(42).Shrink(0)
		ui.Text(row.C, entry.Client).FontSize(metrics.FontSizeS).Color(pal.muted).
			MonoFace(owner.terminalFontFace).Width(116).Shrink(0).Ellipsis()
		ui.Text(row.C, entry.Op).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.text).
			Width(52).Shrink(0)
		ui.Text(row.C, entry.Path).FontSize(metrics.FontSizeS).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
		ui.Text(row.C, sizeText).FontSize(metrics.FontSizeS).Color(pal.muted).
			Width(72).TextEnd().Shrink(0)
		ui.Text(row.C, statusText).FontSize(metrics.FontSizeS).Color(statusColor).
			Width(96).TextEnd().Shrink(0).Ellipsis()
	})
}

func (w *fileServerWindow) declareStatusStrip(c ui.C, httpSnap httpfile.Snapshot, tftpSnap tftpfile.Snapshot) {
	owner := w.owner
	pal := owner.pal
	m := owner.messages.HTTPFile
	f := owner.messages.Fork

	var reqs, up, down uint64
	var active int32
	if owner.fileServerModeTFTP {
		reqs, up, down, active = tftpSnap.Requests, tftpSnap.Uploaded, tftpSnap.Downloaded, tftpSnap.Active
	} else {
		reqs, up, down, active = httpSnap.Requests, httpSnap.Uploaded, httpSnap.Downloaded, httpSnap.Active
	}

	ui.Row(c).Height(22).Shrink(0).Gap(14).Items(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%s: %d", m.StatsRequests, reqs)).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(c, fmt.Sprintf("%s: %s", m.StatsUploaded, httpfile.HumanSize(int64(up)))).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(c, fmt.Sprintf("%s: %s", m.StatsDownloaded, httpfile.HumanSize(int64(down)))).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(c, fmt.Sprintf("%s: %d", m.StatsActive, active)).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Spacer(c).Grow(1)
		ui.Text(c, f.FileServerBgRunningHint).FontSize(metrics.FontSizeS).Color(pal.faint).Ellipsis()
	})
}

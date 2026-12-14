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

func (w *fileServerWindow) declareWindow() {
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

	ui.Column().Fill().Background(pal.workspace).Children(func() {
		declareWindowTitlebar(pal, f.FileServerWindowTitle, subtitle)
		ui.Column().Grow(1).Shrink(1).Gap(10).PadSides(8, 16, 12, 16).Children(func() {
			w.declareTopToolbar(httpRun, tftpRun, httpSnap.Addresses, tftpSnap.Addresses)
			w.declareConfigCard(activeRun)
			w.declareFilesPanel()
			w.declareLogPanel()
			w.declareStatusStrip(httpSnap, tftpSnap)
		})
	})

	if httpRun || tftpRun {
		ui.Canvas().RequestFrameIn(time.Second)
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

func (w *fileServerWindow) declareTopToolbar(httpRun, tftpRun bool, httpAddrs, tftpAddrs []string) {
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

	ui.Row().Height(36).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
		httpBtn := ui.Button(httpLabel).Small().Shrink(0)
		if isTFTP {
			httpBtn = httpBtn.Secondary()
		}
		if httpBtn.Clicked() {
			ui.After(func() { w.act(hitFileServerTabHTTP) })
		}

		tftpBtn := ui.Button(tftpLabel).Small().Shrink(0)
		if !isTFTP {
			tftpBtn = tftpBtn.Secondary()
		}
		if tftpBtn.Clicked() {
			ui.After(func() { w.act(hitFileServerTabTFTP) })
		}

		ui.Divider().Width(1).Height(20).Background(pal.line).Shrink(0)

		// Start / Stop button
		if isTFTP {
			if running {
				if ui.Button(f.TFTPStop).Icon(lucideIcons[iconStop]).Danger().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitTFTPStop) })
				}
			} else {
				if ui.Button(f.TFTPStart).Icon(lucideIcons[iconPlay]).Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitTFTPStart) })
				}
			}
		} else {
			if running {
				if ui.Button(m.Stop).Icon(lucideIcons[iconStop]).Danger().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitHTTPFileStop) })
				}
			} else {
				if ui.Button(m.Start).Icon(lucideIcons[iconPlay]).Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitHTTPFileStart) })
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
		ui.Text(addr).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()

		// Quick actions
		if running {
			if isTFTP {
				if ui.Button(f.TFTPCopyCommand).Icon(lucideIcons[iconCopy]).Secondary().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitTFTPCopyCmd) })
				}
			} else {
				if ui.Button(m.CopyAddress).Icon(lucideIcons[iconCopy]).IconOnly().Secondary().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitHTTPFileCopy) })
				}
				if ui.Button(m.OpenAddress).Icon(lucideIcons[iconExternal]).IconOnly().Secondary().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitHTTPFileOpen) })
				}
			}
		}
		if ui.Button(f.FileServerOpenFolder).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
			ui.After(func() { w.act(hitFileServerOpenDir) })
		}
	})
}

func (w *fileServerWindow) declareConfigCard(running bool) {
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
		ui.Column().FillWidth().Shrink(0).Gap(8).PadSides(10, 12, 10, 12).
			Radius(radius.control).Background(pal.surface).Children(func() {
			ui.Row().Height(32).Gap(8).Items(ui.Center).Children(func() {
				ui.Text(m.DirectoryLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				if running {
					ui.Text(view.root).FontSize(metrics.FontSizeS).Color(pal.text).
						MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
				} else {
					ui.TextField(&view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitTFTPDir)).
						Height(32).Grow(1).Shrink(1).NavigationKeys()
					if ui.Button(m.Browse).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
						ui.After(func() { w.act(hitTFTPBrowse) })
					}
				}
				ui.Text(m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
				if running {
					ui.Text(strconv.Itoa(int(view.port))).FontSize(metrics.FontSizeS).Color(pal.text).
						MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
				} else {
					ui.TextField(&view.portField, m.PortLabel, "69", ui.WithID(hitTFTPPort)).
						Width(84).Height(32).Shrink(0).NavigationKeys()
				}
			})
			ui.Row().Height(24).Gap(16).Items(ui.Center).Children(func() {
				if ui.Switch(&view.allowUpload, f.TFTPAllowUpload).Changed() {
					owner.tftpFileApplySwitches()
				}
				ui.Spacer().Grow(1)
				w.declareNoticeInline(view.notice, view.noticeBad)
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
	ui.Column().FillWidth().Shrink(0).Gap(8).PadSides(10, 12, 10, 12).
		Radius(radius.control).Background(pal.surface).Children(func() {
		ui.Row().Height(32).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(m.DirectoryLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			if running {
				ui.Text(view.root).FontSize(metrics.FontSizeS).Color(pal.text).
					MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
			} else {
				ui.TextField(&view.dirField, m.DirectoryLabel, m.DirectoryPlaceholder, ui.WithID(hitHTTPFileDir)).
					Height(32).Grow(1).Shrink(1).NavigationKeys()
				if ui.Button(m.Browse).Icon(lucideIcons[iconFolderOpen]).Secondary().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitHTTPFileBrowse) })
				}
			}
			ui.Text(m.PortLabel).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
			if running {
				ui.Text(strconv.Itoa(int(view.port))).FontSize(metrics.FontSizeS).Color(pal.text).
					MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
			} else {
				ui.TextField(&view.portField, m.PortLabel, m.PortPlaceholder, ui.WithID(hitHTTPFilePort)).
					Width(84).Height(32).Shrink(0).NavigationKeys()
			}
		})
		ui.Row().Height(24).Gap(14).Items(ui.Center).Children(func() {
			if ui.Switch(&view.allowUpload, m.AllowUpload).Changed() {
				owner.httpFileApplySwitches()
			}
			if ui.Switch(&view.allowDelete, m.AllowDelete).Changed() {
				owner.httpFileApplySwitches()
			}
			if ui.Switch(&view.allowListing, m.AllowListing).Changed() {
				owner.httpFileApplySwitches()
			}
			ui.Spacer().Grow(1)
			w.declareNoticeInline(view.notice, view.noticeBad)
		})
	})
}

func (w *fileServerWindow) declareNoticeInline(notice string, bad bool) {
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
	ui.Text(text).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(color).
		MaxWidth(360).Ellipsis()
}

func (w *fileServerWindow) declareFilesPanel() {
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	ui.Column().Grow(3).Shrink(1).MinHeight(150).FillWidth().
		Radius(radius.control).Background(pal.surface).PadSides(8, 12, 8, 12).Gap(6).Children(func() {
		// Section header
		ui.Row().Height(26).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(f.FileServerFilesTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Text(fmt.Sprintf("(%d)", len(w.files))).FontSize(metrics.FontSizeS).Color(pal.faint)
			ui.Spacer().Grow(1)
			if ui.Button(f.FileServerRefreshFiles).Icon(lucideIcons[iconRefresh]).Ghost().Small().Shrink(0).Clicked() {
				ui.After(func() { w.act(hitFileServerRefresh) })
			}
		})

		// Column header
		ui.Row().Height(22).Shrink(0).Gap(8).Items(ui.Center).PadSides(0, 6, 0, 6).Children(func() {
			ui.Text(f.FileServerColName).FontSize(metrics.FontSizeS).Color(pal.faint).Grow(1).Shrink(1)
			ui.Text(f.FileServerColSize).FontSize(metrics.FontSizeS).Color(pal.faint).Width(84).TextEnd().Shrink(0)
			ui.Text(f.FileServerColModified).FontSize(metrics.FontSizeS).Color(pal.faint).Width(130).TextEnd().Shrink(0)
			ui.Text(f.FileServerColAction).FontSize(metrics.FontSizeS).Color(pal.faint).Width(88).TextEnd().Shrink(0)
		})
		ui.Divider().Background(pal.line).Shrink(0)

		if len(w.files) == 0 {
			emptyText := f.FileServerFilesEmpty
			if w.listErr != "" {
				emptyText = w.listErr
			}
			ui.Column().Grow(1).FillWidth().Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(emptyText).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
			return
		}

		ui.List(&w.filesList, len(w.files), w.declareFileRow).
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
		ui.Text(name).FontSize(metrics.FontSizeS).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
		ui.Text(sizeText).FontSize(metrics.FontSizeS).Color(pal.muted).
			Width(84).TextEnd().Shrink(0)
		ui.Text(modText).FontSize(metrics.FontSizeS).Color(pal.faint).
			Width(130).TextEnd().Shrink(0)

		actionLabel := f.FileServerCopyURL
		if owner.fileServerModeTFTP {
			actionLabel = f.FileServerCopyCmd
		}
		if entry.IsDir {
			ui.Spacer().Width(88).Shrink(0)
		} else {
			btnID := hitFileServerFileCopies.At(row.Index)
			if ui.Button(actionLabel).Ghost().Small().Width(88).Shrink(0).Clicked() {
				ui.After(func() { w.act(btnID) })
			}
		}
	})
}

func (w *fileServerWindow) declareLogPanel() {
	owner := w.owner
	pal := owner.pal
	f := owner.messages.Fork

	w.logSnapshot = owner.fileServerLog.snapshot()

	ui.Column().Grow(2).Shrink(1).MinHeight(120).FillWidth().
		Radius(radius.control).Background(pal.surface).PadSides(8, 12, 8, 12).Gap(6).Children(func() {
		ui.Row().Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(f.FileServerLogTitle).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text)
			ui.Text(fmt.Sprintf("(%d)", len(w.logSnapshot))).FontSize(metrics.FontSizeS).Color(pal.faint)
			ui.Spacer().Grow(1)
			if len(w.logSnapshot) > 0 {
				if ui.Button(f.FileServerLogClear).Icon(lucideIcons[iconTrash]).Ghost().Small().Shrink(0).Clicked() {
					ui.After(func() { w.act(hitFileServerClearLog) })
				}
			}
		})
		ui.Divider().Background(pal.line).Shrink(0)

		if len(w.logSnapshot) == 0 {
			ui.Column().Grow(1).FillWidth().Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(f.FileServerLogEmpty).FontSize(metrics.FontSizeS).Color(pal.faint)
			})
			return
		}

		ui.List(&w.logList, len(w.logSnapshot), w.declareLogRow).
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
		ui.Text(entry.Time.Format("15:04:05")).FontSize(metrics.FontSizeS).Color(pal.faint).
			MonoFace(owner.terminalFontFace).Width(64).Shrink(0)
		ui.Text(entry.Proto).FontSize(metrics.FontSizeS).Weight(gfx.WeightSemibold).Color(pal.accent).
			Width(42).Shrink(0)
		ui.Text(entry.Client).FontSize(metrics.FontSizeS).Color(pal.muted).
			MonoFace(owner.terminalFontFace).Width(116).Shrink(0).Ellipsis()
		ui.Text(entry.Op).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.text).
			Width(52).Shrink(0)
		ui.Text(entry.Path).FontSize(metrics.FontSizeS).Color(pal.text).
			MonoFace(owner.terminalFontFace).Grow(1).Shrink(1).Ellipsis()
		ui.Text(sizeText).FontSize(metrics.FontSizeS).Color(pal.muted).
			Width(72).TextEnd().Shrink(0)
		ui.Text(statusText).FontSize(metrics.FontSizeS).Color(statusColor).
			Width(96).TextEnd().Shrink(0).Ellipsis()
	})
}

func (w *fileServerWindow) declareStatusStrip(httpSnap httpfile.Snapshot, tftpSnap tftpfile.Snapshot) {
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

	ui.Row().Height(22).Shrink(0).Gap(14).Items(ui.Center).Children(func() {
		ui.Text(fmt.Sprintf("%s: %d", m.StatsRequests, reqs)).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(fmt.Sprintf("%s: %s", m.StatsUploaded, httpfile.HumanSize(int64(up)))).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(fmt.Sprintf("%s: %s", m.StatsDownloaded, httpfile.HumanSize(int64(down)))).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(fmt.Sprintf("%s: %d", m.StatsActive, active)).FontSize(metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Spacer().Grow(1)
		ui.Text(f.FileServerBgRunningHint).FontSize(metrics.FontSizeS).Color(pal.faint).Ellipsis()
	})
}

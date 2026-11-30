package workbench

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/netutil"
)

var netToolsHits = tree.Feature("net-tools")

var (
	hitNetToolsClose     = tree.ID(netToolsHits, "close")
	hitNetToolsDismiss   = tree.ID(netToolsHits, "dismiss")
	hitNetToolsTabSubnet = tree.ID(netToolsHits, "tab-subnet")
	hitNetToolsTabMAC    = tree.ID(netToolsHits, "tab-mac")
	hitNetToolsInput     = tree.ID(netToolsHits, "input")
	hitNetToolsCopy      = tree.Sub(netToolsHits, tree.Name("copy"))
)

const (
	netToolsTabSubnet uint8 = 0
	netToolsTabMAC    uint8 = 1
	maxNetToolRows          = 8
)

type netToolsUI struct {
	tab         uint8
	inputEditor text.Editor
	inputField  ui.Field
	bound       bool
	copyValues  [maxNetToolRows]string
	rowCount    int
	notice      string
}

type netToolRow struct {
	label string
	value string
}

// openNetToolsDialog opens the offline subnet / MAC OUI toolbox dialog,
// auto-selecting the matching tab when prefill already parses as a MAC or IP.
func (state *State) openNetToolsDialog(prefill string) {
	view := netToolsUI{tab: netToolsTabSubnet}
	trimmed := strings.TrimSpace(prefill)
	if trimmed != "" {
		if _, err := netutil.ParseMAC(trimmed); err == nil {
			view.tab = netToolsTabMAC
		}
		view.inputEditor.Insert(trimmed)
	}
	state.netTools = view
	state.modalSession = 0
	state.modal = modalNetTools
}

func (state *State) netToolsRows() (rows []netToolRow, errText string) {
	view := &state.netTools
	f := state.messages.Fork
	raw := strings.TrimSpace(view.inputEditor.String())
	if raw == "" {
		return nil, ""
	}
	if view.tab == netToolsTabMAC {
		info, err := netutil.ParseMAC(raw)
		if err != nil {
			return nil, f.NetToolsInvalidMAC
		}
		vendor := info.Vendor
		if vendor == "" {
			vendor = f.NetToolsUnknownVendor
		}
		vendorDisplay := fmt.Sprintf("%s (%s)", vendor, info.OUI)
		cast := "Unicast"
		if info.Multicast {
			cast = "Multicast"
		}
		admin := "Universal (UAA)"
		if info.LocallyAdministered {
			admin = "Locally Administered (LAA)"
		}
		return []netToolRow{
			{label: f.NetToolsFieldVendor, value: vendorDisplay},
			{label: f.NetToolsFieldMACColon, value: info.Colon},
			{label: f.NetToolsFieldMACHuawei, value: info.Huawei},
			{label: f.NetToolsFieldMACCisco, value: info.Cisco},
			{label: f.NetToolsFieldMACType, value: cast + " · " + admin},
		}, ""
	}

	info, err := netutil.ParseSubnet(raw)
	if err != nil {
		return nil, f.NetToolsInvalidSubnet
	}
	hostRange := info.FirstHost
	if info.LastHost != "" && info.LastHost != info.FirstHost {
		hostRange = info.FirstHost + " - " + info.LastHost
	}
	rows = []netToolRow{
		{label: f.NetToolsFieldNetwork, value: info.Network},
		{label: f.NetToolsFieldMask, value: info.Netmask},
	}
	if info.Wildcard != "" {
		rows = append(rows, netToolRow{label: f.NetToolsFieldWildcard, value: info.Wildcard})
	}
	if info.Broadcast != "" {
		rows = append(rows, netToolRow{label: f.NetToolsFieldBroadcast, value: info.Broadcast})
	}
	rows = append(rows,
		netToolRow{label: f.NetToolsFieldRange, value: hostRange},
		netToolRow{label: f.NetToolsFieldHosts, value: info.UsableHosts},
		netToolRow{label: f.NetToolsFieldScope, value: info.Scope},
	)
	return rows, ""
}

func (state *State) declareNetToolsDialog(c ui.C) {
	f, pal := state.messages.Fork, state.pal
	view := &state.netTools
	if !view.bound {
		view.inputField.Bind(&view.inputEditor)
		view.bound = true
	}
	rows, errText := state.netToolsRows()
	if len(rows) > maxNetToolRows {
		rows = rows[:maxNetToolRows]
	}
	view.rowCount = len(rows)
	for i := range view.copyValues {
		if i < len(rows) {
			view.copyValues[i] = rows[i].value
		} else {
			view.copyValues[i] = ""
		}
	}

	viewport := dialogViewport(c)
	width := min(float32(560), max(float32(360), viewport.Width-24))
	resultRows := max(2, len(rows))
	bodyHeight := float32(34 + 38 + 20 + resultRows*30 + 28)
	height := dialogContentHeight(c.Canvas(), *c.Theme(), viewport, width, f.NetToolsDescription, bodyHeight)

	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: f.NetToolsTitle, Description: f.NetToolsDescription,
		Width: width, Height: height, Layer: dialogLayer, Scope: dialogScope,
		DismissID: hitNetToolsDismiss, CloseID: hitNetToolsClose, InitialFocusID: hitNetToolsInput,
	})
	dialog.Body(func() {
		ui.Column(c).Fill().Gap(10).Children(func() {
			ui.Row(c).Height(32).Gap(8).Items(ui.Center).Children(func() {
				state.declareButtonSized(c, hitNetToolsTabSubnet, f.NetToolsSubnetTab, iconGlobe, view.tab == netToolsTabSubnet, false, true, toolbarFont, false).
					Height(30).Shrink(0)
				state.declareButtonSized(c, hitNetToolsTabMAC, f.NetToolsMACTab, iconInfo, view.tab == netToolsTabMAC, false, true, toolbarFont, false).
					Height(30).Shrink(0)
				ui.Spacer(c).Grow(1)
				if view.notice != "" {
					ui.Text(c, view.notice).FontSize(metrics.FontSizeS).Color(pal.accent).Ellipsis()
				}
			})

			label := f.NetToolsSubnetInput
			placeholder := f.NetToolsSubnetHint
			if view.tab == netToolsTabMAC {
				label = f.NetToolsMACInput
				placeholder = f.NetToolsMACHint
			}
			ui.Row(c).Height(36).Gap(8).Items(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(metrics.FontSizeS).Color(pal.muted).Width(84).Shrink(0)
				ui.TextField(c, &view.inputField, label, placeholder, ui.WithID(hitNetToolsInput)).
					Height(36).Grow(1).Shrink(0).NavigationKeys()
			})

			switch {
			case errText != "":
				ui.Row(c).Height(28).PadSides(0, 10, 0, 10).Radius(radius.control).Background(withAlpha(pal.danger, 0.12)).Items(ui.Center).Children(func() {
					ui.Text(c, errText).FontSize(metrics.FontSizeS).Color(pal.danger).Ellipsis()
				})
			case len(rows) == 0:
				ui.Row(c).Height(28).PadSides(0, 10, 0, 10).Radius(radius.control).Background(pal.surface).Items(ui.Center).Children(func() {
					ui.Text(c, placeholder).FontSize(metrics.FontSizeS).Color(pal.faint).Ellipsis()
				})
			default:
				ui.Column(c).FillWidth().Gap(4).PadSides(8, 10, 8, 10).Radius(radius.control).Background(pal.surface).Children(func() {
					for i, row := range rows {
						ui.Row(c).Height(26).Gap(8).Items(ui.Center).Children(func() {
							ui.Text(c, row.label).FontSize(metrics.FontSizeS).Color(pal.muted).Width(104).Shrink(0).Ellipsis()
							ui.Text(c, row.value).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.text).
								MonoFace(state.terminalFontFace).Grow(1).Ellipsis()
							state.declareButtonSized(c, hitNetToolsCopy.At(i), f.NetToolsCopy, iconCopy, false, false, true, toolbarFont, true).
								Size(28, 24).Shrink(0)
						})
					}
				})
			}
		})
	})
	dialog.Footer(func() {
		state.dialogActionFooter(c,
			components.ButtonAction{ID: hitNetToolsClose, Label: state.messages.LabelWindowClose, Variant: components.ButtonSecondary},
		)
	})
}

func (state *State) clickNetTools(id gfx.ID) {
	view := &state.netTools
	switch id {
	case hitNetToolsClose, hitNetToolsDismiss:
		state.closeModal()
	case hitNetToolsTabSubnet:
		view.tab = netToolsTabSubnet
		view.notice = ""
	case hitNetToolsTabMAC:
		view.tab = netToolsTabMAC
		view.notice = ""
	default:
		for i := 0; i < view.rowCount; i++ {
			if id == hitNetToolsCopy.At(i) && view.copyValues[i] != "" {
				if err := state.options.SetClipboardText(view.copyValues[i]); err != nil {
					view.notice = err.Error()
					return
				}
				view.notice = fmt.Sprintf(state.messages.Fork.NetToolsCopiedFmt, view.copyValues[i])
				return
			}
		}
	}
}

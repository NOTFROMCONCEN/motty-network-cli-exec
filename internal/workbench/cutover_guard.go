package workbench

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/ai/risk"
	"motty/internal/netcli"
	"motty/internal/term"
)

var hitForkCutoverGuard = tree.ID(settingsHits, "fork-cutover-guard")

var cutoverGuardHits = tree.Feature("cutover-guard")

var (
	hitCutoverConfirm   = tree.ID(cutoverGuardHits, "confirm")
	hitCutoverSendLocal = tree.ID(cutoverGuardHits, "send-local")
	hitCutoverCancel    = tree.ID(cutoverGuardHits, "cancel")
	hitCutoverClose     = tree.ID(cutoverGuardHits, "close")
	hitCutoverDismiss   = tree.ID(cutoverGuardHits, "dismiss")
)

type cutoverGuardKind uint8

const (
	cutoverPaste cutoverGuardKind = iota
	cutoverBroadcastEnter
)

type cutoverGuardUI struct {
	kind        cutoverGuardKind
	sessionID   uint32
	owner       *terminal
	token       string
	command     string
	flagged     []string
	payload     string
	rawBytes    []byte
	logical     []byte
	win32Key    bool
	targetCount int
}

const maxTypedLineBytes = 1024

// noteTypedLine tracks the single command line currently being typed into a
// terminal so pressing Enter while broadcasting can intercept destructive lines.
func noteTypedLine(t *terminal, input []byte, paste bool) {
	if t == nil {
		return
	}
	if paste || len(input) == 0 {
		t.typedLine = ""
		return
	}
	if strings.ContainsAny(string(input), "\r\n\x03\x04\x15") {
		t.typedLine = ""
		return
	}
	if !utf8.Valid(input) {
		return
	}
	for _, r := range string(input) {
		switch {
		case r == 0x7f || r == 0x08:
			if len(t.typedLine) > 0 {
				_, size := utf8.DecodeLastRuneInString(t.typedLine)
				t.typedLine = t.typedLine[:len(t.typedLine)-size]
			}
		case r < 0x20:
			t.typedLine = ""
			return
		default:
			if len(t.typedLine)+utf8.RuneLen(r) <= maxTypedLineBytes {
				t.typedLine += string(r)
			}
		}
	}
}

var manualCriticalWords = []string{
	"reboot", "reload", "erase", "format", "factory-reset",
	"shutdown", "poweroff", "halt", "wipefs", "mkfs",
}

var manualCriticalPrefixes = []string{
	"reset saved-configuration",
	"write erase",
	"delete /force",
	"delete /unreserved",
	"rm -rf",
	"rm -fr",
	"dd ",
	"init 0",
	"init 6",
	":(){",
	"iptables -f",
	"ufw disable",
}

var broadcastRiskyPrefixes = []string{
	"undo ",
	"no ",
	"delete ",
	"reset ",
	"clear ",
}

// assessManualDanger returns the command lines inside text that should ask for
// explicit human confirmation before pasting or broadcasting.
func assessManualDanger(session *Session, text string, broadcast bool) []string {
	normalized := normalizePasteText(text)
	var flagged []string
	seen := make(map[string]bool)
	cli := session != nil && session.sessionExecMode() == cliMode
	platform := ""
	if cli {
		platform = session.cliPlatformName()
	}
	for _, raw := range strings.Split(normalized, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || seen[line] {
			continue
		}
		if cli && strings.HasPrefix(line, "!") {
			continue
		}
		if !cli && strings.HasPrefix(line, "#") {
			continue
		}
		if isManualLineDangerous(line, cli, platform, broadcast) {
			seen[line] = true
			flagged = append(flagged, line)
		}
	}
	return flagged
}

func isManualLineDangerous(line string, cli bool, platform string, broadcast bool) bool {
	lower := strings.ToLower(line)
	first, _, _ := strings.Cut(lower, " ")
	for _, word := range manualCriticalWords {
		if first == word || strings.HasPrefix(first, word+".") {
			return true
		}
	}
	for _, prefix := range manualCriticalPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if cli && platform != "" && platform != netcli.GenericID {
		assessment := netcli.Classify(platform, line)
		if assessment.Level == risk.Critical {
			return true
		}
		if broadcast && assessment.Level >= risk.High {
			return true
		}
	}
	if broadcast {
		for _, prefix := range broadcastRiskyPrefixes {
			if strings.HasPrefix(lower, prefix) {
				return true
			}
		}
	}
	return false
}

// sendTerminalPaste routes every terminal paste (keyboard, drag/event, menu)
// through multi-line review, cutover danger guard, and smart-character guard.
func (state *State) sendTerminalPaste(session *Session, value string) bool {
	if session == nil || session.term == nil || session.term.shell == nil || session.term.ended || state.modal != modalNone {
		return false
	}
	state.cancelPasteQueue(session.term)
	if state.reviewTerminalPaste(session, value) {
		return true
	}
	if state.reviewDangerousPaste(session, value) {
		return true
	}
	if state.guardTerminalText(session, app.TextEvent{Kind: app.TextPaste, Text: value}) {
		return true
	}
	encoded := term.EncodePaste(value, session.term.screen.Modes().BracketedPaste)
	noteTypedLine(session.term, nil, true)
	state.typed(session, encoded)
	return true
}

func (state *State) reviewDangerousPaste(session *Session, value string) bool {
	if state.cutoverGuardOff || state.modal != modalNone || session == nil || session.term == nil ||
		session.term.shell == nil || session.term.ended {
		return false
	}
	flagged := assessManualDanger(session, value, state.broadcastOn())
	if len(flagged) == 0 {
		return false
	}
	count := 1
	if state.broadcastOn() {
		count = max(1, state.broadcastTargetCount(session.ID))
	}
	state.cutoverGuard = cutoverGuardUI{
		kind:        cutoverPaste,
		sessionID:   session.ID,
		owner:       session.term,
		token:       session.term.folderToken,
		flagged:     flagged,
		payload:     value,
		targetCount: count,
	}
	state.modalSession = session.ID
	state.modal = modalCutoverGuard
	return true
}

func (state *State) interceptBroadcastEnter(session *Session, rawBytes, logical []byte, win32Key bool) bool {
	if state.cutoverGuardOff || !state.broadcastOn() || state.modal != modalNone ||
		session == nil || session.term == nil || session.term.shell == nil || session.term.ended {
		return false
	}
	if session.term.screen != nil && session.term.screen.Modes().AltScreen {
		return false
	}
	if len(logical) != 1 || (logical[0] != '\r' && logical[0] != '\n') {
		return false
	}
	line := strings.TrimSpace(session.term.typedLine)
	if line == "" {
		return false
	}
	flagged := assessManualDanger(session, line, true)
	if len(flagged) == 0 {
		return false
	}
	state.cutoverGuard = cutoverGuardUI{
		kind:        cutoverBroadcastEnter,
		sessionID:   session.ID,
		owner:       session.term,
		token:       session.term.folderToken,
		command:     line,
		flagged:     flagged,
		rawBytes:    append([]byte(nil), rawBytes...),
		logical:     append([]byte(nil), logical...),
		win32Key:    win32Key,
		targetCount: max(1, state.broadcastTargetCount(session.ID)),
	}
	state.modalSession = session.ID
	state.modal = modalCutoverGuard
	return true
}

func (state *State) broadcastTargetCount(source uint32) int {
	if !state.broadcastOn() {
		return 1
	}
	if state.broadcastAll {
		connected, _ := state.broadcastAllStatus()
		return connected
	}
	status := state.workspaceConnectionState(state.deck.ActiveWorkspace())
	return status.Connected
}

func (state *State) cutoverGuardSession() *Session {
	guard := &state.cutoverGuard
	session, ok := state.sessionByIDPointer(guard.sessionID)
	if !ok || session.term == nil || session.term != guard.owner ||
		session.term.folderToken != guard.token || session.term.shell == nil || session.term.ended {
		return nil
	}
	return session
}

func (state *State) declareCutoverGuardDialog(c ui.C) {
	guard := &state.cutoverGuard
	f := state.messages.Fork
	target := ""
	if session := state.cutoverGuardSession(); session != nil {
		target = session.Title
	}
	desc := fmt.Sprintf(f.CutoverGuardPasteFmt, target)
	if guard.kind == cutoverBroadcastEnter || state.broadcastOn() {
		desc = fmt.Sprintf(f.CutoverGuardBroadFmt, guard.targetCount)
	}
	viewport := dialogViewport(c)
	width := min(float32(540), max(float32(340), viewport.Width-24))
	shownLines := min(len(guard.flagged), 5)
	bodyHeight := float32(shownLines)*22 + 34
	height := dialogContentHeight(c.Canvas(), *c.Theme(), viewport, width, desc, bodyHeight)
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: f.CutoverGuardTitle, Description: desc, Width: width, Height: height, Layer: dialogLayer,
		Scope: dialogScope, DismissID: hitCutoverDismiss, CloseID: hitCutoverClose, InitialFocusID: hitCutoverCancel,
	})
	dialog.Body(func() {
		ui.Column(c).Fill().Gap(6).Children(func() {
			for index := 0; index < shownLines; index++ {
				ui.Row(c).Height(22).PadSides(0, 8, 0, 8).Radius(radius.control).Background(withAlpha(state.pal.danger, 0.12)).Items(ui.Center).Children(func() {
					ui.Text(c, guard.flagged[index]).FontSize(metrics.FontSizeS).MonoFace(state.terminalFontFace).Color(state.pal.danger).Ellipsis()
				})
			}
			ui.Paragraph(c, f.CutoverGuardDanger, 2).FontSize(metrics.FontSizeS).Color(state.pal.muted).LineHeight(16)
		})
	})
	dialog.Footer(func() {
		if guard.kind == cutoverBroadcastEnter {
			state.dialogActionFooter(c,
				components.ButtonAction{ID: hitCutoverCancel, Label: state.messages.Cancel, Variant: components.ButtonSecondary},
				components.ButtonAction{ID: hitCutoverSendLocal, Label: f.CutoverGuardSendLocal, Variant: components.ButtonOutline},
				components.ButtonAction{ID: hitCutoverConfirm, Label: f.CutoverGuardSend, Variant: components.ButtonDestructive},
			)
			return
		}
		state.dialogActionFooter(c,
			components.ButtonAction{ID: hitCutoverCancel, Label: state.messages.Cancel, Variant: components.ButtonSecondary},
			components.ButtonAction{ID: hitCutoverConfirm, Label: f.CutoverGuardSend, Variant: components.ButtonDestructive},
		)
	})
}

func (state *State) clickCutoverGuard(id gfx.ID) {
	switch id {
	case hitCutoverCancel, hitCutoverClose, hitCutoverDismiss:
		state.closeModal()
	case hitCutoverSendLocal:
		guard := state.cutoverGuard
		session := state.cutoverGuardSession()
		state.closeModal()
		if session == nil {
			return
		}
		session.term.typedLine = ""
		if guard.win32Key {
			session.term.sendLogicalInput(guard.rawBytes, guard.logical, true, true, false)
		} else {
			session.term.send(guard.rawBytes)
		}
	case hitCutoverConfirm:
		guard := state.cutoverGuard
		session := state.cutoverGuardSession()
		state.closeModal()
		if session == nil {
			return
		}
		if guard.kind == cutoverBroadcastEnter {
			session.term.typedLine = ""
			if guard.win32Key {
				state.typedWin32Key(session, guard.rawBytes, guard.logical, true)
			} else {
				state.typed(session, guard.rawBytes)
			}
			return
		}
		if !state.guardTerminalText(session, app.TextEvent{Kind: app.TextPaste, Text: guard.payload}) {
			noteTypedLine(session.term, nil, true)
			state.typed(session, encodeTerminalPaste(guard.payload, session.term))
		}
	}
}

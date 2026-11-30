package workbench

import (
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/ai/gate"
)

func freeWorkbenchUDPPort(t *testing.T) uint16 {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(conn.LocalAddr().(*net.UDPAddr).Port)
	_ = conn.Close()
	return port
}

func TestNetOpsStatusBarViewAndQuickOps(t *testing.T) {
	state, _, _, shell := liveSession(t)
	state.statusBarHidden = false
	session := &state.sessions[0]
	session.host.ExecMode = gate.ExecModeNetworkCLI
	session.host.CLIPlatform = "cisco_ios"
	_, _ = session.term.screen.Write([]byte("Router(config-if)#"))

	canvas, texts := paintedTexts(state)
	if !contains(texts, state.messages.Fork.CLIViewConfig+" · config-if") {
		t.Fatalf("status bar did not paint CLI view label, texts=%v", texts)
	}
	if _, ok := hitByID(canvas, hitStatusBarNetTools); !ok {
		t.Fatal("status bar did not paint net tools button")
	}

	// QuickRoutes is index 4 in statusBarQuickActions; in (config-if)# on IOS it must prepend "do ".
	state.Click(hitStatusBarQuickOp.At(4))
	if got := shell.typed(); got != "do show ip route\r" {
		t.Fatalf("quick route command = %q, want %q", got, "do show ip route\r")
	}

	// Switching platform to Huawei VRP sends native display command without "do ".
	beforeLen := len(shell.typed())
	session.host.CLIPlatform = "huawei_vrp"
	_, _ = session.term.screen.Write([]byte("\r\n[~Core-SW1]"))
	state.Click(hitStatusBarQuickOp.At(2)) // QuickMAC
	if got := shell.typed()[beforeLen:]; got != "display mac-address\r" {
		t.Fatalf("huawei quick mac = %q, want %q", got, "display mac-address\r")
	}
}

func TestNetOpsCutoverGuardSingleMultiAndBroadcast(t *testing.T) {
	t.Run("single-line-paste", func(t *testing.T) {
		state, _, _, shell := liveSession(t)
		state.sessions[0].host.ExecMode = gate.ExecModeNetworkCLI
		state.sessions[0].host.CLIPlatform = "cisco_ios"
		pasteForReview(t, state, "reload")
		if state.modal != modalCutoverGuard || shell.typed() != "" {
			t.Fatalf("single-line critical paste not intercepted: modal=%v typed=%q", state.modal, shell.typed())
		}
		state.Click(hitCutoverCancel)
		if state.modal != modalNone || shell.typed() != "" {
			t.Fatalf("after cancel: modal=%v typed=%q", state.modal, shell.typed())
		}

		pasteForReview(t, state, "reload")
		if state.modal != modalCutoverGuard {
			t.Fatalf("expected modalCutoverGuard on second paste, got %v", state.modal)
		}
		state.Click(hitCutoverConfirm)
		if state.modal != modalNone || shell.typed() != "reload" {
			t.Fatalf("after confirm: modal=%v typed=%q", state.modal, shell.typed())
		}
	})

	t.Run("multi-line-paste-review-flags-danger", func(t *testing.T) {
		state, _, _, shell := liveSession(t)
		pasteForReview(t, state, "configure terminal\nreboot")
		if state.modal != modalPasteReview || shell.typed() != "" {
			t.Fatalf("expected modalPasteReview without shell write, modal=%v typed=%q", state.modal, shell.typed())
		}
		_, texts := paintedTexts(state)
		if !contains(texts, state.messages.Fork.CutoverGuardTitle) {
			t.Fatalf("expected high-risk warning in paste review dialog, got texts=%v", texts)
		}
	})

	t.Run("broadcast-enter-local-only-vs-confirm", func(t *testing.T) {
		state, first, second, _, secondID := twoPanes(t)
		chord := state.shortcuts.chords.Chord(shortcutBroadcast)
		pressChord(state, chord)
		insertText(state, secondID, "erase startup-config")
		firstBase := len(first.typed())
		secondBase := len(second.typed())

		// Pressing Enter while broadcasting dangerous command must intercept before hitting either shell.
		state.Key(gfx.KeyEvent{Key: gfx.KeyEnter, Target: state.activeTerminalFocusHit()})
		if state.modal != modalCutoverGuard || first.typed()[firstBase:] != "" || second.typed()[secondBase:] != "" {
			t.Fatalf("broadcast enter not intercepted: modal=%v first=%q second=%q",
				state.modal, first.typed()[firstBase:], second.typed()[secondBase:])
		}
		state.Click(hitCutoverSendLocal)
		if state.modal != modalNone || first.typed()[firstBase:] != "" || second.typed()[secondBase:] != "\r" {
			t.Fatalf("SendLocal failed: modal=%v first=%q second=%q",
				state.modal, first.typed()[firstBase:], second.typed()[secondBase:])
		}

		// Now type another dangerous line and confirm broadcast -> hits both panes.
		insertText(state, secondID, "reload")
		firstBase = len(first.typed())
		secondBase = len(second.typed())
		state.Key(gfx.KeyEvent{Key: gfx.KeyEnter, Target: state.activeTerminalFocusHit()})
		if state.modal != modalCutoverGuard {
			t.Fatalf("expected second broadcast enter guard, got modal=%v", state.modal)
		}
		state.Click(hitCutoverConfirm)
		if first.typed()[firstBase:] != "\r" || second.typed()[secondBase:] != "\r" {
			t.Fatalf("confirm broadcast did not reach both panes: first=%q second=%q",
				first.typed()[firstBase:], second.typed()[secondBase:])
		}
	})

	t.Run("settings-toggle", func(t *testing.T) {
		state, _, _, shell := liveSession(t)
		state.Click(hitForkCutoverGuard)
		if !state.cutoverGuardOff {
			t.Fatal("cutover guard toggle did not turn guard off")
		}
		pasteForReview(t, state, "reload")
		if state.modal != modalNone || shell.typed() != "reload" {
			t.Fatalf("disabled cutover guard should pass straight through: modal=%v typed=%q", state.modal, shell.typed())
		}
	})
}

func TestNetOpsOfflineToolsAndTerminalMenuDetection(t *testing.T) {
	sub := classifyToken("10.12.34.5/23", "")
	if got := kinds(sub); !reflect.DeepEqual(got, []actionKind{actionSubnet, actionCopy}) {
		t.Fatalf("CIDR classifyToken = %v", got)
	}
	mac := classifyToken("0050-56ab-cdef", "")
	if got := kinds(mac); !reflect.DeepEqual(got, []actionKind{actionMAC, actionCopy}) || mac[0].detail != "VMware" {
		t.Fatalf("MAC classifyToken = %+v", mac)
	}

	var copied string
	state, _, _, _ := liveSession(t)
	state.options.SetClipboardText = func(s string) error {
		copied = s
		return nil
	}

	// Open Subnet calculator via terminal action on CIDR token.
	state.runAction(&state.sessions[0], sub[0])
	if state.modal != modalNetTools || state.netTools.tab != netToolsTabSubnet {
		t.Fatalf("modal=%v tab=%v", state.modal, state.netTools.tab)
	}
	_, texts := paintedTexts(state)
	if !contains(texts, "10.12.34.0/23") || !contains(texts, "0.0.1.255") {
		t.Fatalf("subnet dialog texts missing expected calculation: %v", texts)
	}
	state.Click(hitNetToolsCopy.At(0))
	if copied != "10.12.34.0/23" {
		t.Fatalf("copied = %q, want %q", copied, "10.12.34.0/23")
	}

	// Open MAC lookup via terminal action on MAC token.
	state.Click(hitNetToolsClose)
	state.runAction(&state.sessions[0], mac[0])
	if state.modal != modalNetTools || state.netTools.tab != netToolsTabMAC {
		t.Fatalf("expected MAC tab preselected, modal=%v tab=%v", state.modal, state.netTools.tab)
	}
	_, texts = paintedTexts(state)
	if !contains(texts, "VMware (00:50:56)") || !contains(texts, "0050.56ab.cdef") {
		t.Fatalf("MAC dialog texts missing expected OUI/Cisco format: %v", texts)
	}
}

func TestNetOpsTFTPPageLifecycleAndPersistence(t *testing.T) {
	root := t.TempDir()
	port := freeWorkbenchUDPPort(t)
	var copied string

	options := testOptions(t)
	options.SetClipboardText = func(s string) error {
		copied = s
		return nil
	}
	state := newTestState(t, options)
	t.Cleanup(func() { state.closeTFTPServer() })

	state.activeSection = sectionHTTPFile
	state.tftpFile.host = "127.0.0.1"
	state.tftpFile.root = root
	state.tftpFile.port = port
	state.httpFileEntered()

	state.Click(hitFileServerTabTFTP)
	if !state.fileServerModeTFTP {
		t.Fatal("clicking TFTP tab did not switch file server mode")
	}
	canvas, _ := paintedTexts(state)
	if _, ok := hitByID(canvas, hitTFTPStart); !ok {
		t.Fatal("TFTP page did not declare start button")
	}

	state.Click(hitTFTPStart)
	if !state.tftpFileRunning() {
		t.Fatalf("TFTP server failed to start: %q", state.tftpFile.notice)
	}
	expectedAddr := fmt.Sprintf("127.0.0.1:%d", port)
	if got := tftpPrimaryAddress(state.tftpFileSnapshot().Addresses); got != expectedAddr {
		t.Fatalf("primary TFTP addr = %q, want %q", got, expectedAddr)
	}

	state.Click(hitTFTPCopyCmd)
	if !strings.Contains(copied, "tftp 127.0.0.1 get") {
		t.Fatalf("copied TFTP command = %q", copied)
	}

	// Verify TFTP settings survive snapshot/restore round-trip.
	state.tftpFile.allowUpload = true
	saved := state.snapshot()
	if saved.TFTPFileRoot != root || saved.TFTPFilePort != int(port) || !saved.TFTPFileUpload {
		t.Fatalf("saved TFTP fields mismatch: %+v", saved)
	}
	state2 := newTestState(t, testOptions(t))
	state2.restore(saved)
	if state2.tftpFile.root != root || state2.tftpFile.port != port || !state2.tftpFile.allowUpload {
		t.Fatalf("restored TFTP fields mismatch: root=%q port=%d upload=%v",
			state2.tftpFile.root, state2.tftpFile.port, state2.tftpFile.allowUpload)
	}

	// Stop server asynchronously and wait for completion.
	state.Click(hitTFTPStop)
	pumpUntil(t, state, "TFTP server stop", func() bool {
		return !state.tftpFileRunning()
	})
}

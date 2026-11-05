package workbench

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// windowKeyRoutes and its pointer and wheel peers deliver an event the way the
// window's Config does: the page's own elements first, then the application's
// handlers.
func windowKeyRoutes(state *State, event gfx.KeyEvent) gfx.EventResult {
	return state.WindowConfig(app.Config{OnKey: state.Key}).OnKey(event)
}

func windowPointerRoutes(state *State, event gfx.PointerEvent) gfx.EventResult {
	return state.WindowConfig(app.Config{OnPointer: state.Pointer}).OnPointer(event)
}

func windowScrollRoutes(state *State, event gfx.ScrollEvent) gfx.EventResult {
	return state.WindowConfig(app.Config{OnScroll: state.Scroll}).OnScroll(event)
}

// hitByID finds the control painted with id. A form field's title is a hit with
// the control's identity too, so the control comes before its label.
func hitByID(canvas *gfx.Canvas, id gfx.ID) (gfx.Hit, bool) {
	if rowLabel, ok := menuRowLabel(id); ok {
		for _, hit := range canvas.Hits() {
			if hit.Role == gfx.RoleMenuItem && hit.Label == rowLabel {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	var label gfx.Hit
	var labelled bool
	for _, hit := range canvas.Hits() {
		if hit.ID != id {
			continue
		}
		if !hit.IsLabel {
			return hit, true
		}
		if !labelled {
			label, labelled = hit, true
		}
	}
	return label, labelled
}

// hitByLabel finds the first painted button with label: a page-owned dialog
// button is named by its place, not by an application identity. The first
// match is the dialog's, because the page declares dialogs before the section
// body is painted; a section can carry a button with the same label.
func hitByLabel(canvas *gfx.Canvas, label string) (gfx.Hit, bool) {
	return hitByLabelSnapshot(canvas.Hits(), label)
}

// hitByLabelSnapshot is hitByLabel over a snapshot's hits.
func hitByLabelSnapshot(hits []gfx.Hit, label string) (gfx.Hit, bool) {
	for _, hit := range hits {
		if hit.Label == label && hit.Role == gfx.RoleButton {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

=======
// The shell is declared by a page of its own, and that page keeps the hit
// identities the central dispatcher names by hand: the window bar above the
// navigation rail, the rail's rows under it, and the slot the sections paint
// into. A bar button never takes focus, so pressing one leaves the keyboard in
// the terminal it was over.
func TestShellPageKeepsBarAndNavigationHits(t *testing.T) {
	state := newTestState(t, testOptions(t))
	canvas, _ := paintedTexts(state)
	if state.chrome.windowPage == nil {
		t.Fatal("the shell is not declared by a page")
	}
	if state.chrome.probePage == nil {
		t.Fatal("the window bar was not measured by its page")
	}

	buttons := []struct {
		id    gfx.ID
		label string
	}{
		{hitHome, state.messages.NavHosts},
		{hitNewTab, state.messages.LabelNewTab},
		{hitWindowLocalTerminal, state.messages.LocalTerminal},
		{hitWindowSettings, state.messages.NavSettings},
	}
	for _, button := range buttons {
		hit := panelHit(t, canvas, button.id)
		if hit.Label != button.label {
			t.Errorf("%q reads %q", button.label, hit.Label)
		}
		if hit.Role != gfx.RoleButton {
			t.Errorf("%q has role %v, want a button", button.label, hit.Role)
		}
		if hit.Focusable {
			t.Errorf("%q takes focus; a bar button must leave the keyboard alone", button.label)
		}
		if hit.Bounds.Y < 0 || hit.Bounds.Y+hit.Bounds.Height > windowBarHeight {
			t.Errorf("%q is outside the window bar: %+v", button.label, hit.Bounds)
		}
	}

	rows := []struct {
		id       gfx.ID
		label    string
		selected bool
	}{
		{hitHosts, state.messages.NavHosts, true},
		{hitSettings, state.messages.NavSettings, false},
	}
	for _, row := range rows {
		hit := panelHit(t, canvas, row.id)
		if hit.Label != row.label {
			t.Errorf("%q reads %q", row.label, hit.Label)
		}
		if hit.Role != gfx.RoleMenuItem {
			t.Errorf("%q has role %v, want a menu item", row.label, hit.Role)
		}
		if hit.Selected != row.selected {
			t.Errorf("%q selected=%t, want %t", row.label, hit.Selected, row.selected)
		}
		if hit.Bounds.X < 0 || hit.Bounds.X+hit.Bounds.Width > navigationWidth || hit.Bounds.Y < windowBarHeight {
			t.Errorf("%q is outside the navigation rail: %+v", row.label, hit.Bounds)
		}
	}

	slot := state.chrome.workspaceSlot.Rect()
	if slot.Width <= 0 || slot.Height <= 0 {
		t.Fatalf("the shell recorded no workspace slot: %+v", slot)
	}
	window := state.windowRect()
	if slot.X < navigationWidth {
		t.Errorf("the workspace slot overlaps the navigation rail: %+v", slot)
	}
	if slot.X+slot.Width > window.Width || slot.Y+slot.Height > window.Height {
		t.Errorf("the workspace slot spills out of the window: %+v in %+v", slot, window)
	}
}

func TestChromeHasOnlyTheControlsThatDoSomething(t *testing.T) {
	state := newTestState(t, testOptions(t))
	canvas, texts := paintedTexts(state)

	// "Session Logs" is a real page now, so its sidebar row is expected; a
	// substring check for "Logs" would fail on it, which is why it is gone from
	// this list of controls nothing answers to.
	for _, gone := range []string{"Vaults", "SFTP", "Scripts"} {
		if contains(texts, gone) {
			t.Errorf("%q is still painted", gone)
		}
	}
	// Every painted hit is one the state handles; none is a decoration waiting
	// for a feature.
	wanted := map[gfx.ID]bool{
		hitHosts: true, hitWorkspaces: true, hitHTTPFile: true, hitKeychain: true, hitProxies: true, hitPortForwarding: true,
		hitKnownHosts: true, hitSnippets: true, hitNotes: true, hitSettings: true, hitWindowSettings: true, hitWindowLocalTerminal: true, hitTerminalOnlyToggle: true, hitSearch: true, hitConnect: true,
		hitAddHost: true, hitHostsLocalTerminal: true, hitHostFilterAll: true, hitImportMenu: true, hitTheme: true, hitHome: true, hitNewTab: true,
		hitGitHub: true, hitLogColoring: true,
	}
	// A development build also declares the component gallery.
	for _, id := range devOnlyShellHits() {
		wanted[id] = true
	}
	for _, hit := range canvas.Hits() {
		// The window chrome is what the shell declares itself; everything else
		// (host rows, the palette, the assistant, the menus) is another place's.
		if hit.ID.Scope() != shellHits || hit.Block {
			continue
		}
		if !wanted[hit.ID] {
			t.Errorf("unexpected hit %d (%q)", hit.ID, hit.Label)
		}
		delete(wanted, hit.ID)
	}
	for id := range wanted {
		t.Errorf("hit %d is not painted", id)
	}
}

// The window bar has a GitHub button beside the other icon buttons: it names
// itself like the rest and opens the project's page in the browser.
func TestWindowBarGitHubButtonOpensTheRepository(t *testing.T) {
	state := newTestState(t, testOptions(t))
	var opened []string
	state.options.OpenURL = func(url string) error { opened = append(opened, url); return nil }

	canvas, _ := paintedTexts(state)
	hit, ok := hitByID(canvas, hitGitHub)
	if !ok {
		t.Fatal("the window bar does not paint a GitHub button")
	}
	if hit.Label != state.messages.LabelGitHub || hit.Hint != state.messages.LabelGitHub {
		t.Fatalf("the button reads %q with hint %q", hit.Label, hit.Hint)
	}

	state.Click(hitGitHub)
	if len(opened) != 1 || opened[0] != aboutRepoURL {
		t.Fatalf("the button opened %v, want %q", opened, aboutRepoURL)
	}
}

// The window bar has the log-coloring switch beside the theme button: it names
// the state a press leads to, colors nothing while it is off, and the choice
// survives a restart.
func TestWindowBarLogColoringSwitchFlipsAndStays(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	if !state.highlights.Empty() {
		t.Fatal("coloring is compiled although it ships off")
	}
	canvas, _ := paintedTexts(state)
	hit, ok := hitByID(canvas, hitLogColoring)
	if !ok {
		t.Fatal("the window bar does not paint a log-coloring button")
	}
	if hit.Label != state.messages.LabelHighlightingOn {
		t.Fatalf("the button reads %q", hit.Label)
	}
	state.Click(hitLogColoring)
	if state.highlights.Empty() {
		t.Fatal("the press left nothing compiled")
	}
	canvas, _ = paintedTexts(state)
	hit, _ = hitByID(canvas, hitLogColoring)
	if hit.Label != state.messages.LabelHighlightingOff {
		t.Fatalf("after the press the button reads %q", hit.Label)
	}
	if restarted := newTestState(t, options); restarted.highlights.Empty() {
		t.Fatal("the choice was not kept")
	}
}

func TestHostActionsAppearOnlyWhileSomethingIsChecked(t *testing.T) {
	state := newTestState(t, testOptions(t))
	actions := []gfx.ID{hitExportHosts, hitEditHost, hitCopyHost, hitMoveHostGroup, hitDeleteHost}
	canvas, _ := paintedTexts(state)
	for _, id := range actions {
		if _, ok := hitByID(canvas, id); ok {
			t.Errorf("action %d is painted with nothing checked", id)
		}
	}
	state.Click(hitHostCheckList.At(int(state.hosts[0].ID)))
	canvas, _ = paintedTexts(state)
	for _, id := range actions {
		if _, ok := hitByID(canvas, id); !ok {
			t.Errorf("action %d is not painted with a host checked", id)
		}
	}
	state.Click(hitHostCheckList.At(int(state.hosts[0].ID)))
	canvas, _ = paintedTexts(state)
	if _, ok := hitByID(canvas, hitDeleteHost); ok {
		t.Error("the actions stayed after the last check was removed")
	}
}

// narrowSection paints the state with the assistant panel as wide as it goes,
// which leaves the section beside it the least room it promises: about 345px on
// a 1262-wide window, the narrowest a real window can put a section in.
func narrowSection(t *testing.T, state *State) (*gfx.Canvas, []string) {
	t.Helper()
	state.ai.open = true
	state.ai.panelWidth = 5000
	return paintAt(state, gfx.Size{Width: 1262, Height: 900})
}

// headerHit is the control with id nearest the top: a section paints some of its
// buttons twice, once in its header and once in its empty state.
func headerHit(t *testing.T, canvas *gfx.Canvas, id gfx.ID) gfx.Hit {
	t.Helper()
	var found gfx.Hit
	first := true
	for _, hit := range canvas.Hits() {
		if hit.ID == id && (first || hit.Bounds.Y < found.Bounds.Y) {
			found, first = hit, false
		}
	}
	if first {
		t.Fatalf("hit %d is not painted", id)
	}
	return found
}

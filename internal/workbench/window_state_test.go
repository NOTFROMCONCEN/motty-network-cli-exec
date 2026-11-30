package workbench

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/buildinfo"
	"motty/internal/configstore"
)

func windowStateOptions(dir string) Options {
	return Options{
		KnownHostsPath:      filepath.Join(dir, "known_hosts"),
		StatePath:           filepath.Join(dir, "config.db"),
		RememberWindowFrame: true,
	}
}

// TestWindowFrameSurvivesRestart proves that where the first window was is
// written before the state closes and read back when the next window opens.
func TestWindowFrameSurvivesRestart(t *testing.T) {
	dir := testProfileDir(t)
	options := windowStateOptions(dir)
	frame := gfx.Rect{X: 120, Y: 80, Width: 1234, Height: 777}

	state := newTestState(t, options)
	state.NoteWindowFrame(frame)
	state.closeWindowChrome()
	state.Close()

	reopened := newTestState(t, options)
	got, ok := reopened.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("restored frame = %+v, %t; want %+v", got, ok, frame)
	}
}

// TestMinimizedWindowFrameDoesNotReplaceTheLastUsableFrame proves the window
// manager's small off-screen rectangle, reported when the window is minimized,
// never becomes the frame the next launch restores. Windows can deliver the
// move before it tells the application the window is minimized.
func TestMinimizedWindowFrameDoesNotReplaceTheLastUsableFrame(t *testing.T) {
	dir := testProfileDir(t)
	options := windowStateOptions(dir)
	frame := gfx.Rect{X: 120, Y: 80, Width: 1234, Height: 777}
	minimized := gfx.Rect{X: -32000, Y: -32000, Width: 160, Height: 28}

	state := newTestState(t, options)
	state.NoteWindowFrame(frame)
	state.NoteWindowFrame(minimized)
	state.closeWindowChrome()
	state.Close()

	reopened := newTestState(t, options)
	got, ok := reopened.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("restored frame = %+v, %t; want the last usable frame %+v", got, ok, frame)
	}
}

// TestRestoredUnusableFrameIsIgnored proves a record an older build filled with
// the minimized rectangle does not open the window in the corner at a size it
// could never have had.
func TestRestoredUnusableFrameIsIgnored(t *testing.T) {
	state := newTestState(t, Options{})
	state.restoreWindowFrame(gfx.Rect{X: -32000, Y: -32000, Width: 160, Height: 28})
	if got, ok := state.RestoredWindowFrame(); ok {
		t.Fatalf("restored frame = %+v, want no frame", got)
	}
}

// TestWindowMaximizedSurvivesRestart proves that maximizing a remembered window
// persists alongside its floating frame, and unmaximizing clears it without
// losing the floating frame.
func TestWindowMaximizedSurvivesRestart(t *testing.T) {
	dir := testProfileDir(t)
	options := windowStateOptions(dir)
	frame := gfx.Rect{X: 120, Y: 80, Width: 1234, Height: 777}

	state := newTestState(t, options)
	state.NoteWindowFrame(frame)
	state.SetWindowMaximized(true)
	state.closeWindowChrome()
	state.Close()

	reopened := newTestState(t, options)
	got, ok := reopened.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("restored frame = %+v, %t; want %+v", got, ok, frame)
	}
	if !reopened.RestoredWindowMaximized() {
		t.Fatal("RestoredWindowMaximized = false, want true")
	}

	reopened.SetWindowMaximized(false)
	reopened.closeWindowChrome()
	reopened.Close()

	restored := newTestState(t, options)
	got, ok = restored.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("frame after unmaximize = %+v, %t; want %+v", got, ok, frame)
	}
	if restored.RestoredWindowMaximized() {
		t.Fatal("RestoredWindowMaximized = true after unmaximize, want false")
	}
}

// TestMinimizedWindowHidesRemoteDesktops proves the minimized state reaches the
// visibility rule that stops a remote desktop's stream.
func TestMinimizedWindowHidesRemoteDesktops(t *testing.T) {
	state := newTestState(t, Options{})
	invalidations := 0
	state.options.Invalidate = func() { invalidations++ }
	state.activeSection = sectionTerminal
	session := &Session{ID: 1}

	state.SetWindowMinimized(true)
	if !state.WindowMinimized() {
		t.Fatal("WindowMinimized did not follow the callback")
	}
	if invalidations != 1 {
		t.Fatalf("invalidations = %d, want 1", invalidations)
	}
	if state.desktopVisible(session) {
		t.Fatal("a minimized window's desktop is visible")
	}
	state.SetWindowMinimized(false)
	if state.WindowMinimized() {
		t.Fatal("WindowMinimized did not follow the restore")
	}
}

// TestWindowFrameSurvivesDropWindowRecord proves that quitting without keeping
// windows drops the window's session record while preserving the remembered
// window size, position and maximized state for the next launch.
func TestWindowFrameSurvivesDropWindowRecord(t *testing.T) {
	path := windowsOnOneStorePaths(t)
	dir := filepath.Dir(path)
	options := windowStateOptions(dir)
	options.WindowID = 1

	frame := gfx.Rect{X: 120, Y: 80, Width: 1620, Height: 940}
	dialer, firstOpts := newWorld(t)
	firstOpts.StatePath = path
	firstOpts.KnownHostsPath = filepath.Join(dir, "known_hosts")
	firstOpts.WindowID = 1
	firstOpts.RememberWindowFrame = true
	state := newTestState(t, firstOpts)
	liveTab(t, state, dialer, 0)
	state.NoteWindowFrame(frame)
	state.SetWindowMaximized(true)
	state.Close()
	state.DropWindowRecord()

	count, err := RestoreWindowCount(path)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("RestoreWindowCount = %d, want 1", count)
	}

	reopened := newTestState(t, options)
	if len(reopened.sessions) != 0 {
		t.Fatalf("reopened sessions = %d, want 0 after DropWindowRecord", len(reopened.sessions))
	}
	got, ok := reopened.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("restored frame = %+v, %t; want %+v", got, ok, frame)
	}
	if !reopened.RestoredWindowMaximized() {
		t.Fatal("RestoredWindowMaximized = false, want true")
	}

	nextFrame := gfx.Rect{X: 200, Y: 110, Width: 1280, Height: 820}
	reopened.SetWindowMaximized(false)
	reopened.NoteWindowFrame(nextFrame)
	reopened.Close()
	reopened.DropWindowRecord()

	afterUnmax := newTestState(t, options)
	got, ok = afterUnmax.RestoredWindowFrame()
	if !ok || got != nextFrame {
		t.Fatalf("restored frame after unmaximize + drop = %+v, %t; want %+v", got, ok, nextFrame)
	}
	if afterUnmax.RestoredWindowMaximized() {
		t.Fatal("RestoredWindowMaximized = true after unmaximize + drop, want false")
	}
}

// TestSecondaryWindowDoesNotEraseRememberedWindowFrame proves a window that
// does not remember its own placement keeps the main window's saved frame
// intact even when it saves settings or hits a full save.
func TestSecondaryWindowDoesNotEraseRememberedWindowFrame(t *testing.T) {
	dir := t.TempDir()
	firstOptions := windowStateOptions(dir)
	firstOptions.WindowID = 1
	frame := gfx.Rect{X: 140, Y: 90, Width: 1580, Height: 910}

	first := newTestState(t, firstOptions)
	first.NoteWindowFrame(frame)
	first.SetWindowMaximized(true)
	first.save()

	secondOptions := windowStateOptions(dir)
	secondOptions.RememberWindowFrame = false
	secondOptions.WindowID = 2
	second := newTestState(t, secondOptions)
	second.setNotifications(false)
	second.save()
	second.Close()
	second.DropWindowRecord()

	first.Close()
	first.DropWindowRecord()

	reopened := newTestState(t, firstOptions)
	got, ok := reopened.RestoredWindowFrame()
	if !ok || got != frame {
		t.Fatalf("restored frame = %+v, %t; want %+v", got, ok, frame)
	}
	if !reopened.RestoredWindowMaximized() {
		t.Fatal("RestoredWindowMaximized = false, want true")
	}
}

// TestLegacyWindowRecordFrameMigratesOnFirstWindow proves that a frame saved
// inside window-1 by an older build is preserved even if the user immediately
// quits without keeping windows on the first run after upgrading.
func TestLegacyWindowRecordFrameMigratesOnFirstWindow(t *testing.T) {
	dir := t.TempDir()
	options := windowStateOptions(dir)
	options.WindowID = 1

	store, err := configstore.Open(options.StatePath, configFormat)
	if err != nil {
		t.Fatal(err)
	}
	legacyState, _ := json.Marshal(map[string]any{
		"window_width":     1111,
		"window_height":    777,
		"window_maximized": true,
	})
	legacyWindow, _ := json.Marshal(map[string]any{
		"window_x":      150,
		"window_y":      90,
		"window_width":  1555,
		"window_height": 888,
		"workspace":     "terminal",
	})
	if _, err := store.Commit(configstore.Change{Local: map[string][]byte{
		localKey:                            legacyState,
		windowKey(1, buildinfo.Development): legacyWindow,
	}}); err != nil {
		store.Close()
		t.Fatal(err)
	}
	store.Close()

	state := newTestState(t, options)
	want := gfx.Rect{X: 150, Y: 90, Width: 1555, Height: 888}
	got, ok := state.RestoredWindowFrame()
	if !ok || got != want {
		t.Fatalf("migrated frame = %+v, %t; want %+v", got, ok, want)
	}
	if state.RestoredWindowMaximized() {
		t.Fatal("migrated maximized = true, want false from legacy window-1")
	}

	state.Close()
	state.DropWindowRecord()

	reopened := newTestState(t, options)
	got, ok = reopened.RestoredWindowFrame()
	if !ok || got != want {
		t.Fatalf("frame after drop = %+v, %t; want %+v", got, ok, want)
	}
	if reopened.RestoredWindowMaximized() {
		t.Fatal("maximized after drop = true, want false")
	}
}

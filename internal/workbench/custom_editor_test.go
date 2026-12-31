package workbench

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestSFTPFileSettingsDefaultsRestoreAndPersistLocally(t *testing.T) {
	options := freshOptions(t)
	state := newTestState(t, options)
	if state.customEditorPath != "" {
		t.Fatalf("default editor path = %q, want empty", state.customEditorPath)
	}

	state.customEditorPath = filepath.Join(t.TempDir(), "Editor 空格.exe")
	state.defaultEditor = editorCustom
	state.save()

	saved, _, err := loadState(state.options.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.CustomEditorPath != state.customEditorPath || saved.DefaultEditor != string(editorCustom) {
		t.Fatalf("saved = editor %q/%q", saved.CustomEditorPath, saved.DefaultEditor)
	}
	restarted := newTestState(t, options)
	if restarted.customEditorPath != state.customEditorPath || restarted.defaultEditor != editorCustom {
		t.Fatalf("restored = editor %q/%q", restarted.customEditorPath, restarted.defaultEditor)
	}
	for _, field := range []string{"custom_editor_path"} {
		if syncedSettings[field] {
			t.Errorf("%s was classified as a synchronized setting", field)
		}
	}
}

func TestCustomEditorPathRequiresAnAbsoluteApplication(t *testing.T) {
	for _, value := range []string{"", "relative.exe", "C:\\bad\x00.exe", "C:\\bad\n.exe"} {
		if validCustomEditorPath(value) {
			t.Errorf("validCustomEditorPath(%q) = true", value)
		}
	}
	absolute := filepath.Join(t.TempDir(), "Editor With Spaces.exe")
	if !validCustomEditorPath(absolute) {
		t.Fatalf("valid absolute executable rejected: %q", absolute)
	}
	for _, suffix := range []string{"\t", "\x7f"} {
		if validCustomEditorPath(absolute + suffix) {
			t.Errorf("a path with control character %q was accepted", suffix)
		}
	}
	if customEditorExtension() == ".exe" && validCustomEditorPath(strings.TrimSuffix(absolute, ".exe")+".cmd") {
		t.Fatal("a non-.exe program was accepted on Windows")
	}
}

func TestCustomEditorCancellationAndFailureKeepThePreviousChoice(t *testing.T) {
	options := freshOptions(t)
	options.OpenFiles = func(app.OpenFileOptions) ([]string, error) { return nil, app.ErrCanceled }
	state := newTestState(t, options)
	state.defaultEditor = editorZed
	state.customEditorPath = ""

	state.chooseCustomEditor()
	if state.defaultEditor != editorZed || state.customEditorPath != "" {
		t.Fatalf("cancel changed the editor to %q/%q", state.defaultEditor, state.customEditorPath)
	}

	options.OpenFiles = func(app.OpenFileOptions) ([]string, error) { return nil, errors.New("picker failed") }
	state.chooseCustomEditor()
	if state.defaultEditor != editorZed || state.customEditorPath != "" {
		t.Fatalf("picker failure changed the editor to %q/%q", state.defaultEditor, state.customEditorPath)
	}
}

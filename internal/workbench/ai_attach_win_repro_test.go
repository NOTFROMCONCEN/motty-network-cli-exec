//go:build windows

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"motty/internal/ai/llm"
)

// Temporary Windows reproduction of the paperclip picker flow, which the
// upstream suite only runs on !windows targets.
func TestWinReproPaperclipAttachesChosenFile(t *testing.T) {
	state, _ := assistantTestSession(t, &scriptedModel{turn: func(int, llm.Request) []llm.Event { return textTurn("x") }})
	state.Paint(&gfx.Canvas{}, panelWide)
	state.Click(hitAIToggle)
	paintAt(state, panelWide)

	path := filepath.Join(t.TempDir(), "新建文本文档.txt")
	if err := os.WriteFile(path, []byte("hello attachment\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state.options.OpenFiles = func(options app.OpenFileOptions) ([]string, error) {
		return []string{path}, nil
	}
	canvas, _ := paintAt(state, panelWide)
	state.Click(panelHit(t, canvas, hitAIAttach).ID)
	pumpUntil(t, state, "the files to be read", func() bool { return state.ai.attaching == 0 })
	if len(state.ai.attachments) != 1 {
		t.Fatalf("attachments = %+v, notice = %q", state.ai.attachments, state.ai.notice)
	}
	if state.ai.attachments[0].file.Name != "新建文本文档.txt" {
		t.Fatalf("name = %q", state.ai.attachments[0].file.Name)
	}
	// The chip must actually be laid out and declared for the paint.
	canvas, _ = paintAt(state, panelWide)
	if state.ai.panel.chipRows == 0 {
		t.Fatal("chipRows = 0 after attach; the chip would never paint")
	}
	_ = canvas
}

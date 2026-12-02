package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFormattingToolbarPreferencePersistsAndReclaimsSpace(t *testing.T) {
	a := testApp(t)
	a.createNote("Keep the document body", "Toolbar preference")
	n := a.current
	tt := ui.NewTester(a.view, 1280, 820)
	for range 3 {
		tt.Frame()
	}
	if !a.formattingToolbarVisible() || !tt.HasText("Paragraph style") {
		t.Fatal("existing libraries must show the toolbar by default")
	}
	before := a.pageViewport
	tt.Key(ui.Cmd, ui.KeyComma)
	click(t, tt, "Editor")
	click(t, tt, "Show formatting toolbar")
	click(t, tt, "Back from settings")
	for range 3 {
		tt.Frame()
	}
	if a.formattingToolbarVisible() || tt.HasText("Paragraph style") || a.pageViewport.H <= before.H || a.pageViewport.Y >= before.Y {
		t.Fatal("hiding the toolbar did not reclaim its space", before, a.pageViewport)
	}
	reopened, err := newApp(a.lib.Dir)
	if err != nil || reopened.formattingToolbarVisible() {
		t.Fatal("toolbar preference was lost on restart", err)
	}
	for _, mode := range []string{"Read", "Source", "Split", "Write"} {
		a.changeMode(mode)
		tt.Frame()
		if tt.HasText("Paragraph style") {
			t.Fatal("changing modes restored a hidden toolbar", mode)
		}
	}
	click(t, tt, "Document actions")
	click(t, tt, "Show formatting toolbar")
	if !a.formattingToolbarVisible() || !tt.HasText("Paragraph style") {
		t.Fatal("document menu did not restore the toolbar")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	reopened, err = newApp(a.lib.Dir)
	if err != nil || reopened.formattingToolbarVisible() || tt.HasText("Paragraph style") {
		t.Fatal("shortcut did not save the same preference", err)
	}
	if a.current != n || n.Source != "Keep the document body" {
		t.Fatal("toolbar preference modified the document")
	}
}

func TestFormattingToolbarPreferenceSyncAndRollback(t *testing.T) {
	a := testApp(t)
	b, err := newApp(a.lib.Dir)
	if err != nil {
		t.Fatal(err)
	}
	previous := appWindows
	appWindows = []*app{a, b}
	t.Cleanup(func() { appWindows = previous })
	a.setFormattingToolbarVisible(false)
	if a.formattingToolbarVisible() || b.formattingToolbarVisible() {
		t.Fatal("toolbar preference did not synchronize sibling windows")
	}
	b.setFormattingToolbarVisible(true)
	if !a.formattingToolbarVisible() || !b.formattingToolbarVisible() {
		t.Fatal("sibling window could not restore the toolbar")
	}
	if err := os.WriteFile(filepath.Join(a.lib.Dir, "settings.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.setFormattingToolbarVisible(false)
	if !a.formattingToolbarVisible() || !b.formattingToolbarVisible() || a.problem == "" {
		t.Fatal("failed save changed the active toolbar preference")
	}
}

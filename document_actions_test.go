package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDocumentActionsMenuLayoutAndDismissal(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		for _, appearance := range []string{"Light", "Dark"} {
			t.Run(language+"/"+appearance, func(t *testing.T) {
				a := testApp(t)
				a.lib.Settings.Language, a.lib.Settings.Appearance = language, appearance
				a.createNote("Keep this body", "Menu document")
				tt := ui.NewTester(a.view, 1280, 820)
				for _, size := range [][2]int{{1280, 820}, {1000, 620}} {
					tt.SetSize(size[0], size[1])
					click(t, tt, a.tr("Document actions"))
					if a.renameOpen || tt.HasText(a.tr("Note name")) || tt.HasText(a.tr("Page width")) {
						t.Fatal("more button opened the old dialog or exposed page width")
					}
					first, ok := tt.AccessByRole(ui.RoleMenuItem, a.tr("Document details"))
					button, _ := tt.Find(a.tr("Document actions"))
					if !ok || first.Bounds.X < float32(size[0])-330 || first.Bounds.Y < button.Y+button.H {
						t.Fatal("menu is not anchored below the trailing button", first, button)
					}
					if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" && size[0] == 1280 {
						saveImage(t, tt, filepath.Join(dir, "document-actions-"+language+"-"+appearance+".png"))
					}
					tt.Key(0, ui.KeyEscape)
					if _, ok := tt.AccessByRole(ui.RoleMenuItem, a.tr("Document details")); ok {
						t.Fatal("Escape did not dismiss the menu")
					}
					click(t, tt, a.tr("Document actions"))
					tt.ClickAt(250, 400)
					if _, ok := tt.AccessByRole(ui.RoleMenuItem, a.tr("Document details")); ok {
						t.Fatal("outside click did not dismiss the menu")
					}
				}
			})
		}
	}
}

func TestDocumentActionsMenuTogglesAndRoutes(t *testing.T) {
	a := testApp(t)
	a.createNote("Unchanged source", "Actions")
	n := a.current
	tt := ui.NewTester(a.view, 1280, 900)
	choose := func(label string) {
		t.Helper()
		click(t, tt, "Document actions")
		click(t, tt, label)
	}
	for _, label := range []string{"Read mode", "Focus mode", "Show outline", "Show formatting toolbar", "Favorite", "Pin to top"} {
		for range 2 {
			mode, focus, outline, toolbar, star, pin := a.mode, a.focus, a.outline, a.formattingToolbarVisible(), n.Starred, n.Pinned
			choose(label)
			changed := map[string]bool{
				"Read mode": a.mode != mode, "Focus mode": a.focus != focus,
				"Show outline": a.outline != outline, "Show formatting toolbar": a.formattingToolbarVisible() != toolbar,
				"Favorite": n.Starred != star, "Pin to top": n.Pinned != pin,
			}
			if !changed[label] || n.Source != "Unchanged source" {
				t.Fatal("menu toggle failed or modified document text", label)
			}
		}
	}
	// Clicking the switch end of a row and using the keyboard each toggle once.
	click(t, tt, "Document actions")
	item, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "Show outline")
	if !ok {
		t.Fatal("outline menu item has no accessible checked state")
	}
	before := a.outline
	r := item.Bounds
	tt.ClickAt(r.X+r.W-15, r.Y+r.H/2)
	if a.outline == before {
		t.Fatal("clicking the switch did not toggle the row")
	}
	click(t, tt, "Document actions")
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.mode != "Read" {
		t.Fatal("keyboard menu activation did not enter reading mode")
	}
	choose("Document details")
	if !a.renameOpen || !tt.HasText("Document icon") || tt.HasText("Page width") {
		t.Fatal("details did not preserve metadata controls or still contains width")
	}
	click(t, tt, "Cancel")
	choose("Move…")
	if !a.moveOpen || a.target != n {
		t.Fatal("move lost the active document")
	}
	click(t, tt, "Cancel")
	choose("History…")
	if !a.historyOpen {
		t.Fatal("history did not open")
	}
	click(t, tt, "Close")
	choose("Choose cover…")
	if !a.coverPickerOpen || a.coverPickerID != n.ID {
		t.Fatal("cover picker lost the active document")
	}
	click(t, tt, "Close cover picker")
	choose("Export")
	if !a.exportOpen {
		t.Fatal("export did not open")
	}
	tt.Key(0, ui.KeyEscape)
	choose("Find")
	if !a.findOpen {
		t.Fatal("find did not open")
	}
}

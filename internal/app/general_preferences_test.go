package app

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNewDocumentTypesAndRememberLast(t *testing.T) {
	a := testApp(t)
	for _, kind := range []string{"Markdown", "MDX", "DocxXML"} {
		a.createBlankNote(kind, "Work", "")
		n := a.current
		wantFormat, wantExt := "markdown", ".md"
		if kind == "MDX" {
			wantExt = ".mdx"
		}
		if kind == "DocxXML" {
			wantFormat, wantExt = "xml", ".xml"
		}
		if n == nil || n.Format != wantFormat || filepath.Ext(n.FileName) != wantExt || n.Folder != "Work" {
			t.Fatal("new document type was not applied", kind, n)
		}
		n.Title = "Renamed " + kind
		if err := a.lib.Save(n); err != nil || filepath.Ext(n.FileName) != wantExt {
			t.Fatal("renaming changed the document type", kind, err)
		}
		a.createNote("", "")
		if a.current.Format != wantFormat || filepath.Ext(a.current.FileName) != wantExt {
			t.Fatal("last type was not remembered", kind)
		}
	}
	a.setStringPreference(&a.lib.Settings.NewNoteType, "Markdown")
	a.createNote("", "")
	if a.current.Format != "markdown" || filepath.Ext(a.current.FileName) != ".md" {
		t.Fatal("fixed default ignored")
	}
	a.lib.Settings.NewNoteType = "DocxXML"
	a.createNote("# Imported text", "Supplied source")
	if a.current.Format != "markdown" || a.current.Source != "# Imported text" {
		t.Fatal("default type reinterpreted supplied Markdown")
	}
	reopened, err := newApp(a.lib.Dir)
	if err != nil || reopened.lib.Settings.LastNewNoteType != "Markdown" {
		t.Fatal("type memory did not persist", err)
	}
}

func TestStartupDocumentPreference(t *testing.T) {
	a := testApp(t)
	a.createNote("First body", "First")
	first := a.current
	a.createNote("Second body", "Second")
	second := a.current
	a.openNote(first)
	a.setStringPreference(&a.lib.Settings.StartupView, "Last document")
	b, err := newApp(a.lib.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b.restoreStartupDocument()
	if b.current == nil || b.current.ID != first.ID {
		t.Fatal("startup did not restore last opened document")
	}
	b.openNote(b.lib.Get(second.ID))
	b.restoreStartupDocument()
	if b.current.ID != second.ID {
		t.Fatal("startup replaced explicit file open")
	}
	b.home("All notes")
	b.lib.Settings.StartupView = "Library"
	b.restoreStartupDocument()
	if b.current != nil {
		t.Fatal("library startup opened a document")
	}
	b.lib.Settings.StartupView = "Last document"
	b.lib.Get(second.ID).External = filepath.Join(t.TempDir(), "missing.md")
	b.restoreStartupDocument()
	if b.current == nil || b.current.ID != first.ID {
		t.Fatal("missing external document prevented startup fallback")
	}
	b.home("All notes")
	for _, n := range b.lib.Notes {
		n.Deleted = true
	}
	b.restoreStartupDocument()
	if b.current != nil {
		t.Fatal("startup opened a deleted document")
	}
}

func TestWorkflowPreferencesSyncAndRollback(t *testing.T) {
	a := testApp(t)
	b, err := newApp(a.lib.Dir)
	if err != nil {
		t.Fatal(err)
	}
	previous := appWindows
	appWindows = []*app{a, b}
	t.Cleanup(func() { appWindows = previous })
	a.setStringPreference(&a.lib.Settings.StartupView, "Last document")
	a.setBoolPreference(&a.lib.Settings.AutoSpace, true)
	if b.lib.Settings.StartupView != "Last document" || !b.lib.Settings.AutoSpace {
		t.Fatal("workflow preferences did not synchronize sibling windows")
	}
	if err := os.WriteFile(filepath.Join(a.lib.Dir, "settings.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.setStringPreference(&a.lib.Settings.StartupView, "Library")
	a.setBoolPreference(&a.lib.Settings.AutoSpace, false)
	if a.lib.Settings.StartupView != "Last document" || !a.lib.Settings.AutoSpace || a.problem == "" {
		t.Fatal("failed save changed the active workflow preferences")
	}
	if b.lib.Settings.StartupView != "Last document" || !b.lib.Settings.AutoSpace {
		t.Fatal("failed save changed sibling preferences")
	}
}

func TestFolderCompactHeightAndHoverReturns(t *testing.T) {
	a := homeFixture(t)
	// Keep the comparison document visible even in the three-column layout.
	a.lib.Notes[0].Pinned = true
	tt := ui.NewTester(a.view, 1280, 900)
	for _, width := range []int{1000, 1280, 2560} {
		tt.SetSize(width, 900)
		card, ok := tt.Find("Open folder Examples")
		if !ok || math.Abs(float64(card.H/card.W-1.2)) > .01 {
			t.Fatal("folder lost its compact preview height", width, card)
		}
		note, ok := tt.Find("Note Welcome to Mory")
		if !ok || math.Abs(float64(note.H-card.H)) > .01 {
			t.Fatal("folder and document cards do not align", width, card, note)
		}
		initial := append([]byte(nil), tt.Image().Pix...)
		tt.Move(card.X+card.W/2, card.Y+card.H/2)
		tt.Advance(300 * time.Millisecond)
		hovered, _ := tt.Find("Open folder Examples")
		if hovered != card {
			t.Fatal("hover moved the folder hit target", card, hovered)
		}
		if bytes.Equal(initial, tt.Image().Pix) {
			t.Fatal("hover did not animate the folder")
		}
		if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" && width == 1280 {
			saveImage(t, tt, filepath.Join(dir, "folder-hover.png"))
		}
		tt.Move(2, 2)
		tt.Advance(300 * time.Millisecond)
		if !bytes.Equal(initial, tt.Image().Pix) {
			t.Fatal("folder did not return to its resting appearance", width)
		}
		if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" && width == 1280 {
			saveImage(t, tt, filepath.Join(dir, "folder-rest.png"))
		}
	}
}

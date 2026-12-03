package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBoardInlineExpandedDocumentFlow(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			a.lib.Settings.Language = language
			a.createBlankNote("Markdown", "", "")
			a.openBoard(nil)
			tt := ui.NewTester(a.view, 1280, 820)
			if _, ok := tt.Find(a.tr("Board canvas")); !ok {
				t.Fatal("inline canvas missing")
			}
			click(t, tt, a.tr("Rectangle"))
			r, _ := tt.Find(a.tr("Board canvas"))
			nativeBoardDragAt(tt, r, 50, 45, 180, 120)
			click(t, tt, a.tr("Expand"))
			if a.board == nil || !a.board.expanded {
				t.Fatal("expand did not preserve session")
			}
			click(t, tt, a.tr("Collapse"))
			if a.board == nil || a.board.expanded {
				t.Fatal("collapse failed")
			}
			click(t, tt, a.tr("Done"))
			if a.board != nil {
				t.Fatal(a.problem)
			}
			if _, ok := tt.Find(a.tr("Drawing preview")); !ok {
				t.Fatal("preview missing")
			}
			click(t, tt, a.tr("Edit drawing"))
			if len(a.board.editor.Scene().Elements) != 1 {
				t.Fatal("scene lost on reopen")
			}
			click(t, tt, a.tr("Done"))
			click(t, tt, a.tr("Expand drawing"))
			if !a.board.expanded {
				t.Fatal("preview expand failed")
			}
			click(t, tt, a.tr("Back to document"))
			if a.board != nil {
				t.Fatal("back did not save")
			}
			a.changeMode("Read")
			tt.Frame()
			if _, ok := tt.Find(a.tr("Edit drawing")); ok {
				t.Fatal("read mode offers editing")
			}
		})
	}
}

func TestBoardViewSaveFailureRetainsEditor(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("Markdown", "", "")
	a.openBoard(nil)
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Rectangle")
	r, _ := tt.Find("Board canvas")
	nativeBoardDragAt(tt, r, 50, 45, 180, 120)
	a.board.expanded = true
	tt.Frame()
	assets := filepath.Join(a.assetRoot(), "assets")
	moved := assets + "-held"
	if err := os.Rename(assets, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assets, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "Done")
	if a.board == nil {
		t.Fatal("failed save discarded editor")
	}
	if err := os.Remove(assets); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, assets); err != nil {
		t.Fatal(err)
	}
	// The existing application error dialog is dismissed before retrying.
	a.problem = ""
	tt.Frame()
	click(t, tt, "Retry")
	click(t, tt, "Done")
	if a.board != nil {
		t.Fatal("retry did not finish", a.problem)
	}
}

func TestBoardSessionCoalescesDocumentUndo(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("Markdown", "", "")
	a.openBoard(nil)
	id, original := a.board.blockID, a.board.path
	boardDocumentAddRectangle(t, a, "one")
	if !a.save() {
		t.Fatal(a.problem)
	}
	boardDocumentAddRectangle(t, a, "two")
	if !a.finishBoard() {
		t.Fatal(a.problem)
	}
	if !a.blockEditor.doc.Undo() {
		t.Fatal("missing undo")
	}
	a.captureBlocks()
	if got := boardPicturePath(a.blockEditor.doc.Find(id)); got != original {
		t.Fatalf("session undo restored %s, expected %s", got, original)
	}
}

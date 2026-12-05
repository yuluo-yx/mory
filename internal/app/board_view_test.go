package app

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBoardExpandedPreviewDocumentFlow(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			a.lib.Settings.Language = language
			a.createBlankNote("Markdown", "", "")
			a.openBoard(nil)
			tt := ui.NewTester(a.view, 1280, 820)
			if _, ok := tt.Find(a.tr("Board canvas")); !ok {
				t.Fatal("expanded canvas missing")
			}
			if !a.board.expanded || a.blockEditor.chosen.Len() != 0 || a.blockEditor.attachmentFocus {
				t.Fatal("opening a drawing retained document selection or stayed inline")
			}
			click(t, tt, a.tr("Rectangle"))
			r, _ := tt.Find(a.tr("Board canvas"))
			nativeBoardDragAt(tt, r, 50, 45, 180, 120)
			if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
				saveImage(t, tt, filepath.Join(dir, "board-expanded-"+language+".png"))
			}
			click(t, tt, a.tr("Collapse"))
			if a.board != nil || a.blockEditor.chosen.Len() != 0 {
				t.Fatal("collapse did not save and return to an unselected preview", a.problem)
			}
			preview, ok := tt.Find(a.tr("Drawing preview"))
			if !ok {
				t.Fatal("preview missing")
			}
			tt.Move(preview.X+preview.W/2, preview.Y+preview.H/2)
			if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
				saveImage(t, tt, filepath.Join(dir, "board-preview-hover-"+language+".png"))
			}
			click(t, tt, a.tr("Edit drawing"))
			if len(a.board.editor.Scene().Elements) != 1 {
				t.Fatal("scene lost on reopen")
			}
			click(t, tt, a.tr("Done"))
			click(t, tt, a.tr("Drawing preview"))
			tt.Key(0, ui.KeyEnter)
			if a.board == nil || !a.board.expanded {
				t.Fatal("keyboard preview editing failed")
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

func TestSlashDrawingOpensExpandedEditor(t *testing.T) {
	a := testApp(t)
	a.createNote("Draft", "Slash drawing")
	tt := ui.NewTester(a.view, 1000, 700)
	click(t, tt, "Document editor")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("/")
	tt.Type("Drawing")
	tt.Key(0, ui.KeyEnter)
	if a.board == nil || !a.board.expanded || a.insertOpen || a.slashPending || a.blockEditor.chosen.Len() != 0 {
		t.Fatal("slash insertion did not enter clean expanded editing")
	}
	if _, ok := tt.Find("Board canvas"); !ok {
		t.Fatal("slash insertion did not render the drawing canvas")
	}
}

func TestBoardChromeThemesAndHover(t *testing.T) {
	for _, appearance := range []string{"Light", "Dark"} {
		t.Run(appearance, func(t *testing.T) {
			a := testApp(t)
			a.lib.Settings.Appearance = appearance
			a.createBlankNote("Markdown", "", "")
			a.openBoard(nil)
			tt := ui.NewTester(a.view, 1000, 700)
			for _, width := range []int{1000, 1280} {
				tt.SetSize(width, 700)
				canvas, ok := tt.Find("Board canvas")
				bar, found := tt.Find("Drawing tools")
				if !ok || !found || math.Abs(float64(bar.X+bar.W/2-canvas.X-canvas.W/2)) > 1 || bar.Y+bar.H > canvas.Y {
					t.Fatal("drawing toolbar is not centered above the canvas", canvas, bar)
				}
				for _, label := range []string{"Done", "Fit", "Collapse"} {
					r, ok := tt.Find(label)
					if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width) || r.Y+r.H > 700 {
						t.Fatal("drawing action is outside the viewport", label, r)
					}
				}
			}
			click(t, tt, "Done")
			tt.Move(2, 2)
			preview, _ := tt.Find("Drawing preview")
			resting := append([]byte(nil), tt.Image().Pix...)
			tt.Move(preview.X+preview.W/2, preview.Y+preview.H/2)
			bar, ok := tt.Find("Drawing")
			if !ok || math.Abs(float64(bar.X+bar.W/2-preview.X-preview.W/2)) > 1 || bar.Y < preview.Y || bar.Y > preview.Y+20 {
				t.Fatal("preview actions are not centered at the top", preview, bar)
			}
			if bytes.Equal(resting, tt.Image().Pix) {
				t.Fatal("hover did not reveal preview controls")
			}
			if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
				saveImage(t, tt, filepath.Join(dir, "board-hover-"+appearance+".png"))
			}
			tt.Move(2, 2)
			if !bytes.Equal(resting, tt.Image().Pix) {
				t.Fatal("preview controls did not disappear after hover")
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

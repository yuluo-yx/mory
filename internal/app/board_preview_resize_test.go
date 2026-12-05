package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/blocks"
)

func TestBoardPreviewResizePersistsAndUndoes(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("Markdown", "", "")
	a.openBoard(nil)
	id := a.board.blockID
	if !a.finishBoard() {
		t.Fatal(a.problem)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	before, ok := tt.Find("Drawing preview")
	if !ok {
		t.Fatal("preview missing")
	}
	handle, ok := tt.Find("Resize drawing")
	if !ok {
		t.Fatal("resize handle missing")
	}
	x, y := handle.X+12, handle.Y+12
	tt.Move(x, y)
	tt.Press(x, y)
	tt.Release(x, y)
	if a.blockEditor.doc.Find(id).Int("height", 0) != 0 {
		t.Fatal("click without dragging persisted preview dimensions")
	}
	tt.Press(x, y)
	tt.Move(x-120, y+80)
	if a.blockEditor.doc.Find(id).Int("height", 0) != 0 {
		t.Fatal("resize persisted before release")
	}
	tt.Release(x-120, y+80)
	after, _ := tt.Find("Drawing preview")
	if math.Abs(float64(after.W-before.W+240)) > 2 || math.Abs(float64(after.H-before.H-80)) > 2 {
		t.Fatal("preview did not follow drag", before, after)
	}
	if !a.save() {
		t.Fatal(a.problem)
	}
	doc, err := blocks.ParseMarkdown(a.current.Source)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	doc.Walk(func(n *blocks.Node) {
		if n.Kind == "img" && n.Int("height", 0) > 0 {
			found = true
		}
	})
	if !found {
		t.Fatal("preview dimensions lost in Markdown round trip")
	}
	handle, _ = tt.Find("Resize drawing")
	x, y = handle.X+12, handle.Y+12
	tt.Press(x, y)
	tt.Move(x-50, y-50)
	tt.CancelPress()
	cancelled, _ := tt.Find("Drawing preview")
	if cancelled.W != after.W || cancelled.H != after.H {
		t.Fatal("cancelled resize changed dimensions", after, cancelled)
	}
	if !a.blockEditor.doc.Undo() {
		t.Fatal("resize was not undoable")
	}
	a.captureBlocks()
	tt.Frame()
	restored, _ := tt.Find("Drawing preview")
	if restored.W != before.W || restored.H != before.H {
		t.Fatal("resize undo did not restore preview", before, restored)
	}
	a.changeMode("Read")
	tt.Frame()
	if _, ok := tt.Find("Resize drawing"); ok {
		t.Fatal("read mode offers resize")
	}
}

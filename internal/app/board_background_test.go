package app

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/yuluo-yx/mory/internal/board"
)

func TestBoardBackgroundPersistsInSceneAndPreview(t *testing.T) {
	a := testApp(t)
	a.createBlankNote("Markdown", "", "")
	a.openBoard(nil)
	id := a.board.blockID
	a.board.editor.scene.Background = "#eff6ff"
	a.board.editor.commit()
	if !a.finishBoard() {
		t.Fatal(a.problem)
	}
	n := a.blockEditor.doc.Find(id)
	data, err := a.readBoardAsset(boardPicturePath(n))
	if err != nil {
		t.Fatal(err)
	}
	scene, err := board.DecodePNG(data)
	if err != nil || scene.Background != "#eff6ff" {
		t.Fatal("scene background was not saved", err, scene.Background)
	}
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, alpha := image.At(0, 0).RGBA()
	if r>>8 != 239 || g>>8 != 246 || b>>8 != 255 || alpha>>8 != 255 {
		t.Fatal("exported preview background mismatch", r, g, b, alpha)
	}
	a.openBoard(n)
	if a.board == nil || a.board.editor.Scene().Background != "#eff6ff" {
		t.Fatal("reopened board lost background")
	}
}

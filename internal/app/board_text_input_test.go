package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuluo-yx/mory/internal/board"
)

func TestNativeBoardTextInputTracksObject(t *testing.T) {
	b, tt := nativeBoardTestEditor(t, board.New(), 1000)
	nativeBoardClick(t, tt, "Text")
	canvas := nativeBoardCanvas(t, tt)
	tt.Press(canvas.X+200, canvas.Y+120)
	tt.Release(canvas.X+200, canvas.Y+120)
	tt.Type("Nearby native text")
	input, ok := tt.Find("Board text")
	if !ok || input.Y < canvas.Y+140 || input.Y > canvas.Y+180 || math.Abs(float64(input.X-canvas.X-206)) > 3 {
		t.Fatal("text input is not directly below the text", canvas, input)
	}
	if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
		saveImage(t, tt, filepath.Join(dir, "board-text-near-object.png"))
	}
	b.panX += 60
	b.panY += 30
	tt.Frame()
	moved, _ := tt.Find("Board text")
	if math.Abs(float64(moved.X-input.X-60)) > 1 || math.Abs(float64(moved.Y-input.Y-30)) > 1 {
		t.Fatal("text input did not track panning", input, moved)
	}
	b.panX, b.panY = 10000, 10000
	tt.Frame()
	input, _ = tt.Find("Board text")
	apply, _ := tt.Find("Apply text")
	if input.X < canvas.X || input.Y < canvas.Y || apply.X+apply.W > canvas.X+canvas.W || apply.Y+apply.H > canvas.Y+canvas.H {
		t.Fatal("text controls escaped the canvas", canvas, input, apply)
	}
	nativeBoardClick(t, tt, "Apply text")
	if b.textID != "" || len(b.scene.Elements) != 1 || b.scene.Elements[0].Text != "Nearby native text" {
		t.Fatal("floating input applied incorrectly or created an extra object", b.scene.Elements)
	}
}

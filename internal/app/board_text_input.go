package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/board"
)

// Keep the native IME input beside its canvas text without changing canvas layout.
func (b *nativeBoardEditor) textInputOverlay(c *ui.Context, canvas ui.Element, tr func(string) string) {
	if b.textID == "" {
		return
	}
	for _, e := range b.scene.Elements {
		if e.ID != b.textID {
			continue
		}
		viewport := canvas.Bounds()
		if viewport.W <= 0 || viewport.H <= 0 {
			viewport = b.viewport
		}
		bounds := board.Bounds(e)
		width := min(float32(420), max(float32(0), viewport.W-16))
		x := max(float32(8), min(float32(b.panX+bounds.X*b.zoom), viewport.W-width-8))
		y := float32(b.panY+(bounds.Y+bounds.H)*b.zoom) + 10
		if y+48 > viewport.H-8 {
			y = float32(b.panY+bounds.Y*b.zoom) - 58
		}
		y = max(float32(8), min(y, viewport.H-56))
		ui.Row(c.Key("board-text-row")).Absolute().Left(x).Top(y).Width(width).Padding(6).Gap(6).
			Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(10).
			Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, .10)).AlignItems(ui.Center).
			// Stop handler lookup at the overlay; native controls still handle input.
			HandleInput(func(ui.InputEvent) bool { return false }).Children(func() {
			input := ui.TextInput(c.Key(b.textID), &b.text).Label(tr("Board text")).Placeholder(tr("Enter text")).FontSize(15).Grow(1).MinWidth(0)
			if b.textFocus {
				input.Focus()
				b.textFocus = false
				b.canvasFocus = false
			}
			if input.Submitted() {
				b.CommitText()
			}
			if ghostButton(c, tr("Apply text")).FontSize(15).Height(34).Clicked() {
				b.CommitText()
			}
		})
		return
	}
}

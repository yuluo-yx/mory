package app

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/blocks"
)

type boardPreviewResize struct {
	active                  bool
	width, height           float32
	startWidth, startHeight float32
}

// Preview dimensions remain node attributes, preserving Markdown round trips and undo.
func (a *app) boardPreviewResizeControl(c *ui.Context, n *blocks.Node, surface, preview, host ui.Element, state *boardPreviewResize) {
	handle := ui.Box(c.Key("board-preview-resize")).Absolute().Right(0).Bottom(0).Size(24, 24).
		Cursor(ui.CursorResizeNWSE).Focusable().Label(a.tr("Resize drawing"))
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		if !surface.Hovered() && !surface.FocusWithin() && !state.active {
			return
		}
		var path ui.Path
		path.MoveTo(r.X+8, r.Y+18).LineTo(r.X+18, r.Y+8).
			MoveTo(r.X+13, r.Y+18).LineTo(r.X+18, r.Y+13)
		p.StrokePath(&path, 2, c.Theme().TextMuted)
	})
	dx, dy, held := handle.Dragged()
	if handle.PressCanceled() {
		state.active = false
		return
	}
	if held {
		if !state.active {
			bounds := surface.Bounds()
			state.width, state.height = bounds.W, preview.Bounds().H
			state.startWidth, state.startHeight = state.width, state.height
			state.active = true
		}
		// Centered previews move both edges, so width follows twice the pointer delta.
		state.width = max(240, min(max(240, host.Bounds().W), state.width+2*dx))
		state.height = max(160, min(900, state.height+dy))
		handle.Focus(ui.FocusOptions{PreventScroll: true})
	}
	if state.active && !held {
		state.active = false
		if math.Abs(float64(state.width-state.startWidth)) < 1 && math.Abs(float64(state.height-state.startHeight)) < 1 {
			return
		}
		width, height := int(math.Round(float64(state.width))), int(math.Round(float64(state.height)))
		if width == n.Int("width", 0) && height == n.Int("height", 0) {
			return
		}
		a.captureBlocks()
		s := a.blockEditor
		if s == nil || a.mode != "Write" || s.doc.Find(n.ID) == nil {
			return
		}
		s.lastTextID = ""
		if a.fail(s.doc.Transform(n.ID, func(node *blocks.Node) {
			node.Set("width", strconv.Itoa(width))
			node.Set("height", strconv.Itoa(height))
		})) {
			return
		}
		a.captureBlocks()
	}
}

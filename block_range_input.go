package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// A cross-block selection temporarily owns native text input. Composition stays
// outside document storage until the IME commits, including reverse selections.
// Ordinary single-block editing keeps MyGo's original TextInputClient.
type blockRangeInput struct {
	app      *app
	text     string
	marked   string
	selected ui.TextInputRange
	rect     ui.Rect
}

func (b *blockRangeInput) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	text := b.text
	if b.marked != "" {
		text = b.marked
	}
	lo, hi := ui.UTF16ByteOffset(text, r.Start), ui.UTF16ByteOffset(text, r.End)
	if lo > hi {
		lo, hi = hi, lo
	}
	return text[lo:hi], ui.TextInputRange{Start: ui.UTF16Len(text[:lo]), End: ui.UTF16Len(text[:hi])}
}
func (b *blockRangeInput) Selection() ui.TextInputSelection {
	if b.marked != "" {
		return ui.TextInputSelection{Range: b.selected}
	}
	return ui.TextInputSelection{Range: ui.TextInputRange{End: ui.UTF16Len(b.text)}}
}
func (b *blockRangeInput) MarkedRange() (ui.TextInputRange, bool) {
	return ui.TextInputRange{End: ui.UTF16Len(b.marked)}, b.marked != ""
}
func (b *blockRangeInput) ReplaceText(_ *ui.TextInputRange, text string) {
	b.marked = ""
	b.app.replaceBlockTextRange(text)
}
func (b *blockRangeInput) SetMarkedText(_ *ui.TextInputRange, text string, selected ui.TextInputRange) {
	b.marked = text
	b.selected = selected
}
func (b *blockRangeInput) UnmarkText() {
	text := b.marked
	b.marked = ""
	if text != "" && b.app.blockEditor != nil && b.app.blockEditor.textDrag.active {
		b.app.replaceBlockTextRange(text)
	}
}
func (b *blockRangeInput) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	return b.rect, r, true
}

// A document range spans multiple elements, so one element-local point cannot
// identify a native offset in the virtual selection. Pointer selection is
// handled by the document coordinator instead.
func (b *blockRangeInput) IndexForPoint(ui.Point) (int, bool) { return 0, false }

func (a *app) bindBlockRangeInput(c *ui.Context, ed ui.Element, id string) {
	d := &a.blockEditor.textDrag
	if !d.active || d.origin != id {
		return
	}
	if d.input == nil {
		var text []string
		nodes, start, end := a.orderedTextRange()
		for i, n := range nodes {
			doc := a.blockField(n, a.documentColor).doc
			lo, hi := 0, doc.Text().Len()
			if i == 0 {
				lo = start
			}
			if i == len(nodes)-1 {
				hi = end
			}
			text = append(text, doc.Text().Slice(lo, hi).String())
		}
		d.input = &blockRangeInput{app: a, text: strings.Join(text, "\n")}
	}
	b := d.input
	if f := a.blockEditor.fields[id]; f != nil {
		if r, ok := f.doc.CaretRect(); ok {
			b.rect = r
		}
	}
	ed.HandleTextInput(b)
	if b.marked != "" {
		font := a.writingFont(".page")
		layout := ui.ShapeText(b.marked, font, max(1, ed.LayoutBounds().W-b.rect.X))
		w, h := layout.Size()
		background, foreground := c.Theme().Background, c.Theme().Text
		ed.DrawOver(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X+b.rect.X, r.Y+b.rect.Y
			p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, background, 0)
			p.TextLayout(layout, x, y, foreground)
			p.Line(x, y+h-1, x+w, y+h-1, 1, foreground)
		})
	}
}

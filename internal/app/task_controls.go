package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Give task markers their own pointer target. MyGo 0.9.2 treats a second
// click in the editor as text selection even when it hits the same checkbox.
func (a *app) taskCheckboxControls(c *ui.Context, ed ui.Element, doc *richtext.Document, font ui.Font, theme *richtext.Theme, padding float32) {
	text := doc.Text()
	ed.Children(func() {
		for _, box := range doc.VisibleParagraphs() {
			style := text.ParagraphStyleAt(box.Start)
			if style.List != richtext.Tasks {
				continue
			}
			_, end := text.ParagraphRange(box.Start)
			label := text.Slice(box.Start, end).String()
			indent := font.Size * theme.Indent
			left := padding + float32(style.Indent)*indent
			if style.Quote {
				left += indent * .75 * float32(max(1, style.QuoteDepth))
			}
			markerFont := font
			if style.Heading > 0 {
				markerFont.Size *= theme.Headings[min(style.Heading, 6)-1].Size
			}
			size := markerFont.Size * .95
			line := ui.ShapeText(label, markerFont, 0).CaretAt(ui.TextCaretPosition{})
			x, y := left+indent*.4-size/2, box.Top+(line.H-size)/2
			if y < 0 || y+size > ed.LayoutBounds().H {
				continue
			}
			button := ui.Box(c.Key(box.Start)).Absolute().Left(x).Top(y).Width(size).Height(size).
				Label("Toggle task " + label).Role(ui.RoleCheckBox).Checked(style.Checked).KeepFocus().Cursor(ui.CursorDefault)
			// An input handler on the marker keeps the ancestor editor from
			// consuming double-clicks or starting a native text drag.
			button.HandleInput(func(event ui.InputEvent) bool {
				if event.Kind == ui.InputPointerDown && event.Button == 0 {
					a.clearBlockTextRange()
				}
				return false
			})
			if button.Clicked() {
				doc.ToggleChecked(box.Start)
				ed.Focus()
			}
		}
	})
}

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBlockDragReleaseAndNativeInput(t *testing.T) {
	const source = `<h1>Keep selected</h1><p>Middle</p><ul><li>Selected suffix</li></ul>`
	for _, action := range []string{"menu-release", "paste-menu", "ime-unmark", "ime-cancel", "escape", "mode"} {
		t.Run(action, func(t *testing.T) {
			a, tt := xmlApp(t, source)
			dragBlockText(t, a, tt, firstBlock(a, "h1").ID, 5, firstBlock(a, "li").ID, 8)
			switch action {
			case "menu-release":
				// Native menus may deliver an unmatched pointer-up after the gesture.
				tt.Move(1200, 900)
				tt.Release(1200, 900)
				settleBlockDragLayout(tt)
				tt.Command("copy")
				if got := tt.Clipboard(); got != "selected\nMiddle\nSelected" {
					t.Fatal(got)
				}
			case "paste-menu":
				tt.SetClipboard("Pasted")
				a.pasteFromMenu()
				settleBlockDragLayout(tt)
				if got := a.blockEditor.doc.Root.Plain(); got != "Keep Pasted suffix" {
					t.Fatal(got)
				}
			case "ime-unmark":
				tt.Compose("中文😀", 4)
				client := a.blockEditor.textDrag.input
				if text, r := client.TextForRange(ui.TextInputRange{Start: 4, End: 0}); text != "中文😀" || r.End != 4 {
					t.Fatal(text, r)
				}
				if _, ok := client.IndexForPoint(ui.Point{}); ok {
					t.Fatal("an element-local point cannot resolve a document range")
				}
				client.UnmarkText()
				settleBlockDragLayout(tt)
				a.capture()
				if got := a.blockEditor.doc.Root.Plain(); got != "Keep 中文😀 suffix" {
					t.Fatal(got)
				}
				tt.Command("undo")
				settleBlockDragLayout(tt)
				if a.current.Source != source {
					t.Fatal(a.current.Source)
				}
			case "ime-cancel":
				tt.Compose("candidate", 9)
				tt.Compose("", 0)
				settleBlockDragLayout(tt)
				a.capture()
				if a.current.Source != source {
					t.Fatal("cancelled IME changed source", a.current.Source)
				}
				client := a.blockEditor.textDrag.input
				text, _ := client.TextForRange(ui.TextInputRange{End: 1000})
				if text != "selected\nMiddle\nSelected" {
					t.Fatal(text)
				}
			case "escape":
				tt.Key(0, ui.KeyEscape)
				if a.blockEditor.textDrag.active {
					t.Fatal("escape kept document selection")
				}
			case "mode":
				a.changeMode("Read")
				if a.blockEditor.textDrag.active {
					t.Fatal("mode change kept document selection")
				}
			}
		})
	}
}

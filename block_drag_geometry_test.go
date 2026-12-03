package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestBlockDragGeometry(t *testing.T) {
	a := testApp(t)
	note, err := a.lib.Create("Document", `<title>Keep title</title><h1>Keep <b>bold `+strings.Repeat("Wrapped heading words ", 9)+`</b><code>heading code</code></h1><p>Middle<br/>Second line</p><ul><li><b>List bold</b><br/><code>code selected suffix</code></li><li>Outside</li></ul>`, "xml")
	if err != nil {
		t.Fatal(err)
	}
	a.openNote(note)
	var probe func()
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		if probe != nil {
			probe()
		}
	}, 1440, 1100)
	item := firstBlock(a, "li")
	id := item.ID
	for _, at := range []int{0, 7, 10, 22, 29} {
		p := blockDragCaretPoint(t, a, tt, id, at)
		probe = func() {
			g := a.blockEditor.textDrag.geometry[id]
			x, y, _ := g.handle.WindowToLocal(p.X, p.Y)
			got := blockTextHit(g, a.blockEditor.fields[id].doc, x, y)
			if got != at {
				t.Errorf("offset=%d got=%d point=%v local=%v,%v bounds=%v boxes=%v spans=%v", at, got, p, x, y, g.handle.LayoutBounds(), a.blockEditor.fields[id].doc.VisibleParagraphs(), g.spans)
			}
		}
		tt.Frame()
		probe = nil
	}
}

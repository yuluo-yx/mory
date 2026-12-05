package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestProgressiveBlockSelectAll(t *testing.T) {
	for _, route := range []string{"command", "control", "menu"} {
		for _, code := range []bool{false, true} {
			t.Run(route+"/"+map[bool]string{false: "callout", true: "code"}[code], func(t *testing.T) {
				source := `<title>Keep title</title><callout><p>First</p><p>Current</p><p>Last</p></callout><p>Outside</p>`
				if code {
					source = `<title>Keep title</title><pre><code>Current</code></pre><p>Outside</p>`
				}
				a, tt := xmlApp(t, source)
				label := "Code editor"
				if !code {
					label = "Block text " + firstBlock(a, "callout").Children[1].ID
				}
				click(t, tt, label)
				selectAll := func() {
					if route == "menu" {
						tt.Command("selectAll")
					} else if route == "control" {
						tt.CodeDown(ui.Ctrl, ui.CodeControlLeft)
						tt.Key(ui.Ctrl, ui.KeyA)
						tt.CodeUp(0, ui.CodeControlLeft)
					} else {
						tt.CodeDown(ui.Cmd, ui.CodeSuperLeft)
						tt.Key(ui.Cmd, ui.KeyA)
						tt.CodeUp(0, ui.CodeSuperLeft)
					}
					tt.Frame()
				}
				selectAll()
				if a.blockEditor.chosen.Len() != 0 || !tt.HasText(selectAllHint) {
					t.Fatal("first select all must stay local and display a hint", a.status)
				}
				// Copy checks the actual editor selection, not just application state.
				tt.Command("copy")
				if got := tt.Clipboard(); got != "Current" {
					t.Fatalf("local selection copied %q", got)
				}
				selectAll() // Copy resets the sequence.
				selectAll()
				if a.blockEditor.chosen.Len() != 2 || !tt.Focused("Document blocks") {
					t.Fatalf("second select all did not select the body: %d", a.blockEditor.chosen.Len())
				}
				tt.Command("copy")
				if got := tt.Clipboard(); !strings.Contains(got, "Current") || !strings.Contains(got, "Outside") || strings.Contains(got, "Keep title") {
					t.Fatalf("document selection copied %q", got)
				}
				tt.Key(0, ui.KeyBackspace)
				a.capture()
				if strings.Contains(a.current.Source, "Current") || strings.Contains(a.current.Source, "Outside") || !strings.Contains(a.current.Source, "Keep title") {
					t.Fatal("body deletion did not respect the selection", a.current.Source)
				}
				a.blockUndo(false)
				tt.Frame()
				if a.current.Source != source {
					t.Fatal("one undo did not restore the body", a.current.Source)
				}
			})
		}
	}
}

func TestProgressiveSelectAllResetsAfterInput(t *testing.T) {
	for _, action := range []string{"caret", "type", "click", "outside", "repeat"} {
		t.Run(action, func(t *testing.T) {
			a, tt := xmlApp(t, `<callout><p>Current</p></callout><p>Outside</p>`)
			id := firstBlock(a, "callout").Children[0].ID
			label := "Block text " + id
			click(t, tt, label)
			tt.Key(ui.Cmd, ui.KeyA)
			switch action {
			case "caret":
				tt.Key(0, ui.KeyLeft)
			case "type":
				tt.Type("Replacement")
			case "click":
				click(t, tt, label)
			case "outside":
				click(t, tt, "Document title")
				if a.blockEditor.selectAllID != "" {
					t.Fatal("clicking outside retained the select-all sequence")
				}
				click(t, tt, label)
			case "repeat":
				tt.KeyRepeat(ui.Cmd, ui.KeyA)
				tt.Frame()
				if a.blockEditor.chosen.Len() != 0 {
					t.Fatal("holding select all promoted the selection")
				}
				tt.Key(0, ui.KeyLeft)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			if a.blockEditor.chosen.Len() != 0 || a.blockEditor.selectAllID != id {
				t.Fatal("input did not reset the select-all sequence")
			}
			tt.Key(ui.Cmd, ui.KeyA)
			if a.blockEditor.chosen.Len() != 2 {
				t.Fatal("new consecutive pair did not select the body")
			}
		})
	}
}

func TestProgressiveSelectAllIncludesFoldedAndOffscreenBlocks(t *testing.T) {
	a, tt := xmlApp(t, `<p>Start</p><h1 folded="true">Folded</h1><p>Hidden</p><h1>Visible</h1>`+strings.Repeat(`<p>Offscreen</p>`, 400))
	id := firstBlock(a, "p").ID
	click(t, tt, "Block text "+id)
	for range 3 {
		tt.Key(ui.Cmd, ui.KeyA)
	}
	if a.blockEditor.chosen.Len() != 404 || len(a.blockEditor.fields) > maxCachedBlockFields {
		t.Fatalf("select all missed hidden blocks or created unbounded fields: chosen=%d fields=%d", a.blockEditor.chosen.Len(), len(a.blockEditor.fields))
	}
	tt.Key(ui.Ctrl, ui.KeyC)
	if !strings.Contains(tt.Clipboard(), "Hidden") || strings.Count(tt.Clipboard(), "Offscreen") != 400 {
		t.Fatal("copy omitted folded or offscreen content")
	}
	tt.Key(ui.Ctrl, ui.KeyX)
	if len(a.blockEditor.visibleBlocks()) != 0 {
		t.Fatal("cut left selected blocks behind")
	}
}

func TestBlockSelectionClearsOnDocumentWhitespace(t *testing.T) {
	for _, area := range []string{"below", "between", "left-margin", "right-margin"} {
		t.Run(area, func(t *testing.T) {
			const source = `<p>First</p><p>Second</p>`
			a, tt := xmlApp(t, source)
			first, second := a.blockEditor.visibleBlocks()[0], a.blockEditor.visibleBlocks()[1]
			click(t, tt, "Block text "+first.ID)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyA)
			settleBlockDragLayout(tt)
			if a.blockEditor.chosen.Len() != 2 {
				t.Fatal("fixture did not select both blocks")
			}
			list, _ := tt.Find("Document blocks")
			one, _ := tt.Find("Block text " + first.ID)
			two, _ := tt.Find("Block text " + second.ID)
			x, y := one.X+one.W/2, two.Y+two.H+30
			switch area {
			case "between":
				y = (one.Y + one.H + two.Y) / 2
			case "left-margin":
				x, y = list.X-10, one.Y+one.H/2
			case "right-margin":
				x, y = list.X+list.W+10, one.Y+one.H/2
			}
			tt.ClickAt(x, y)
			settleBlockDragLayout(tt)
			if a.blockEditor.chosen.Len() != 0 {
				t.Fatalf("%s click retained %d selected blocks", area, a.blockEditor.chosen.Len())
			}
			if _, ok := tt.Find("Delete selected blocks"); ok {
				t.Fatal("selection toolbar remained after a blank click")
			}
			tt.Key(0, ui.KeyBackspace)
			a.capture()
			if a.current.Source != source {
				t.Fatalf("blank click or subsequent delete changed the document: %q", a.current.Source)
			}
		})
	}
}

func TestBlockSelectionHandleAndTextClicks(t *testing.T) {
	a, tt := xmlApp(t, `<h1>Heading</h1><p>Editable text</p>`)
	heading, paragraph := firstBlock(a, "h1"), firstBlock(a, "p")
	settleBlockDragLayout(tt)
	r, _ := tt.Find("Block text " + heading.ID)
	tt.Move(r.X+10, r.Y+10)
	click(t, tt, "Block actions h1")
	if a.blockEditor.chosen.Len() != 1 || !a.blockEditor.chosen.Has(heading.ID) {
		t.Fatal("block handle no longer selects its block")
	}
	tt.Key(0, ui.KeyEscape)
	list, _ := tt.Find("Document blocks")
	last, _ := tt.Find("Block text " + paragraph.ID)
	tt.ClickAt(list.X+list.W/2, last.Y+last.H+30)
	if a.blockEditor.chosen.Len() != 0 {
		t.Fatal("blank click did not clear the handle selection")
	}
	click(t, tt, "Block text "+paragraph.ID)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Command("copy")
	if got := tt.Clipboard(); got != "Editable text" {
		t.Fatalf("text selection copied %q", got)
	}
	if a.blockEditor.chosen.Len() != 0 {
		t.Fatal("text click selected a block")
	}
}

func TestBlockSelectionWhitespacePreservesControlsAndMultiselect(t *testing.T) {
	a, tt := xmlApp(t, `<p>First</p><p>Second</p><p>Third</p>`)
	nodes := a.blockEditor.visibleBlocks()
	settleBlockDragLayout(tt)
	// The gap next to the text belongs to the row, not the editor or its handle.
	choose := func(index int, mods ui.Modifiers) {
		r, ok := tt.Find("Block text " + nodes[index].ID)
		if !ok {
			t.Fatal("missing block text")
		}
		tt.ClickAtWith(mods, r.X-3, r.Y+r.H/2)
		settleBlockDragLayout(tt)
	}
	choose(0, 0)
	choose(2, ui.Cmd)
	if a.blockEditor.chosen.Len() != 2 || !a.blockEditor.chosen.Has(nodes[0].ID) || !a.blockEditor.chosen.Has(nodes[2].ID) {
		t.Fatal("command click did not preserve discontiguous selection")
	}
	choose(0, ui.Shift)
	if a.blockEditor.chosen.Len() != 3 {
		t.Fatal("shift click did not extend the row selection")
	}
	click(t, tt, "Copy blocks")
	if a.blockEditor.chosen.Len() != 3 || !strings.Contains(tt.Clipboard(), "Second") {
		t.Fatal("copy button lost the block selection")
	}
	list, _ := tt.Find("Document blocks")
	last, _ := tt.Find("Block text " + nodes[2].ID)
	tt.ClickAtWith(ui.Cmd, list.X+list.W/2, last.Y+last.H+30)
	tt.RightClickAt(list.X+list.W/2, last.Y+last.H+30)
	if a.blockEditor.chosen.Len() != 3 {
		t.Fatal("modified or secondary blank click cleared the selection")
	}
	click(t, tt, "Delete selected blocks")
	if len(a.blockEditor.visibleBlocks()) != 0 {
		t.Fatal("delete button lost the block selection")
	}
}

func TestEmptyBodySelectAllDoesNotSelectLaterInput(t *testing.T) {
	a, tt := xmlApp(t, "")
	click(t, tt, editableBody(t, a, tt))
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("First content")
	if a.blockEditor.selectAllPending || a.blockEditor.chosen.Len() != 0 || !strings.Contains(a.current.Source, "First content") {
		t.Fatal("empty select all affected later typing", a.current.Source)
	}
}

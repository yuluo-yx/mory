package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestFindFocusNavigationAndEmptyResults(t *testing.T) {
	for _, source := range []string{"前言 猫咪 one 猫咪 two 猫咪", "<p>前言 猫咪 one</p><p>猫咪 two 猫咪</p>"} {
		t.Run(source, func(t *testing.T) {
			a := testApp(t)
			a.createNote(source, "Search")
			tt := ui.NewTester(a.view, 1280, 820)
			tt.Key(ui.Cmd, ui.KeyF)
			if !tt.Focused("Find text") {
				t.Fatal("Find did not focus its input")
			}
			tt.Type("猫咪")
			check := func(index int) {
				t.Helper()
				tt.Frame()
				if len(a.findState.matches) != 3 || a.findState.current != index {
					t.Fatalf("matches=%v current=%d", a.findState.matches, a.findState.current)
				}
				if !tt.Focused("Find text") {
					t.Fatal("Navigation stole search input focus")
				}
				start, end := a.doc.Selection()
				if a.doc.Text().Slice(start, end).String() != "猫咪" {
					t.Fatal("Match not selected", start, end)
				}
			}
			check(0)
			tt.Key(0, ui.KeyEnter)
			check(1)
			tt.Key(ui.Shift, ui.KeyEnter)
			check(0)
			click(t, tt, "Previous")
			check(2)
			click(t, tt, "Next")
			check(0)
			before := a.current.Source
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("missing")
			if len(a.findState.matches) != 0 || a.findState.current != -1 {
				t.Fatal("Missing query retained matches")
			}
			click(t, tt, "Next")
			click(t, tt, "Replace")
			click(t, tt, "Replace all")
			if a.current.Source != before {
				t.Fatal("Search changed source")
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(0, ui.KeyBackspace)
			if len(a.findState.matches) != 0 {
				t.Fatal("Empty query retained matches")
			}
			tt.Key(0, ui.KeyEscape)
			if a.findOpen {
				t.Fatal("Escape did not close find")
			}
			tt.Key(ui.Cmd, ui.KeyF)
			if !tt.Focused("Find text") {
				t.Fatal("Reopening find did not focus input")
			}
		})
	}
}

func TestFindReplacementImmediateUndoRedo(t *testing.T) {
	for _, source := range []string{"猫咪 cat 猫咪\n\n猫咪 stays", "<p>猫咪 cat 猫咪</p><p>猫咪 stays</p>"} {
		for _, button := range []string{"Replace", "Replace all"} {
			for _, route := range []string{"keyboard", "menu"} {
				t.Run(source+button+route, func(t *testing.T) {
					a := testApp(t)
					a.createNote(source, "Replace history")
					tt := ui.NewTester(a.view, 1280, 820)
					tt.Key(ui.Cmd, ui.KeyF)
					tt.Type("猫咪")
					click(t, tt, "Replace text")
					tt.Type("小猫咪🌱")
					click(t, tt, button)
					a.capture()
					changed := a.current.Source
					want := 1
					if button == "Replace all" {
						want = 3
					}
					if strings.Count(changed, "小猫咪🌱") != want {
						t.Fatal("Incorrect replacement", changed)
					}
					if !a.findOpen {
						t.Fatal("Replace closed find")
					}
					if route == "keyboard" {
						tt.Key(ui.Cmd, ui.KeyZ)
					} else {
						tt.Command("undo")
					}
					a.capture()
					if a.current.Source != source {
						t.Fatal("Immediate undo did not restore source", a.current.Source)
					}
					if route == "keyboard" {
						tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
					} else {
						tt.Command("redo")
					}
					a.capture()
					if a.current.Source != changed {
						t.Fatal("Immediate redo did not restore replacement", a.current.Source)
					}
				})
			}
		}
	}
}

func TestFindAcrossFormattingAndHighlightIsViewOnly(t *testing.T) {
	for _, source := range []string{"香**山**公园 香山", "<p>香<strong>山</strong>公园 香山</p><p>香山</p>"} {
		t.Run(source, func(t *testing.T) {
			a := testApp(t)
			a.createNote(source, "Formatted find")
			a.findOpen, a.findText = true, "香山"
			a.refreshFind()
			if len(a.findState.matches) < 2 {
				t.Fatal("Formatting split the search match")
			}
			m := a.findState.matches[0]
			version := a.doc.Version()
			spans := []ui.Span{{Text: "香"}, {Text: "山", Weight: 700}, {Text: "公园 香山"}}
			paint := a.findSpans(a.doc, m.block)
			out := paint(0, richtext.ParagraphStyle{}, spans)
			var text string
			for _, span := range out {
				text += span.Text
			}
			if text != "香山公园 香山" || out[0].Background != ui.Hex("#ffbd59") || out[1].Weight != 700 {
				t.Fatal("Highlight changed content or formatting", out)
			}
			if a.doc.Version() != version || a.current.Source != source || a.dirty {
				t.Fatal("Highlight mutated document")
			}
			a.closeFind()
			if a.findSpans(a.doc, m.block) != nil {
				t.Fatal("Closing find retained highlights")
			}
			a.findOpen = true
			a.replaceText = "颐和园"
			a.replaceAll()
			if strings.Contains(a.doc.Text().String(), "香山") || !strings.Contains(a.current.Source, "颐和园") {
				t.Fatal("Cross-format replace failed", a.current.Source)
			}
			if a.structured() {
				a.blockUndo(false)
			} else {
				a.doc.Undo()
				a.capture()
			}
			if a.current.Source != source {
				t.Fatal("Undo lost inline formatting", a.current.Source)
			}
		})
	}
}

func TestFindRebuildAfterDocumentSwitchAndEdit(t *testing.T) {
	a := testApp(t)
	a.createNote("cat cat", "First")
	a.findText, a.findOpen = "cat", true
	a.refreshFind()
	a.createNote("cat", "Second")
	a.refreshFind()
	if len(a.findState.matches) != 1 || a.findState.current != 0 {
		t.Fatal("Search retained previous document")
	}
	a.doc.SetSelection(3, 3)
	a.doc.InsertText(" cat")
	a.capture()
	a.refreshFind()
	if len(a.findState.matches) != 2 {
		t.Fatal("Search ignored edited text")
	}
	a.findText = ""
	a.refreshFind()
	a.replaceAll()
	if len(a.findState.matches) != 0 {
		t.Fatal("Empty query matched")
	}
}

func TestFindReplacementDoesNotCoalesceWithTyping(t *testing.T) {
	for _, source := range []string{"cat cat", "<p>cat cat</p>"} {
		t.Run(source, func(t *testing.T) {
			a := testApp(t)
			a.createNote(source, "Separate history")
			tt := ui.NewTester(a.view, 1280, 820)
			label := "Document editor"
			if a.structured() {
				label = "Block text " + firstBlock(a, "p").ID
			}
			click(t, tt, label)
			tt.Key(ui.Ctrl, ui.KeyEnd)
			tt.Type(" before")
			a.capture()
			before := a.current.Source
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Type("cat")
			click(t, tt, "Replace text")
			tt.Type("dog")
			click(t, tt, "Replace")
			tt.Key(ui.Cmd, ui.KeyZ)
			a.capture()
			if a.current.Source != before {
				t.Fatal("Replacement merged into prior typing", a.current.Source, before)
			}
		})
	}
}

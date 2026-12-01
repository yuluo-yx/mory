package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/blocks"
)

func TestEmptyListExitIgnoresFormattingWhitespace(t *testing.T) {
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyBackspace, ui.KeyDelete} {
		a, tt := xmlApp(t, "<ol>\n<li/>\n<li>Keep</li>\n</ol>")
		var empty *blocks.Node
		a.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
			if n.Kind == "li" && n.Plain() == "" {
				empty = n
			}
		})
		click(t, tt, "Block text "+empty.ID)
		tt.Key(0, key)
		a.capture()
		children := blocks.Visible(a.blockEditor.doc.Root.Children)
		if len(children) != 2 || children[0].Kind != "p" || children[1].Kind != "ol" || children[1].Int("start", 1) != 2 {
			t.Fatalf("key=%v: whitespace corrupted list exit: %s", key, a.current.Source)
		}
		if !tt.HasText("2.") {
			t.Fatal("continued list does not display its start number")
		}
	}
}

func TestEmptyBlockDeletionPreservesComments(t *testing.T) {
	for _, source := range []string{
		`<h2><!--Keep metadata--></h2>`,
		`<p><!--Keep metadata--></p><p>Body</p>`,
		`<ul><li><!--Keep metadata--></li></ul>`,
		`<blockquote><p><!--Keep metadata--></p></blockquote>`,
		`<callout><p><!--Keep metadata--></p></callout>`,
	} {
		for _, key := range []ui.Key{ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter} {
			a, tt := xmlApp(t, source)
			var target *blocks.Node
			a.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
				if blocks.IsText(n) {
					target = n
				}
			})
			click(t, tt, "Block text "+target.ID)
			a.doc.SetSelection(0, 0)
			tt.Key(0, key)
			a.capture()
			if !strings.Contains(a.current.Source, "<!--Keep metadata-->") {
				t.Errorf("key=%v: deletion lost hidden source: before=%s after=%s", key, source, a.current.Source)
			}
		}
	}
}

func TestToolbarCodeConversionCanBeUndone(t *testing.T) {
	a := testApp(t)
	a.createNote("", "Undo toolbar code")
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Code block")
	tt.Key(ui.Cmd, ui.KeyZ)
	a.capture()
	if a.current.Source != "" || a.codeBlockActive() {
		t.Fatalf("toolbar conversion cannot be undone: %q", a.current.Source)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if !tt.Focused("Code editor") || !a.codeBlockActive() {
		t.Fatal("redo did not restore the code editor and focus")
	}
	tt.Type("restored")
	a.capture()
	if !strings.Contains(a.current.Source, "restored") {
		t.Fatal("typing after redo was lost")
	}
}

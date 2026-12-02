package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestBackspaceToTitleNative(t *testing.T) {
	for _, structured := range []bool{false, true} {
		t.Run(map[bool]string{false: "rich", true: "blocks"}[structured], func(t *testing.T) {
			a := testApp(t)
			a.createNote("First **bold**\n\nSecond", "Title")
			a.lib.Settings.BackspaceToTitle = true
			label := "Document editor"
			if structured {
				if !a.enableBlocks() {
					t.Fatal(a.problem)
				}
				label = "Block text " + a.blockEditor.doc.Root.Children[0].ID
			}
			tt := ui.NewTester(a.view, 1280, 820)
			click(t, tt, label)
			a.doc.SetSelection(0, 0)
			tt.Frame()
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if a.current.Title != "TitleFirst bold" {
				t.Fatalf("title %q", a.current.Title)
			}
			if strings.Contains(a.current.Source, "First") || !strings.Contains(a.current.Source, "Second") {
				t.Fatalf("source %q", a.current.Source)
			}
			title, _ := tt.Access(a.tr("Document title"))
			if !title.Focused {
				t.Fatal("title not focused")
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			tt.Frame()
			if a.current.Title != "Title" || !strings.Contains(a.current.Source, "**bold**") {
				t.Fatalf("undo title=%q source=%q", a.current.Title, a.current.Source)
			}
			tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			tt.Frame()
			if a.current.Title != "TitleFirst bold" || strings.Contains(a.current.Source, "First") {
				t.Fatalf("redo title=%q source=%q", a.current.Title, a.current.Source)
			}
		})
	}
}

func TestAutoSpaceReplacementAndTable(t *testing.T) {
	a := testApp(t)
	a.createNote("A long selection", "Title")
	a.lib.Settings.AutoSpace = true
	a.doc.SetSelection(0, a.doc.Text().Len())
	a.trackAutoSpace(a.doc)
	a.doc.InsertText("中A")
	a.capture()
	if a.doc.Text().String() != "中 A" {
		t.Fatal("replacement not spaced")
	}
	b, tt := xmlApp(t, "<table><tr><td><p>Hello</p></td></tr></table>")
	b.lib.Settings.AutoSpace = true
	node := b.blockEditor.doc.Root.Children[0].Children[0].Children[0].Children[0]
	label := "Block text " + node.ID
	click(t, tt, label)
	b.doc.SetSelection(5, 5)
	tt.Frame()
	tt.Compose("zhong", 5)
	tt.Type("中A")
	tt.Frame()
	if b.doc.Text().String() != "Hello 中 A" {
		t.Fatal(b.doc.Text().String())
	}
}

func TestBackspaceTitleMenuUndo(t *testing.T) {
	a := testApp(t)
	a.createNote("First\n\nSecond", "Title")
	a.lib.Settings.BackspaceToTitle = true
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Document editor")
	a.doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Command("undo")
	tt.Frame()
	if a.current.Title != "Title" || !strings.Contains(a.current.Source, "First") {
		t.Fatal("menu undo failed")
	}
	tt.Command("redo")
	tt.Frame()
	if a.current.Title != "TitleFirst" || strings.Contains(a.current.Source, "First") {
		t.Fatal("menu redo failed")
	}
}

func TestTitleMergeHistoryAcrossReloadAndRepeatedMerges(t *testing.T) {
	a := testApp(t)
	a.createNote("One\n\nTwo\n\nThree", "T")
	a.lib.Settings.BackspaceToTitle = true
	if !a.enableBlocks() {
		t.Fatal(a.problem)
	}
	for range 2 {
		n := a.firstBodyBlock()
		f := a.blockField(n, ui.Hex("#000000"))
		f.doc.SetSelection(0, 0)
		if !a.backspaceToTitle(f.doc, n.ID) {
			t.Fatal("merge failed")
		}
	}
	for _, want := range []string{"TOne", "T"} {
		a.blockUndo(false)
		if a.current.Title != want {
			t.Fatalf("undo title=%q want=%q", a.current.Title, want)
		}
	}
	for _, want := range []string{"TOne", "TOneTwo"} {
		a.blockUndo(true)
		if a.current.Title != want {
			t.Fatalf("redo title=%q want=%q", a.current.Title, want)
		}
	}
	a.loadEditors()
	a.assistState()
	if len(a.editingAssist.merges) != 0 {
		t.Fatal("reloaded editor retains obsolete history")
	}
}

func TestBackspaceToTitleGuards(t *testing.T) {
	a := testApp(t)
	a.createNote("First\n\nSecond", "Title")
	if a.backspaceToTitle(a.doc, "") {
		t.Fatal("disabled consumed backspace")
	}
	a.lib.Settings.BackspaceToTitle = true
	a.doc.SetSelection(1, 1)
	if a.backspaceToTitle(a.doc, "") {
		t.Fatal("non-start consumed backspace")
	}
	a.doc.SetSelection(0, 1)
	if a.backspaceToTitle(a.doc, "") {
		t.Fatal("selection consumed backspace")
	}
	if !a.enableBlocks() {
		t.Fatal(a.problem)
	}
	s := a.blockEditor
	n := s.doc.Root.Children[1]
	f := a.blockField(n, ui.Hex("#000000"))
	f.doc.SetSelection(0, 0)
	if a.backspaceToTitle(f.doc, n.ID) {
		t.Fatal("second block merged title")
	}
}

func TestAutoSpaceNativeAndIME(t *testing.T) {
	for _, structured := range []bool{false, true} {
		for _, ime := range []bool{false, true} {
			a := testApp(t)
			a.createNote("Hello", "Title")
			a.lib.Settings.AutoSpace = true
			label := "Document editor"
			if structured {
				if !a.enableBlocks() {
					t.Fatal(a.problem)
				}
				label = "Block text " + a.blockEditor.doc.Root.Children[0].ID
			}
			tt := ui.NewTester(a.view, 1280, 820)
			click(t, tt, label)
			a.doc.SetSelection(5, 5)
			tt.Frame()
			if ime {
				tt.Compose("zhongwen", 8)
				if a.doc.Text().String() != "Hello" {
					t.Fatal("composition leaked into document")
				}
			}
			tt.Type("中文World")
			tt.Frame()
			if a.doc.Text().String() != "Hello 中文 World" {
				t.Fatalf("structured=%t ime=%t text=%q", structured, ime, a.doc.Text().String())
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			tt.Frame()
			// Rich spacing is an independent undoable edit; block history captures the
			// committed input and its spacing together before serializing the field.
			want := "Hello中文World"
			if structured {
				want = "Hello"
			}
			if a.doc.Text().String() != want {
				t.Fatalf("undo got %q want %q", a.doc.Text().String(), want)
			}
			tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			tt.Frame()
			if a.doc.Text().String() != "Hello 中文 World" {
				t.Fatalf("redo got %q", a.doc.Text().String())
			}
		}
	}
}

func TestAutoSpaceCommittedWithoutInputEvent(t *testing.T) {
	a := testApp(t)
	a.createNote("Hello", "Title")
	a.lib.Settings.AutoSpace = true
	a.doc.SetSelection(5, 5)
	a.trackAutoSpace(a.doc)
	a.doc.InsertText("中文")
	a.capture()
	if a.doc.Text().String() != "Hello 中文" {
		t.Fatal(a.doc.Text().String())
	}
}

func TestAutoSpacePreservesAttributesAndSyntax(t *testing.T) {
	cases := []struct{ in, want string }{
		{"中文ABC123测试", "中文 ABC123 测试"},
		{"中文 ABC 测试", "中文 ABC 测试"},
		{"中文`code中文`ABC", "中文`code中文`ABC"},
		{"中文$math中文$ABC", "中文$math中文$ABC"},
		{"中文$$math中文$$ABC", "中文$$math中文$$ABC"},
		{"中文``code中文``ABC", "中文``code中文``ABC"},
		{"中文\\(math中文\\)ABC", "中文\\(math中文\\)ABC"},
		{"中文[text中文](https://site.test/中文ABC)End", "中文[text中文](https://site.test/中文ABC)End"},
		{"中文 https://site.test/中文ABC End中文", "中文 https://site.test/中文ABC End 中文"},
	}
	for _, tc := range cases {
		d := richtext.NewDocument(richtext.NewText(tc.in))
		spaceRichRange(d, 0, d.Text().Len())
		if d.Text().String() != tc.want {
			t.Errorf("%q => %q want %q", tc.in, d.Text().String(), tc.want)
		}
	}
	for _, attrs := range []richtext.Attributes{{Code: true}, {Link: "https://example.test"}, {Tag: "math"}} {
		d := richtext.NewDocument(richtext.NewText("中文ABC"))
		d.Edit(func(e *richtext.Edit) { e.Format(0, 5, func(a *richtext.Attributes) { *a = attrs }) })
		before := d.Text()
		if spaceRichRange(d, 0, 5) || !d.Text().Equal(before) {
			t.Fatal("protected attributes modified")
		}
	}
	d := richtext.NewDocument(richtext.NewText("中文ABC"))
	d.Edit(func(e *richtext.Edit) {
		e.Format(0, 5, func(a *richtext.Attributes) { a.Weight = 700; a.Italic = true })
	})
	before := d.Text()
	spaceRichRange(d, 0, 5)
	if d.Text().String() != "中文 ABC" || d.Text().AttributesAt(3).Weight != 700 || !d.Text().AttributesAt(3).Italic {
		t.Fatal("formatting lost")
	}
	d.Undo()
	if !d.Text().Equal(before) {
		t.Fatal("undo lost attributes")
	}
	d.Redo()
	if d.Text().String() != "中文 ABC" {
		t.Fatal("redo lost spacing")
	}
}

func TestBackspaceToTitleXMLAndEmpty(t *testing.T) {
	for _, source := range []string{"<title icon=\"x\">Title</title><p>First <b>bold</b></p><p>Second</p>", "<title>Title</title><p></p><p>Second</p>"} {
		a, tt := xmlApp(t, source)
		a.lib.Settings.BackspaceToTitle = true
		n := a.blockEditor.doc.Root.Children[1]
		click(t, tt, "Block text "+n.ID)
		a.doc.SetSelection(0, 0)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if a.blockEditor.doc.Find(n.ID) != nil {
			t.Fatal("first paragraph retained")
		}
		a.blockUndo(false)
		tt.Frame()
		if a.current.Title != "Title" || a.blockEditor.doc.Find(n.ID) == nil || a.current.Source != source {
			t.Fatalf("XML undo title=%q source=%q", a.current.Title, a.current.Source)
		}
		a.blockUndo(true)
		tt.Frame()
		if a.blockEditor.doc.Find(n.ID) != nil || a.blockEditor.doc.Root.Children[0].Plain() != a.current.Title {
			t.Fatalf("XML redo metadata differs: title=%q source=%q node=%v", a.current.Title, a.current.Source, a.blockEditor.doc.Find(n.ID))
		}
	}
	a := testApp(t)
	a.createNote("", "Title")
	a.lib.Settings.BackspaceToTitle = true
	if !a.backspaceToTitle(a.doc, "") || a.current.Title != "Title" || !a.editingAssist.titleFocus {
		t.Fatal("empty body did not focus title")
	}
}

func TestAutoSpaceOnlyTouchedParagraph(t *testing.T) {
	a := testApp(t)
	a.createNote("Old中文\n\nHello", "Title")
	a.lib.Settings.AutoSpace = true
	end := a.doc.Text().Len()
	a.doc.SetSelection(end, end)
	a.trackAutoSpace(a.doc)
	a.doc.InsertText("中文")
	a.capture()
	if a.doc.Text().String() != "Old中文\nHello 中文" {
		t.Fatal(a.doc.Text().String())
	}
	d := richtext.NewDocument(richtext.NewText("中文ABC"))
	d.Edit(func(e *richtext.Edit) {
		e.FormatParagraphs(0, 5, func(p *richtext.ParagraphStyle) { p.CodeBlock = true })
	})
	if spaceRichRange(d, 0, 5) {
		t.Fatal("code block modified")
	}
}

func TestAutoSpaceDisabledAndSource(t *testing.T) {
	a := testApp(t)
	a.createNote("Hello", "Title")
	a.doc.SetSelection(5, 5)
	a.trackAutoSpace(a.doc)
	a.doc.InsertText("中文")
	a.capture()
	if a.doc.Text().String() != "Hello中文" {
		t.Fatal("disabled setting changed text")
	}
	a.lib.Settings.AutoSpace = true
	a.changeMode("Source")
	before := a.code.Buffer.String()
	a.code.Select(len(before), len(before))
	a.code.Insert("中文ABC")
	a.capture()
	if a.code.Buffer.String() != before+"中文ABC" {
		t.Fatal("source rewritten")
	}
}

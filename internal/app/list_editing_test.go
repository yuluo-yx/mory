package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/richtext"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/document"
)

func TestTaskCheckboxRepeatedPointerClicks(t *testing.T) {
	for _, structured := range []bool{false, true} {
		for _, interval := range []time.Duration{50 * time.Millisecond, time.Second} {
			t.Run(fmt.Sprintf("structured=%t/interval=%s", structured, interval), func(t *testing.T) {
				a := testApp(t)
				source := "- [ ] Task text"
				if structured {
					source = `<checkbox>Task text</checkbox>`
				}
				a.createNote(source, "Task")
				tt := ui.NewTester(a.view, 1280, 900)
				settleBlockDragLayout(tt)
				doc, label := a.doc, "Document editor"
				if structured {
					n := firstBlock(a, "checkbox")
					doc, label = a.blockEditor.fields[n.ID].doc, "Block text "+n.ID
				}
				r, _ := tt.Find(label)
				font := a.writingFont(".page")
				theme := a.docTheme.Rich(a.pageTheme(ui.LightTheme()), font)
				if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
					saveImage(t, tt, filepath.Join(dir, fmt.Sprintf("task-marker-%t.png", structured)))
				}
				x := r.X + font.Size*theme.Indent*.4
				if !structured {
					x += documentScrollGutter
				}
				y := r.Y + doc.VisibleParagraphs()[0].Top + font.Size/2
				for i := 0; i < 6; i++ {
					tt.Advance(interval)
					tt.ClickAt(x, y)
					settleBlockDragLayout(tt)
					if got := doc.Text().ParagraphStyleAt(0).Checked; got != (i%2 == 0) {
						t.Fatalf("click %d checked=%t, want %t", i+1, got, i%2 == 0)
					}
					if anchor, caret := doc.Selection(); anchor != caret {
						t.Fatalf("checkbox click selected text: %d:%d", anchor, caret)
					}
				}
				click(t, tt, label)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type("Edited task")
				a.capture()
				if !strings.Contains(a.current.Source, "Edited task") {
					t.Fatal("checkbox handling swallowed body editing", a.current.Source)
				}
			})
		}
	}
}

func TestQuoteToolbarRepeatedToggle(t *testing.T) {
	for _, structured := range []bool{false, true} {
		t.Run(fmt.Sprint(structured), func(t *testing.T) {
			a := testApp(t)
			source := "- [ ] Task text"
			if structured {
				source = `<checkbox>Task text</checkbox>`
			}
			a.createNote(source, "Quote regression")
			tt := ui.NewTester(a.view, 1280, 900)
			label := "Document editor"
			if structured {
				label = "Block text " + firstBlock(a, "checkbox").ID
			}
			click(t, tt, label)
			tt.Key(ui.Cmd, ui.KeyA)
			for i := 0; i < 6; i++ {
				click(t, tt, "Quote")
				settleBlockDragLayout(tt)
				a.capture()
				if structured {
					count := strings.Count(a.blockEditor.doc.Root.XML(), "<blockquote")
					if count != (i+1)%2 {
						t.Fatalf("toggle %d left %d quote wrappers: %s", i+1, count, a.current.Source)
					}
				} else if got := a.doc.Text().ParagraphStyleAt(0).Quote; got != (i%2 == 0) {
					t.Fatalf("toggle %d quote=%t", i+1, got)
				}
				if a.doc.Text().ParagraphStyleAt(0).List != richtext.Tasks {
					t.Fatal("quote toggle lost the task list")
				}
			}
		})
	}
}

func TestStructuredQuoteTogglePreservesNestedSiblings(t *testing.T) {
	const source = `<blockquote><p>Before</p><checkbox>Task text</checkbox><blockquote><p>Nested sibling</p></blockquote></blockquote>`
	a, tt := xmlApp(t, source)
	n := firstBlock(a, "checkbox")
	click(t, tt, "Block text "+n.ID)
	tt.Key(ui.Cmd, ui.KeyA)
	if !a.quoteActive() {
		t.Fatal("existing quote was not active")
	}
	click(t, tt, "Quote")
	settleBlockDragLayout(tt)
	a.capture()
	want := `<blockquote><p>Before</p></blockquote><checkbox>Task text</checkbox><blockquote><blockquote><p>Nested sibling</p></blockquote></blockquote>`
	if got := a.blockEditor.doc.Root.XML(); got != want {
		t.Fatalf("unquoting changed neighboring nested content: %s", got)
	}
	if a.quoteActive() {
		t.Fatal("unquoted task remained active")
	}
	tt.Command("undo")
	settleBlockDragLayout(tt)
	a.capture()
	if a.current.Source != source {
		t.Fatalf("one undo failed to restore quote containers: %s", a.current.Source)
	}
	tt.Command("redo")
	settleBlockDragLayout(tt)
	if got := a.blockEditor.doc.Root.XML(); got != want {
		t.Fatalf("redo failed to restore unquoted task: %s", got)
	}
}

func TestQuoteToggleThenTypingDoesNotNest(t *testing.T) {
	a, tt := xmlApp(t, `<checkbox>Task text</checkbox>`)
	id := firstBlock(a, "checkbox").ID
	click(t, tt, "Block text "+id)
	tt.Key(ui.Cmd, ui.KeyA)
	click(t, tt, "Quote")
	settleBlockDragLayout(tt)
	tt.Type("Updated task")
	settleBlockDragLayout(tt)
	a.capture()
	if got := a.current.Source; strings.Count(got, "<blockquote") != 1 || !strings.Contains(got, "Updated task") {
		t.Fatalf("continued editing nested quotes or lost selection: %s", got)
	}
	click(t, tt, "Quote")
	settleBlockDragLayout(tt)
	a.capture()
	if strings.Contains(a.current.Source, "<blockquote") {
		t.Fatal("quote did not turn off after typing", a.current.Source)
	}
}

func TestSourceListPrefixOutline(t *testing.T) {
	for _, source := range []string{
		"## 1. Section\n\nBody\n",
		"## 1. Section\n\n- Body\n",
		"## 1. Section\n\n- Parent\n    - Body\n",
		"## 1. Section\n\n- Parent\n    - Body\n    ",
	} {
		t.Run(source, func(t *testing.T) {
			a := testApp(t)
			a.createNote(source, "Stable document")
			a.changeMode("Source")
			tt := ui.NewTester(a.view, 1280, 900)
			click(t, tt, "Source editor")
			tt.Key(ui.Cmd, ui.KeyEnd)
			for _, part := range []string{"-", " ", "Text"} {
				tt.Type(part)
				if len(a.headings) != 1 {
					t.Fatalf("%q caused transient outline: source=%q headings=%+v", part, a.current.Source, a.headings)
				}
			}
		})
	}
}

func TestDraftListOutlineCommitAndCompatibility(t *testing.T) {
	for _, commit := range []string{"newline", "arrow", "selection", "blur", "mode", "reopen", "second dash"} {
		t.Run(commit, func(t *testing.T) {
			a := testApp(t)
			const initial = "## 正式标题\n\n普通段落\n"
			a.createNote(initial, "Draft outline")
			a.changeMode("Source")
			tt := ui.NewTester(a.view, 1280, 900)
			click(t, tt, "Source editor")
			tt.Key(ui.Cmd, ui.KeyEnd)
			tt.Type("-")
			tt.Type(" ")
			if len(a.headings) != 1 || a.current.Source != initial+"- " || !tt.Focused("Source editor") {
				t.Fatal("the unfinished prefix changed content, focus, or outline", a.headings, a.current.Source)
			}
			if !a.save() {
				t.Fatal(a.problem)
			}
			tt.Frame()
			if len(a.headings) != 1 {
				t.Fatal("autosave finalized the incomplete prefix")
			}
			switch commit {
			case "newline":
				tt.Key(0, ui.KeyEnter)
			case "arrow":
				tt.Key(0, ui.KeyLeft)
			case "selection":
				tt.Key(ui.Shift, ui.KeyLeft)
			case "blur":
				click(t, tt, "Document title")
			case "mode":
				a.changeMode("Read")
			case "reopen":
				a.openNote(a.current)
			case "second dash":
				tt.Key(0, ui.KeyBackspace)
				tt.Type("-")
			}
			tt.Frame()
			if !tt.HasText("Heading 普通段落") {
				t.Fatalf("%s failed to restore valid Setext heading: source=%q headings=%+v", commit, a.current.Source, a.headings)
			}
		})
	}
	for _, mode := range []string{"Write", "Source", "Read", "Split"} {
		a := testApp(t)
		const source = "Existing\n-\n\n## Other\n"
		a.createNote(source, "Imported heading")
		a.changeMode(mode)
		tt := ui.NewTester(a.view, 1280, 900)
		if mode != "Split" && !tt.HasText("Heading Existing") {
			t.Fatalf("existing Setext heading missing in %s", mode)
		}
		if !a.save() || a.current.Source != source {
			t.Fatalf("viewing rewrote the source in %s", mode)
		}
	}
}

func TestDraftListOutlineUndoAndFollowingOffsets(t *testing.T) {
	a := testApp(t)
	const source = "## Before\n\n正文\n\n## After"
	a.createNote(source, "Draft undo")
	a.changeMode("Source")
	tt := ui.NewTester(a.view, 1280, 900)
	click(t, tt, "Source editor")
	at := strings.Index(source, "\n\n## After") + 1
	a.code.Select(at, at)
	tt.Type("-")
	tt.Type(" ")
	if len(a.headings) != 2 || a.headings[1].Offset != strings.Index(a.current.Source, "## After") {
		t.Fatalf("draft shifted following heading: %+v", a.headings)
	}
	tt.Type("Item")
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(a.headings) != 2 {
		t.Fatalf("undo reintroduced transient heading: %+v", a.headings)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if len(a.headings) != 2 {
		t.Fatalf("redo changed the outline: %+v", a.headings)
	}
	want := []string{"Before", "After"}
	got := []string{}
	for _, h := range a.headings {
		got = append(got, h.Text)
	}
	if !slices.Equal(got, want) || !strings.Contains(a.current.Source, "- Item") {
		t.Fatal(got, a.current.Source)
	}
}

func TestListPrefixDoesNotBecomeOutlineHeading(t *testing.T) {
	for _, source := range []string{
		"## 1. Section\n\nBody",
		"## 1. Section\n\n- Body",
		"## 1. Section\n\n- Parent\n    - Body",
		"## 1. Section\n\n- Parent\n    - Body\n\n## 2. Next",
	} {
		for _, structured := range []bool{false, true} {
			for _, softBreak := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/blocks=%t/soft=%t", source, structured, softBreak), func(t *testing.T) {
					a := testApp(t)
					a.createNote(source, "Stable document")
					wantHeadings := len(document.Headings(source))
					label := "Document editor"
					if structured {
						if !a.enableBlocks() {
							t.Fatal(a.problem)
						}
						a.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
							if blocks.IsText(n) && n.Plain() == "Body" {
								label = "Block text " + n.ID
							}
						})
					}
					tt := ui.NewTester(a.view, 1280, 1000)
					click(t, tt, label)
					at := strings.Index(a.doc.Text().String(), "Body") + 4
					a.doc.SetSelection(at, at)
					mods := ui.Modifiers(0)
					if softBreak {
						mods = ui.Shift
					}
					tt.Key(mods, ui.KeyEnter)
					for _, part := range []string{"-", " ", "N", "e", "w"} {
						tt.Type(part)
						tt.Frame()
						count := len(a.headings)
						if structured {
							count = len(a.structuredHeadings)
						}
						if count != wantHeadings {
							t.Fatalf("typing %q created a temporary heading: source=%q headings=%+v structured=%+v live=%+v", part, a.current.Source, a.headings, a.structuredHeadings, currentHeadingTitles(a))
						}
					}
				})
			}
		}
	}
}

func TestListEditingKeepsOutlineAndText(t *testing.T) {
	for _, structured := range []bool{false, true} {
		for _, route := range []string{"typed", "toolbar", "shortcut", "existing"} {
			t.Run(fmt.Sprintf("blocks=%t/%s", structured, route), func(t *testing.T) {
				a := testApp(t)
				source := "# Section\n\nBody\n\n## Next\n\nKeep"
				if route == "existing" {
					source = "# Section\n\n- Body\n\n## Next\n\nKeep"
				}
				a.createNote(source, "Stable document")
				label := "Document editor"
				if structured {
					if !a.enableBlocks() {
						t.Fatal(a.problem)
					}
					a.blockEditor.doc.Root.Walk(func(n *blocks.Node) {
						if blocks.IsText(n) && n.Plain() == "Body" {
							label = "Block text " + n.ID
						}
					})
				}
				tt := ui.NewTester(a.view, 1280, 900)
				click(t, tt, label)
				start := strings.Index(a.doc.Text().String(), "Body")
				a.doc.SetSelection(start, start+4)
				check := func(step string) {
					t.Helper()
					tt.Frame()
					if !tt.HasText("Heading Section") || !tt.HasText("Heading Next") || a.current.Title != "Stable document" {
						t.Fatalf("%s changed headings/title: title=%q source=%q rich=%q headings=%+v structured=%+v", step, a.current.Title, a.current.Source, a.doc.Text().String(), a.headings, a.structuredHeadings)
					}
					count := len(a.headings)
					if structured {
						count = len(a.structuredHeadings)
					}
					if count != 2 {
						t.Fatalf("%s created a spurious outline entry: source=%q headings=%+v structured=%+v", step, a.current.Source, a.headings, a.structuredHeadings)
					}
					if !tt.Focused(label) {
						t.Fatalf("%s lost editor focus: source=%q", step, a.current.Source)
					}
				}
				if route == "typed" {
					tt.Type("-")
					check("dash")
					tt.Type(" ")
					check("space")
				} else if route == "toolbar" {
					click(t, tt, "Bullet list")
					check("toolbar")
				} else if route == "shortcut" {
					tt.Key(ui.Cmd|ui.Shift, ui.Key8)
					check("shortcut")
				}
				for _, r := range "First item" {
					tt.Type(string(r))
					check("typing " + string(r))
				}
				if !strings.Contains(a.current.Source, "First item") {
					t.Fatal("list text disappeared", a.current.Source)
				}
			})
		}
	}
}

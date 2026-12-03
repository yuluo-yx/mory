package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// settleBlockDragLayout lets both the virtual block rows and their native
// editors finish measuring before a pointer coordinate is captured or reused.
func settleBlockDragLayout(tt *ui.Tester) {
	for range 4 {
		tt.Frame()
	}
}

// blockDragCaretPoint measures a rune offset with the native editor. In
// particular, it does not duplicate the drag handler's UTF-16 hit testing.
func blockDragCaretPoint(t *testing.T, a *app, tt *ui.Tester, id string, offset int) ui.Point {
	t.Helper()
	settleBlockDragLayout(tt)
	field := a.blockEditor.fields[id]
	if field == nil || field.doc == nil {
		t.Fatalf("block %q has no native text editor", id)
	}
	doc := field.doc
	if offset < 0 || offset > doc.Text().Len() {
		t.Fatalf("caret offset %d is outside block %q (%d runes)", offset, id, doc.Text().Len())
	}
	anchor, caret := doc.Selection()
	doc.SetSelection(offset, offset)
	settleBlockDragLayout(tt)
	r, visible := tt.Find("Block text " + id)
	caretRect, measured := doc.CaretRect()
	doc.SetSelection(anchor, caret)
	settleBlockDragLayout(tt)
	if !visible || !measured || caretRect.H <= 0 {
		t.Fatalf("cannot measure block %q at rune %d: bounds=%+v caret=%+v", id, offset, r, caretRect)
	}
	// Use the center of the painted caret, well inside the editor's line.
	point := ui.Point{X: r.X + caretRect.X + caretRect.W/2, Y: r.Y + caretRect.Y + caretRect.H/2}
	if point.X < r.X || point.X >= r.X+r.W || point.Y < r.Y || point.Y >= r.Y+r.H {
		t.Fatalf("caret point %+v is outside block %q: %+v", point, id, r)
	}
	return point
}

func dragBlockText(t *testing.T, a *app, tt *ui.Tester, fromID string, fromOffset int, toID string, toOffset int) {
	t.Helper()
	from := blockDragCaretPoint(t, a, tt, fromID, fromOffset)
	to := blockDragCaretPoint(t, a, tt, toID, toOffset)
	// Coordinate probing restores every local selection before the gesture;
	// only actual pointer events may establish the cross-block selection.
	tt.Move(from.X, from.Y)
	tt.Press(from.X, from.Y)
	tt.Frame()
	for step := 1; step <= 8; step++ {
		fraction := float32(step) / 8
		tt.Move(from.X+(to.X-from.X)*fraction, from.Y+(to.Y-from.Y)*fraction)
		tt.Frame()
	}
	tt.Release(to.X, to.Y)
	settleBlockDragLayout(tt)
}

func TestBlockDragSingleBlockAndReturn(t *testing.T) {
	for _, journey := range []string{"single-block", "return-to-block", "return-to-anchor"} {
		t.Run(journey, func(t *testing.T) {
			const source = `<title>Keep title</title><h1>Keep selected tail</h1><ul><li>Other text</li></ul>`
			a, tt := xmlApp(t, source)
			heading, item := firstBlock(a, "h1"), firstBlock(a, "li")
			start := blockDragCaretPoint(t, a, tt, heading.ID, 5)
			end := blockDragCaretPoint(t, a, tt, heading.ID, 13)
			outside := blockDragCaretPoint(t, a, tt, item.ID, 5)
			tt.Move(start.X, start.Y)
			tt.Press(start.X, start.Y)
			if journey != "single-block" {
				tt.Move(outside.X, outside.Y)
				tt.Frame()
			}
			if journey == "return-to-anchor" {
				end = start
			}
			tt.Move(end.X, end.Y)
			tt.Release(end.X, end.Y)
			settleBlockDragLayout(tt)
			if journey != "return-to-anchor" {
				tt.Command("copy")
				if got := tt.Clipboard(); got != "selected" {
					t.Fatalf("local drag copied %q, want selected", got)
				}
			}
			tt.Type("X")
			settleBlockDragLayout(tt)
			a.capture()
			want := "Keep titleKeep X tailOther text"
			if journey == "return-to-anchor" {
				want = "Keep titleKeep Xselected tailOther text"
			}
			if got := a.blockEditor.doc.Root.Plain(); got != want {
				t.Fatalf("local replacement = %q, want %q", got, want)
			}
			tt.Command("undo")
			settleBlockDragLayout(tt)
			a.capture()
			if a.current.Source != source {
				t.Fatalf("undo did not restore local drag: %q", a.current.Source)
			}
		})
	}
}

func TestBlockDragClickTitleClearsSelection(t *testing.T) {
	const body = `<h1>Keep selected</h1><ul><li>Selected suffix</li></ul>`
	a, tt := xmlApp(t, `<title>Keep title</title>`+body)
	dragBlockText(t, a, tt, firstBlock(a, "h1").ID, 5, firstBlock(a, "li").ID, 8)
	click(t, tt, "Document title")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Command("copy")
	if got := tt.Clipboard(); got != "Keep title" {
		t.Fatalf("title click retained the body selection: copied %q", got)
	}
	tt.Type("Updated title")
	settleBlockDragLayout(tt)
	a.capture()
	if !strings.HasSuffix(a.current.Source, body) || firstBlock(a, "title").Plain() != "Updated title" {
		t.Fatalf("title input changed the body selection: %q", a.current.Source)
	}
}

func TestBlockDragWrappedRichText(t *testing.T) {
	for _, direction := range []string{"forward", "backward"} {
		for _, boundary := range []string{"inside-runs", "whole-blocks"} {
			t.Run(direction+"/"+boundary, func(t *testing.T) {
				wrapped := strings.Repeat("Wrapped heading words ", 9)
				source := `<title>Keep title</title><h1>Keep <b>bold ` + wrapped +
					`</b><code>heading code</code></h1><p>Middle<br/>Second line</p>` +
					`<ul><li><b>List bold</b><br/><code>code selected suffix</code></li><li>Outside</li></ul>`
				a, tt := xmlApp(t, source)
				heading, item := firstBlock(a, "h1"), firstBlock(a, "li")
				headingText := "Keep bold " + wrapped + "heading code"
				itemText := "List bold\ncode selected suffix"
				startOffset, endOffset := 7, utf8.RuneCountInString("List bold\ncode selected")
				if boundary == "whole-blocks" {
					startOffset, endOffset = 0, utf8.RuneCountInString(itemText)
				}
				// Confirm that the fixture exercises native visual wrapping, not
				// only a long logical line whose geometry happens to fit on screen.
				first := blockDragCaretPoint(t, a, tt, heading.ID, 0)
				last := blockDragCaretPoint(t, a, tt, heading.ID, utf8.RuneCountInString(headingText))
				if last.Y <= first.Y {
					t.Fatal("rich heading did not wrap")
				}
				// Independently confirm that the target coordinate maps back to
				// the intended rune in the native editor before crossing blocks.
				target := blockDragCaretPoint(t, a, tt, item.ID, endOffset)
				tt.Move(target.X, target.Y)
				tt.Press(target.X, target.Y)
				tt.Release(target.X, target.Y)
				settleBlockDragLayout(tt)
				if anchor, caret := a.blockEditor.fields[item.ID].doc.Selection(); anchor != endOffset || caret != endOffset {
					t.Fatalf("native target hit = %d:%d, want %d", anchor, caret, endOffset)
				}
				// The coordinate probe is a separate click, not the first click
				// of a double-click word selection at the drag origin.
				tt.Advance(time.Second)
				if direction == "forward" {
					dragBlockText(t, a, tt, heading.ID, startOffset, item.ID, endOffset)
				} else {
					dragBlockText(t, a, tt, item.ID, endOffset, heading.ID, startOffset)
				}
				tt.Command("copy")
				want := string([]rune(headingText)[startOffset:]) + "\nMiddle\nSecond line\n" + string([]rune(itemText)[:endOffset])
				if got := tt.Clipboard(); got != want {
					t.Fatalf("wrapped rich selection = %q, want %q", got, want)
				}
				a.capture()
				if a.current.Source != source {
					t.Fatalf("rich drag or copy changed formatting: %q", a.current.Source)
				}
			})
		}
	}
}

func TestBlockDragMultilineReplacementContinuesTyping(t *testing.T) {
	for _, direction := range []string{"forward", "backward"} {
		for _, action := range []string{"enter", "multiline-paste"} {
			t.Run(direction+"/"+action, func(t *testing.T) {
				const source = `<title>Keep title</title><h1>Keep selected</h1><ul><li>Selected suffix</li><li>Outside</li></ul>`
				a, tt := xmlApp(t, source)
				heading, item := firstBlock(a, "h1"), firstBlock(a, "li")
				if direction == "forward" {
					dragBlockText(t, a, tt, heading.ID, 5, item.ID, 8)
				} else {
					dragBlockText(t, a, tt, item.ID, 8, heading.ID, 5)
				}
				want := "Keep titleKeep continued suffixOutside"
				if action == "enter" {
					tt.Key(0, ui.KeyEnter)
				} else {
					tt.SetClipboard("First line\nSecond line")
					tt.Command("paste")
					want = "Keep titleKeep First lineSecond linecontinued suffixOutside"
				}
				settleBlockDragLayout(tt)
				a.capture()
				afterReplacement := a.current.Source
				beforeTyping := strings.Replace(want, "continued", "", 1)
				if got := a.blockEditor.doc.Root.Plain(); got != beforeTyping {
					t.Fatalf("multiline replacement = %q, want %q; source: %s", got, beforeTyping, afterReplacement)
				}
				if elements := a.blockEditor.doc.Root.Elements(); len(elements) != 4 {
					t.Fatalf("replacement did not produce two body lines and preserve the list: %s", afterReplacement)
				}
				// Type immediately at the caret left by the replacement. No click
				// or programmatic focus repair may hide a lost native input target.
				tt.Type("continued")
				settleBlockDragLayout(tt)
				a.capture()
				if got := a.blockEditor.doc.Root.Plain(); got != want {
					t.Fatalf("continuation = %q, want %q; source: %s", got, want, a.current.Source)
				}
				// A native typing burst may coalesce with replacement; otherwise
				// its first undo must leave exactly the preceding replacement.
				tt.Command("undo")
				settleBlockDragLayout(tt)
				a.capture()
				if a.current.Source != source {
					if a.current.Source != afterReplacement {
						t.Fatalf("undo left a partial replacement: %q", a.current.Source)
					}
					tt.Command("undo")
					settleBlockDragLayout(tt)
					a.capture()
				}
				if a.current.Source != source {
					t.Fatalf("undo did not restore multiline replacement: %q", a.current.Source)
				}
			})
		}
	}
}

func TestBlockDragIMEReplacement(t *testing.T) {
	for _, direction := range []string{"forward", "backward"} {
		t.Run(direction, func(t *testing.T) {
			const source = `<title>Keep title</title><h1>Keep selected</h1><ul><li>Selected suffix</li><li>Outside</li></ul>`
			a, tt := xmlApp(t, source)
			heading, item := firstBlock(a, "h1"), firstBlock(a, "li")
			if direction == "forward" {
				dragBlockText(t, a, tt, heading.ID, 5, item.ID, 8)
			} else {
				dragBlockText(t, a, tt, item.ID, 8, heading.ID, 5)
			}
			tt.Compose("zhongwen", 8)
			settleBlockDragLayout(tt)
			a.capture()
			if strings.Contains(a.current.Source, "zhongwen") {
				t.Fatalf("uncommitted composition leaked into the source: %q", a.current.Source)
			}
			tt.Compose("中文", 2)
			tt.Type("中文")
			settleBlockDragLayout(tt)
			a.capture()
			if got, want := a.blockEditor.doc.Root.Plain(), "Keep titleKeep 中文 suffixOutside"; got != want {
				t.Fatalf("IME replacement = %q, want %q", got, want)
			}
			tt.Command("undo")
			settleBlockDragLayout(tt)
			a.capture()
			if a.current.Source != source {
				t.Fatalf("one undo did not restore IME replacement: %q", a.current.Source)
			}
		})
	}
}

func TestBlockDragSelection(t *testing.T) {
	for _, text := range []struct {
		name                           string
		headingPrefix, headingSelected string
		itemSelected, itemSuffix       string
		middle, firstItem              string
	}{
		{
			name:            "ascii",
			headingPrefix:   "Keep heading ",
			headingSelected: "selected heading",
			itemSelected:    "selected item",
			itemSuffix:      " keep suffix",
			middle:          "Middle paragraph",
			firstItem:       "First list item",
		},
		{
			name: "chinese-emoji-utf16",
			// Non-BMP characters precede both endpoints, so byte, rune and
			// UTF-16 offsets differ on each side of the drag.
			headingPrefix:   "保留\U0001f331",
			headingSelected: "标题\U0001f600选中",
			itemSelected:    "列表\U0001f680选中",
			itemSuffix:      "后缀\U0001f338",
			middle:          "中间段落\U0001f30f",
			firstItem:       "首项\U0001f4da",
		},
	} {
		for _, direction := range []string{"forward", "backward"} {
			for _, action := range []string{"copy-menu", "copy-keyboard", "backspace", "delete", "cut-menu", "delete-menu", "type", "paste"} {
				t.Run(text.name+"/"+direction+"/"+action, func(t *testing.T) {
					source := `<title>Keep title</title><h1>` + text.headingPrefix + text.headingSelected +
						`</h1><p>` + text.middle + `</p><ul><li>` + text.firstItem +
						`</li><li>` + text.itemSelected + text.itemSuffix +
						`</li><li>Keep item</li></ul><p>Outside</p>`
					a, tt := xmlApp(t, source)
					settleBlockDragLayout(tt)
					heading, list := firstBlock(a, "h1"), firstBlock(a, "ul")
					if heading == nil || list == nil {
						t.Fatal("missing heading or list in the drag fixture")
					}
					items := list.Elements()
					if len(items) != 3 || items[1].Kind != "li" {
						t.Fatal("drag fixture must contain three list items")
					}
					headingOffset := utf8.RuneCountInString(text.headingPrefix)
					itemOffset := utf8.RuneCountInString(text.itemSelected)
					if direction == "forward" {
						dragBlockText(t, a, tt, heading.ID, headingOffset, items[1].ID, itemOffset)
					} else {
						dragBlockText(t, a, tt, items[1].ID, itemOffset, heading.ID, headingOffset)
					}
					a.capture()
					if a.current.Source != source {
						t.Fatalf("dragging changed the source: %q", a.current.Source)
					}

					wantCopy := text.headingSelected + "\n" + text.middle + "\n" + text.firstItem + "\n" + text.itemSelected
					if action == "copy-menu" || action == "copy-keyboard" {
						tt.SetClipboard("Clipboard sentinel")
						if action == "copy-menu" {
							tt.Command("copy")
						} else {
							tt.Key(ui.Cmd, ui.KeyC)
						}
						settleBlockDragLayout(tt)
						if got := tt.Clipboard(); got != wantCopy {
							t.Fatalf("copied selection = %q, want %q", got, wantCopy)
						}
						a.capture()
						if a.current.Source != source {
							t.Fatalf("copy changed the source: %q", a.current.Source)
						}
						return
					}

					replacement := ""
					switch action {
					case "backspace":
						tt.Key(0, ui.KeyBackspace)
					case "delete":
						tt.Key(0, ui.KeyDelete)
					case "cut-menu":
						tt.SetClipboard("Clipboard sentinel")
						tt.Command("cut")
						if got := tt.Clipboard(); got != wantCopy {
							t.Fatalf("cut selection = %q, want %q", got, wantCopy)
						}
					case "delete-menu":
						tt.Command("delete")
					case "type":
						replacement = "Replacement"
						tt.Type(replacement)
					case "paste":
						replacement = "Pasted 中文\U0001f331"
						tt.SetClipboard(replacement)
						tt.Command("paste")
					}
					settleBlockDragLayout(tt)
					a.capture()
					// Inspect the whole document, including content outside the range,
					// so a whole-block deletion cannot satisfy a partial-text test.
					wantPlain := "Keep title" + text.headingPrefix + replacement + text.itemSuffix + "Keep itemOutside"
					if got := a.blockEditor.doc.Root.Plain(); got != wantPlain {
						t.Fatalf("%s produced %q, want %q; source: %s", action, got, wantPlain, a.current.Source)
					}
					if title := firstBlock(a, "title"); title == nil || title.Plain() != "Keep title" {
						t.Fatal("body replacement changed the document title")
					}
					if item := a.blockEditor.doc.Find(items[2].ID); item == nil || item.Kind != "li" || item.Plain() != "Keep item" {
						t.Fatal("body replacement changed the unselected list item")
					}
					if a.problem != "" {
						t.Fatalf("body replacement reported an error: %s", a.problem)
					}

					// The complete cross-block replacement must be one undo step,
					// including restoring the original heading and list structure.
					tt.Key(ui.Cmd, ui.KeyZ)
					settleBlockDragLayout(tt)
					a.capture()
					if a.current.Source != source {
						t.Fatalf("one undo did not restore the exact source: got %q, want %q", a.current.Source, source)
					}
				})
			}
		}
	}
}

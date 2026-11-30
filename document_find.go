package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
)

type documentMatch struct {
	block      string
	start, end int
}

type documentFindState struct {
	focus, bodyFocus bool
	query            string
	doc              *richtext.Document
	session          *blockSession
	version          uint64
	matches          []documentMatch
	current          int
	epoch            int
}

func (a *app) openFind() {
	if a.current != nil {
		a.findOpen = true
		a.findState.focus = true
		a.findState.epoch++
	}
}

func findRanges(text, query string) []documentMatch {
	if query == "" {
		return nil
	}
	var matches []documentMatch
	for offset, runes := 0, 0; offset < len(text); {
		index := strings.Index(text[offset:], query)
		if index < 0 {
			break
		}
		runes += len([]rune(text[offset : offset+index]))
		end := runes + len([]rune(query))
		matches = append(matches, documentMatch{start: runes, end: end})
		offset += index + len(query)
		runes = end
	}
	return matches
}

// 搜索缓存只在查询或正文版本变化时更新，避免每帧扫描长文档。
func (a *app) refreshFind() bool {
	if a.current == nil || a.doc == nil {
		return false
	}
	s := &a.findState
	version := a.doc.Version()
	var session *blockSession
	var doc *richtext.Document
	if a.structured() {
		a.captureBlocks()
		session = a.blockEditor
		version = session.doc.Version
	} else {
		doc = a.doc
	}
	if s.query == a.findText && s.doc == doc && s.session == session && s.version == version {
		return false
	}
	reset := s.query != a.findText || s.doc != doc || s.session != session
	previousIndex := s.current
	var previous documentMatch
	if s.current >= 0 && s.current < len(s.matches) {
		previous = s.matches[s.current]
	}
	s.query, s.doc, s.session, s.version = a.findText, doc, session, version
	s.matches = nil
	if session != nil {
		session.doc.Root.Walk(func(n *blocks.Node) {
			if !blocks.IsText(n) || n.Kind == "title" {
				return
			}
			text := blocks.ToRich(n, blocks.RichOptions{}).String()
			for _, match := range findRanges(text, a.findText) {
				match.block = n.ID
				s.matches = append(s.matches, match)
			}
		})
	} else {
		s.matches = findRanges(doc.Text().String(), a.findText)
	}
	s.current = -1
	if !reset {
		for i, match := range s.matches {
			if match == previous {
				s.current = i
				break
			}
		}
	}
	s.epoch++
	if len(s.matches) > 0 {
		if reset {
			a.selectFindMatch(0)
		} else if s.current < 0 {
			s.current = min(max(0, previousIndex), len(s.matches)-1)
		}
	}
	return reset
}

func (a *app) selectFindMatch(index int) {
	s := &a.findState
	if len(s.matches) == 0 {
		s.current = -1
		return
	}
	s.current = (index%len(s.matches) + len(s.matches)) % len(s.matches)
	s.epoch++
	match := s.matches[s.current]
	if a.structured() {
		n := a.blockEditor.doc.Find(match.block)
		if n == nil {
			return
		}
		field := a.blockField(n, a.documentColor)
		a.focusBlock(n.ID, match.start)
		// 跳转滚动位置，但将键盘焦点留给搜索输入框。
		a.blockEditor.focus = ""
		a.doc = field.doc
	}
	a.doc.SetSelection(match.start, match.end)
	paragraph := 0
	for start := range a.doc.Text().Paragraphs() {
		if start > match.start {
			break
		}
		paragraph++
	}
	a.doc.ScrollToParagraph(max(0, paragraph-1), ui.ScrollCenter)
}

func (a *app) moveFind(direction int) {
	reset := a.refreshFind()
	s := &a.findState
	if len(s.matches) == 0 {
		a.status = "No matches"
		return
	}
	if reset && direction > 0 {
		return
	}
	if s.current < 0 && direction > 0 {
		a.selectFindMatch(0)
		return
	}
	a.selectFindMatch(s.current + direction)
}

func (a *app) findNext() { a.moveFind(1) }

func (a *app) closeFind() {
	a.findOpen = false
	a.findState.epoch++
	a.focusFindBody()
}

func (a *app) focusFindBody() {
	if a.structured() {
		s := a.blockEditor
		if s.doc.Find(s.active) != nil {
			_, caret := a.doc.Selection()
			a.focusBlock(s.active, caret)
		} else {
			a.focusAfterBlockRemoval(0)
		}
	} else {
		a.findState.bodyFocus = true
	}
}

func (a *app) replaceCurrent() {
	a.refreshFind()
	s := &a.findState
	if len(s.matches) == 0 {
		return
	}
	if s.current < 0 {
		a.selectFindMatch(0)
	}
	match := s.matches[s.current]
	var nextMatch documentMatch
	hasNext := s.current+1 < len(s.matches)
	if hasNext {
		nextMatch = s.matches[s.current+1]
		if nextMatch.block == match.block {
			delta := len([]rune(a.replaceText)) - (match.end - match.start)
			nextMatch.start += delta
			nextMatch.end += delta
		}
	}
	a.selectFindMatch(s.current)
	if a.structured() {
		a.blockEditor.lastTextID = ""
	}
	a.doc.BreakUndoCoalescing()
	a.doc.Edit(func(edit *richtext.Edit) {
		edit.ReplaceString(match.start, match.end, a.replaceText, edit.Text().AttributesAt(match.start))
	})
	a.doc.BreakUndoCoalescing()
	a.capture()
	if a.structured() {
		a.blockEditor.lastTextID = ""
	}
	a.refreshFind()
	// 跳过本次替换产生的匹配，防止替换文本包含查询词时原地循环。
	next := 0
	if hasNext {
		for i, candidate := range s.matches {
			if candidate == nextMatch {
				next = i
				break
			}
		}
	}
	a.selectFindMatch(next)
	a.focusFindBody()
}

func (a *app) replaceAll() {
	if a.current == nil || a.findText == "" {
		return
	}
	a.refreshFind()
	matches := append([]documentMatch(nil), a.findState.matches...)
	if len(matches) == 0 {
		return
	}
	if a.structured() {
		s := a.blockEditor
		s.lastTextID = ""
		a.fail(s.doc.Transaction(func() error {
			for i := len(matches) - 1; i >= 0; {
				id := matches[i].block
				n := s.doc.Find(id)
				f := a.blockField(n, a.documentColor)
				f.doc.BreakUndoCoalescing()
				f.doc.Edit(func(edit *richtext.Edit) {
					for i >= 0 && matches[i].block == id {
						m := matches[i]
						edit.ReplaceString(m.start, m.end, a.replaceText, edit.Text().AttributesAt(m.start))
						i--
					}
				})
			}
			a.captureBlocks()
			return nil
		}))
		s.lastTextID = ""
	} else {
		a.doc.BreakUndoCoalescing()
		a.doc.Edit(func(edit *richtext.Edit) {
			for i := len(matches) - 1; i >= 0; i-- {
				m := matches[i]
				edit.ReplaceString(m.start, m.end, a.replaceText, edit.Text().AttributesAt(m.start))
			}
		})
		a.doc.BreakUndoCoalescing()
		a.capture()
	}
	a.refreshFind()
	a.selectFindMatch(0)
	a.focusFindBody()
}

func (a *app) findBar(c *ui.Context) {
	ui.Row(c).Padding(8, 16).Gap(6).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c, &a.findText).Label(a.tr("Find text")).Placeholder(a.tr("Find…")).Width(160).MinWidth(70).Shrink(1)
		if a.findState.focus {
			input.Focus()
			a.findState.focus = false
		}
		input.OnTextKey(func(key ui.TextKey) bool {
			if key.Key == ui.KeyEnter && key.Mods == ui.Shift {
				a.moveFind(-1)
				return true
			}
			if key.Key == ui.KeyEscape {
				a.closeFind()
				return true
			}
			return key.Key == ui.KeyEnter && key.Mods != 0
		})
		a.refreshFind()
		replacement := ui.TextInput(c, &a.replaceText).Label(a.tr("Replace text")).Placeholder(a.tr("Replace with…")).Width(160).MinWidth(70).Shrink(1)
		replace := formSubmitted(replacement)
		count := fmt.Sprintf("%d/%d", a.findState.current+1, len(a.findState.matches))
		ui.Text(c, count).Label(a.tr("Search matches")).Value(count).MinWidth(38)
		if ui.Button(c, a.tr("Previous")).KeepFocus().Clicked() {
			a.moveFind(-1)
		}
		if ui.Button(c, a.tr("Next")).KeepFocus().Clicked() || input.Submitted() {
			a.moveFind(1)
		}
		if ui.Button(c, a.tr("Replace")).KeepFocus().Clicked() || replace {
			a.replaceCurrent()
		}
		if ui.Button(c, a.tr("Replace all")).KeepFocus().Clicked() {
			a.replaceAll()
		}
		if ghostButton(c, "×").Label(a.tr("Close find")).Clicked() {
			a.closeFind()
		}
	})
}

// 搜索颜色仅参与绘制；不修改文档格式、保存结果或撤销历史。
func (a *app) findSpans(doc *richtext.Document, block string) func(int, richtext.ParagraphStyle, []ui.Span) []ui.Span {
	if !a.findOpen || a.findText == "" {
		return nil
	}
	var matches []documentMatch
	for _, m := range a.findState.matches {
		if m.block == block {
			matches = append(matches, m)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	var starts []int
	for start := range doc.Text().Paragraphs() {
		starts = append(starts, start)
	}
	active := documentMatch{start: -1}
	if i := a.findState.current; i >= 0 && i < len(a.findState.matches) {
		active = a.findState.matches[i]
	}
	return func(p int, _ richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if p >= len(starts) {
			return spans
		}
		offset := starts[p]
		var result []ui.Span
		for _, span := range spans {
			runes := []rune(span.Text)
			for len(runes) > 0 {
				end := offset + len(runes)
				piece := span
				for _, match := range matches {
					if match.end <= offset {
						continue
					}
					if match.start >= end {
						break
					}
					if match.start > offset {
						end = match.start
						break
					}
					end = min(end, match.end)
					piece.Background, piece.Color = ui.Hex("#fff0a6"), ui.Hex("#292414")
					if match == active {
						piece.Background = ui.Hex("#ffbd59")
					}
					break
				}
				n := end - offset
				piece.Text = string(runes[:n])
				result = append(result, piece)
				runes, offset = runes[n:], end
			}
		}
		return result
	}
}

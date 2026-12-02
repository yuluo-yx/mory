package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
)

type spacingSnapshot struct {
	text     richtext.Text
	version  uint64
	caret    int
	selected int
}

type titleMerge struct {
	doc                *richtext.Document
	before, after      richtext.Text
	blockID            string
	oldTitle, newTitle string
	applied            bool
}

type editingAssistState struct {
	noteID     string
	spacing    map[*richtext.Document]spacingSnapshot
	merges     []titleMerge
	titleFocus bool
	titleCaret int
	menuTitle  *string
	session    *blockSession
	richDoc    *richtext.Document
}

func (a *app) assistState() *editingAssistState {
	s := &a.editingAssist
	// Editor reconstruction replaces its native history, even for the same note.
	// Block focus changes a.doc without replacing the document-wide session.
	if a.current != nil && (s.noteID != a.current.ID || s.session != a.blockEditor || a.blockEditor == nil && s.richDoc != a.doc) {
		*s = editingAssistState{noteID: a.current.ID, session: a.blockEditor, richDoc: a.doc}
	}
	return s
}

// Track committed document versions, including native IME commits that do not
// emit InputText. Composition text itself is held outside richtext.Document.
func (a *app) trackAutoSpace(doc *richtext.Document) {
	if doc == nil {
		return
	}
	s := a.assistState()
	if s.spacing == nil {
		s.spacing = make(map[*richtext.Document]spacingSnapshot)
	}
	anchor, caret := doc.Selection()
	s.spacing[doc] = spacingSnapshot{doc.Text(), doc.Version(), min(anchor, caret), max(anchor, caret) - min(anchor, caret)}
}

func (a *app) applyEditingAssist() {
	if a.current == nil || a.mode != "Write" {
		return
	}
	s := a.assistState()
	live := make(map[*richtext.Document]bool)
	if a.structured() {
		for _, f := range a.blockEditor.fields {
			if f.doc != nil {
				live[f.doc] = true
				a.applyAutoSpace(f.doc)
			}
		}
	} else if a.doc != nil {
		live[a.doc] = true
		a.applyAutoSpace(a.doc)
	}
	// Follow the block-field cache lifetime instead of retaining visited rows.
	for doc := range s.spacing {
		if !live[doc] {
			delete(s.spacing, doc)
		}
	}
}

func (a *app) applyAutoSpace(doc *richtext.Document) {
	s := a.assistState()
	old, ok := s.spacing[doc]
	text := doc.Text()
	if ok && old.version != doc.Version() && a.lib.Settings.AutoSpace && !doc.CanRedo() {
		anchor, caret := doc.Selection()
		// Deletions and formatting commands should not immediately restore a
		// deliberately removed space. Inspect only the paragraphs touched by input.
		if anchor == caret && text.Len() > old.text.Len()-old.selected && !text.Same(old.text) {
			start, _ := text.ParagraphRange(min(old.caret, caret))
			_, end := text.ParagraphRange(max(old.caret, caret))
			if text.Slice(start, end).String() != old.text.Slice(min(start, old.text.Len()), min(end, old.text.Len())).String() {
				spaceRichRange(doc, start, end)
			}
		}
	}
	a.trackAutoSpace(doc)
}

func cjkLatinBoundary(left, right rune) bool {
	latin := func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' }
	return unicode.Is(unicode.Han, left) && latin(right) || latin(left) && unicode.Is(unicode.Han, right)
}

// Literal syntax may still be under construction. Protect code, links, URLs,
// and formula delimiters before Markdown conversion as well as formatted runs.
func protectedSpacingRunes(runes []rune) []bool {
	protected := make([]bool, len(runes))
	for i := 0; i < len(runes); i++ {
		end := i
		switch runes[i] {
		case '`', '$':
			marker := runes[i]
			width := 1
			for i+width < len(runes) && runes[i+width] == marker {
				width++
			}
			end = i + width
			for end < len(runes) {
				run := 0
				for end+run < len(runes) && runes[end+run] == marker {
					run++
				}
				if run == width {
					end += run
					break
				}
				end += max(1, run)
			}
		case '[':
			end = i + 1
			for end < len(runes) && runes[end] != ']' {
				end++
			}
			if end < len(runes) {
				end++
			}
			if end < len(runes) && runes[end] == '(' {
				for end < len(runes) && runes[end] != ')' {
					end++
				}
				if end < len(runes) {
					end++
				}
			}
		case '\\':
			if i+1 < len(runes) && (runes[i+1] == '(' || runes[i+1] == '[') {
				close := ')'
				if runes[i+1] == '[' {
					close = ']'
				}
				end = i + 2
				for end+1 < len(runes) && !(runes[end] == '\\' && runes[end+1] == close) {
					end++
				}
				end = min(len(runes), end+2)
			}
		default:
			if strings.HasPrefix(string(runes[i:min(i+8, len(runes))]), "https://") || strings.HasPrefix(string(runes[i:min(i+7, len(runes))]), "http://") || strings.HasPrefix(string(runes[i:min(i+4, len(runes))]), "www.") {
				end = i
				for end < len(runes) && !unicode.IsSpace(runes[end]) {
					end++
				}
			}
		}
		if end > i {
			for j := i; j < end; j++ {
				protected[j] = true
			}
			i = end - 1
		}
	}
	return protected
}

func spaceRichRange(doc *richtext.Document, start, end int) bool {
	text := doc.Text()
	runes := []rune(text.Slice(start, end).String())
	protected := protectedSpacingRunes(runes)
	var positions []int
	for i := 1; i < len(runes); i++ {
		if protected[i-1] || protected[i] || !cjkLatinBoundary(runes[i-1], runes[i]) {
			continue
		}
		at := start + i
		left, right := text.AttributesAt(at-1), text.AttributesAt(at)
		if left.Code || right.Code || left.Link != "" || right.Link != "" || left.Attachment != nil || right.Attachment != nil || left.Tag != "" || right.Tag != "" || text.ParagraphStyleAt(at).CodeBlock {
			continue
		}
		positions = append(positions, at)
	}
	if len(positions) == 0 {
		return false
	}
	doc.Edit(func(e *richtext.Edit) {
		for i := len(positions) - 1; i >= 0; i-- {
			at := positions[i]
			e.ReplaceString(at, at, " ", text.AttributesAt(at-1))
		}
	})
	return true
}

func (a *app) firstBodyBlock() *blocks.Node {
	if a.blockEditor == nil {
		return nil
	}
	for _, n := range a.blockEditor.doc.Root.Children {
		if n.Kind == "title" || n.Kind == "#raw" && strings.TrimSpace(n.Text) == "" {
			continue
		}
		return n
	}
	return nil
}

func (a *app) backspaceToTitle(doc *richtext.Document, blockID string) bool {
	if a.current == nil || a.mode != "Write" || !a.lib.Settings.BackspaceToTitle {
		return false
	}
	anchor, caret := doc.Selection()
	if anchor != 0 || caret != 0 {
		return false
	}
	text := doc.Text()
	style := text.ParagraphStyleAt(0)
	if style.CodeBlock || style.Heading != 0 || style.List != richtext.NoList || style.Quote {
		return false
	}
	var first *blocks.Node
	if s := a.blockEditor; a.structured() {
		first = a.firstBodyBlock()
		if first == nil {
			if s.emptyBody == nil || s.emptyBody.ID != blockID {
				return false
			}
		} else if first.ID != blockID || first.Kind != "p" {
			return false
		}
	}
	_, end := text.ParagraphRange(0)
	for i := 0; i < end; i++ {
		if text.AttributesAt(i).Attachment != nil {
			return false
		}
	}
	a.capture()
	s := a.assistState()
	oldTitle := a.current.Title
	newTitle := oldTitle + text.Slice(0, end).String()
	s.titleFocus, s.titleCaret = true, utf8.RuneCountInString(oldTitle)
	if text.Len() == 0 && first == nil {
		return true
	}
	merge := titleMerge{doc: doc, before: text, oldTitle: oldTitle, newTitle: newTitle, applied: true}
	if a.structured() {
		bs := a.blockEditor
		if first == nil {
			return true
		}
		merge.blockID = first.ID
		if err := bs.doc.Transaction(func() error {
			if err := bs.doc.Remove(first.ID); err != nil {
				return err
			}
			if a.current.Format == "xml" {
				for _, n := range bs.doc.Root.Children {
					if n.Kind == "title" {
						return bs.doc.Transform(n.ID, func(n *blocks.Node) { n.Children = []*blocks.Node{blocks.Text(newTitle)} })
					}
				}
				n := blocks.New("title", blocks.Text(newTitle))
				return bs.doc.Splice(bs.doc.Root.ID, 0, 0, n)
			}
			return nil
		}); a.fail(err) {
			return false
		}
		delete(bs.fields, first.ID)
		bs.lastTextID, bs.active, bs.focus = "", "", ""
	} else {
		stop := end
		if stop < text.Len() {
			stop++
		}
		doc.Edit(func(e *richtext.Edit) { e.Replace(0, stop, richtext.Text{}); e.Select(0, 0) })
		merge.after = doc.Text()
	}
	a.current.Title = newTitle
	s.merges = append(s.merges, merge)
	// Match the rich editor's bounded history and release old shared snapshots.
	if len(s.merges) > 200 {
		copy(s.merges, s.merges[len(s.merges)-200:])
		clear(s.merges[200:])
		s.merges = s.merges[:200]
	}
	a.trackAutoSpace(doc)
	a.markDirty()
	a.capture()
	return true
}

func (a *app) undoAssistedRich(redo bool) {
	if a.doc == nil {
		return
	}
	s := a.assistState()
	before := a.doc.Text()
	if redo {
		redoRichText(a.doc)
	} else {
		a.doc.Undo()
	}
	for i := len(s.merges) - 1; i >= 0; i-- {
		m := &s.merges[i]
		if m.blockID != "" || m.doc != a.doc {
			continue
		}
		if !redo && before.Same(m.after) && a.doc.Text().Same(m.before) {
			a.current.Title, m.applied = m.oldTitle, false
			a.markDirty()
			break
		}
		if redo && before.Same(m.before) && a.doc.Text().Same(m.after) {
			a.current.Title, m.applied = m.newTitle, true
			a.markDirty()
			break
		}
	}
	a.trackAutoSpace(a.doc)
}

func (a *app) syncBlockTitleMerges() {
	s := a.assistState()
	for i := len(s.merges) - 1; i >= 0; i-- {
		m := &s.merges[i]
		if m.blockID == "" {
			continue
		}
		applied := a.blockEditor.doc.Find(m.blockID) == nil
		if applied != m.applied {
			m.applied = applied
			if applied {
				a.current.Title = m.newTitle
			} else {
				a.current.Title = m.oldTitle
			}
			a.markDirty()
		}
	}
}

// The title has a separate native text history. Route only the outstanding
// body/title merge through the body history; later title typing remains native.
func (a *app) undoTitleMerge(redo bool) bool {
	s := a.assistState()
	for i := len(s.merges) - 1; i >= 0; i-- {
		m := &s.merges[i]
		if m.applied == redo {
			continue
		}
		want := m.newTitle
		if redo {
			want = m.oldTitle
		}
		if a.current.Title != want {
			return false
		}
		if a.structured() {
			a.blockUndo(redo)
		} else {
			if m.doc != a.doc {
				return false
			}
			wantText := m.after
			if redo {
				wantText = m.before
			}
			if !a.doc.Text().Same(wantText) {
				return false
			}
			a.undoAssistedRich(redo)
			a.capture()
		}
		return true
	}
	return false
}

func (a *app) observeEditingAssist(doc *richtext.Document, event ui.InputEvent) {
	a.applyAutoSpace(doc)
	// Refresh the starting caret after pointer/key navigation and before input.
	a.trackAutoSpace(doc)
}

package main

import (
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
)

type blockTextGeometry struct {
	handle ui.Element
	font   ui.Font
	theme  *richtext.Theme
	spans  map[int][]ui.Span
	epoch  uint64
}
type blockTextPoint struct {
	id     string
	offset int
}
type blockTextDrag struct {
	geometry                            map[string]*blockTextGeometry
	origin                              string
	anchor, head                        blockTextPoint
	pending, dragging, released, active bool
	epoch                               int
	input                               *blockRangeInput
	releasePoint                        ui.Point
}

func (a *app) clearBlockTextRange() {
	if s := a.blockEditor; s != nil {
		d := &s.textDrag
		if d.input != nil {
			d.input.marked = ""
			d.input = nil
		}
		d.origin = ""
		d.pending, d.dragging, d.released, d.active = false, false, false, false
		d.epoch++
	}
}

// A document range uses rune offsets, independently of each editor's local caret.
func (a *app) orderedTextRange() ([]*blocks.Node, int, int) {
	s := a.blockEditor
	if s == nil || !s.textDrag.active {
		return nil, 0, 0
	}
	d := &s.textDrag
	var nodes []*blocks.Node
	s.doc.Root.Walk(func(n *blocks.Node) {
		if blocks.IsText(n) && n.Kind != "title" && !s.insideTable(n.ID) {
			nodes = append(nodes, n)
		}
	})
	first, last := -1, -1
	for i, n := range nodes {
		if n.ID == d.anchor.id {
			first = i
		}
		if n.ID == d.head.id {
			last = i
		}
	}
	if first < 0 || last < 0 {
		return nil, 0, 0
	}
	start, end := d.anchor.offset, d.head.offset
	if first > last {
		first, last = last, first
		start, end = end, start
	}
	return nodes[first : last+1], start, end
}

func (a *app) blockRangeFor(id string) (int, int, bool) {
	nodes, start, end := a.orderedTextRange()
	for i, n := range nodes {
		if n.ID == id {
			lo, hi := 0, a.blockField(n, a.documentColor).doc.Text().Len()
			if i == 0 {
				lo = start
			}
			if i == len(nodes)-1 {
				hi = end
			}
			return min(lo, hi), max(lo, hi), true
		}
	}
	return 0, 0, false
}

func (a *app) blockDragSpans(n *blocks.Node, doc *richtext.Document, font ui.Font, theme *richtext.Theme, c *ui.Context) func(int, richtext.ParagraphStyle, []ui.Span) []ui.Span {
	d := &a.blockEditor.textDrag
	if d.geometry == nil {
		d.geometry = map[string]*blockTextGeometry{}
	}
	g := d.geometry[n.ID]
	if g == nil {
		g = &blockTextGeometry{spans: map[int][]ui.Span{}}
		d.geometry[n.ID] = g
	}
	g.font, g.theme, g.epoch = font, theme, a.blockEditor.fieldEpoch
	find := a.findSpans(doc, n.ID)
	selection := c.Theme().Selection
	return func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		// Capture the editor's resolved run styles before applying view-only marks.
		g.spans[p] = append(g.spans[p][:0], spans...)
		if find != nil {
			spans = find(p, style, spans)
		}
		lo, hi, ok := a.blockRangeFor(n.ID)
		if !ok {
			return spans
		}
		offset, index := 0, 0
		for start := range doc.Text().Paragraphs() {
			if index == p {
				offset = start
				break
			}
			index++
		}
		var out []ui.Span
		for _, span := range spans {
			runes := []rune(span.Text)
			for len(runes) > 0 {
				end := offset + len(runes)
				piece := span
				if offset < lo {
					end = min(end, lo)
				} else if offset < hi {
					end = min(end, hi)
					piece.Background = selection
				}
				count := end - offset
				piece.Text = string(runes[:count])
				out = append(out, piece)
				runes, offset = runes[count:], end
			}
		}
		return out
	}
}

// Shape with the same paragraph insets, font, alignment and first-line indent
// as MyGo EditorBase. TextLayout positions are UTF-16; document offsets are runes.
func blockTextHit(g *blockTextGeometry, doc *richtext.Document, x, y float32) int {
	boxes := doc.VisibleParagraphs()
	if len(boxes) == 0 || y < boxes[0].Top {
		return 0
	}
	for i, box := range boxes {
		if y > box.Top+box.Height && i != len(boxes)-1 {
			continue
		}
		if y > box.Top+box.Height {
			return doc.Text().Len()
		}
		var previous richtext.Paragraph
		for start, paragraph := range doc.Text().Paragraphs() {
			if start != box.Start {
				previous = paragraph
				continue
			}
			st, font, theme := paragraph.Style, g.font, g.theme
			left := float32(st.Indent) * font.Size * theme.Indent
			if st.List != richtext.NoList {
				left += font.Size * theme.Indent
			}
			if st.Quote {
				left += font.Size * theme.Indent * .75 * float32(max(1, st.QuoteDepth))
			}
			right := float32(0)
			if st.CodeBlock {
				right = font.Size * theme.CodeBlockPadding[0]
				left += right
			}
			indent := float32(0)
			body := func(s richtext.ParagraphStyle) bool {
				return s.Heading == 0 && s.List == richtext.NoList && !s.CodeBlock && s.Align == ui.Start
			}
			if box.Index > 0 && body(st) && body(previous.Style) && pText(previous) != "" && st.Indent == previous.Style.Indent && st.Quote == previous.Style.Quote && st.QuoteDepth == previous.Style.QuoteDepth {
				indent = font.Size * theme.FirstLineIndent
			}
			if st.Heading > 0 {
				h := theme.Headings[min(st.Heading, 6)-1]
				font.Size *= h.Size
				font.Weight = h.Weight
			} else if st.CodeBlock {
				font.Family = theme.CodeFont
				font.Size *= theme.CodeSize
			}
			layout := ui.ShapeRichTextWith(g.spans[box.Index], font, ui.TextShape{Width: max(1, g.handle.LayoutBounds().W-left-right), Align: st.Align, Indent: indent})
			index := layout.IndexAt(ui.Point{X: x - left, Y: y - box.Top})
			units := utf16.Encode([]rune(pText(paragraph)))
			index = min(max(0, index), len(units))
			return box.Start + len(utf16.Decode(units[:index]))
		}
	}
	return doc.Text().Len()
}

func (a *app) updateBlockTextDrag(c *ui.Context, list ui.Element) {
	s := a.blockEditor
	d := &s.textDrag
	if d.origin == "" || (!d.dragging && !d.released) {
		return
	}
	if d.pending {
		if f := s.fields[d.origin]; f != nil {
			anchor, _ := f.doc.Selection()
			d.anchor = blockTextPoint{d.origin, anchor}
			d.head = d.anchor
		}
		d.pending = false
	}
	x, y, _ := list.PointerPosition()
	wx, wy := list.LocalToWindow(x, y)
	if d.released {
		// Native menus can move the global pointer before the release frame.
		// Freeze the endpoint at the pointer-up event's window coordinates.
		wx, wy = d.releasePoint.X, d.releasePoint.Y
	}
	var target string
	distance := float32(1e30)
	for id, g := range d.geometry {
		if g.epoch != s.fieldEpoch || s.doc.Find(id) == nil || s.insideTable(id) {
			continue
		}
		r := g.handle.LayoutBounds()
		if r.W <= 0 {
			continue
		}
		lx, ly, _ := g.handle.WindowToLocal(wx, wy)
		gap := max(-ly, ly-r.H, 0)*10000 + max(-lx, lx-r.W, 0)
		if gap < distance || gap == distance && id < target {
			target, distance = id, gap
		}
	}
	if g := d.geometry[target]; g != nil {
		if field := s.fields[target]; field != nil {
			x, y, _ := g.handle.WindowToLocal(wx, wy)
			next := blockTextPoint{target, blockTextHit(g, field.doc, x, y)}
			if d.head != next {
				d.input = nil
				d.head = next
				d.active = target != d.anchor.id
				d.epoch++
				c.AnimationFrame()
			}
		}
	}
	if d.released {
		d.dragging, d.released = false, false
	}
	if d.dragging {
		r := list.LayoutBounds()
		if y > r.H-24 {
			a.pageScroll.Y += 12
			c.AnimationFrame()
		}
		if y < 24 {
			a.pageScroll.Y = max(0, a.pageScroll.Y-12)
			c.AnimationFrame()
		}
	}
}

func (a *app) observeBlockTextDrag(n *blocks.Node, event ui.InputEvent) {
	s := a.blockEditor
	d := &s.textDrag
	if event.Kind == ui.InputPointerDown && event.Button == 0 && !s.insideTable(n.ID) {
		d.origin, d.pending, d.dragging = n.ID, true, true
	}
}

func (a *app) copyBlockTextRange(cut bool) bool {
	nodes, start, end := a.orderedTextRange()
	if len(nodes) == 0 {
		return false
	}
	var plain []string
	root := blocks.New("root")
	for i, n := range nodes {
		doc := a.blockField(n, a.documentColor).doc
		lo, hi := 0, doc.Text().Len()
		if i == 0 {
			lo = start
		}
		if i == len(nodes)-1 {
			hi = end
		}
		text := doc.Text().Slice(lo, hi)
		plain = append(plain, text.String())
		root.Children = append(root.Children, blocks.FromRich(text, n)...)
	}
	parsed, _ := blocks.Parse(root.XML(), "xml")
	html, _ := parsed.HTML(blocks.ExportOptions{})
	a.services.WriteClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(strings.Join(plain, "\n"))), transfer.Bytes(transfer.HTML, []byte(html)), transfer.Bytes(transfer.Format("application/vnd.mory.docxml"), []byte(root.XML())))))
	if cut {
		a.replaceBlockTextRange("")
	}
	return true
}

func (a *app) replaceBlockTextRange(text string) bool {
	nodes, start, end := a.orderedTextRange()
	if len(nodes) == 0 {
		return false
	}
	s := a.blockEditor
	a.captureBlocks()
	first, last := nodes[0], nodes[len(nodes)-1]
	before := a.blockField(first, a.documentColor).doc.Text().Slice(0, start)
	lastDoc := a.blockField(last, a.documentColor).doc
	after := lastDoc.Text().Slice(end, lastDoc.Text().Len())
	merged := richtext.NewDocument(before)
	merged.SetSelection(before.Len(), before.Len())
	merged.InsertText(text)
	at := merged.Text().Len()
	merged.Edit(func(e *richtext.Edit) { e.Replace(at, at, after) })
	replacement := blocks.FromRich(merged.Text(), first)
	if len(replacement) == 0 {
		replacement = []*blocks.Node{blocks.Paragraph("")}
	}
	firstID := first.ID
	replacement[0].ID = firstID
	// The structural change is one history step. The immediately following
	// native text/IME commit coalesces with it instead of creating a second undo.
	err := s.doc.Transaction(func() error {
		parent, at := s.doc.Parent(firstID)
		if parent == nil {
			return nil
		}
		if err := s.doc.Splice(parent.ID, at, 1, replacement...); err != nil {
			return err
		}
		for _, n := range nodes[1:] {
			if s.doc.Find(n.ID) != nil {
				if err := s.doc.Remove(n.ID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if a.fail(err) {
		return true
	}
	origin := s.fields[s.textDrag.origin]
	if origin == nil {
		origin = a.blockField(first, a.documentColor)
	}
	a.clearBlockTextRange()
	s.fields = map[string]*blockField{}
	if len(replacement) == 1 {
		origin.doc.SetText(merged.Text())
		origin.doc.SetSelection(at, at)
		origin.version, origin.nodeID = origin.doc.Version(), firstID
		s.fields[firstID] = origin
		s.active, s.focus, s.focusAt = firstID, firstID, at
		a.doc = origin.doc
	} else {
		// Each new row owns only its paragraph, never the entire merged text.
		// Otherwise the next edit would splice the suffix into the tree twice.
		offset := at
		for _, n := range replacement {
			s.active, s.focus, s.focusAt = n.ID, n.ID, offset
			length := len([]rune(n.Plain()))
			if offset <= length {
				break
			}
			offset -= length + 1
		}
		a.doc = a.blockField(s.doc.Find(s.active), a.documentColor).doc
	}
	s.lastTextID, s.lastTextVersion, s.lastText = firstID, s.doc.Version, time.Now()
	a.captureBlocks()
	return true
}

func (a *app) blockTextRangeCommand(command string) bool {
	if a.blockEditor == nil || !a.blockEditor.textDrag.active {
		return false
	}
	switch command {
	case "copy":
		return a.copyBlockTextRange(false)
	case "cut":
		return a.copyBlockTextRange(true)
	case "paste":
		return a.replaceBlockTextRange(a.services.ReadClipboard())
	case "delete":
		return a.replaceBlockTextRange("")
	}
	return false
}
func (a *app) blockTextRangeKey(key ui.Key, mods ui.Modifiers) bool {
	if a.blockEditor == nil || !a.blockEditor.textDrag.active {
		return false
	}
	if mods == 0 && (key == ui.KeyBackspace || key == ui.KeyDelete) {
		return a.replaceBlockTextRange("")
	}
	if mods == 0 && key == ui.KeyEnter {
		return a.replaceBlockTextRange("\n")
	}
	if mods&(ui.Cmd|ui.Ctrl) != 0 {
		switch key {
		case ui.KeyC:
			return a.copyBlockTextRange(false)
		case ui.KeyX:
			return a.copyBlockTextRange(true)
		case ui.KeyV:
			return a.replaceBlockTextRange(a.services.ReadClipboard())
		}
	}
	if key == ui.KeyLeft || key == ui.KeyRight || key == ui.KeyUp || key == ui.KeyDown || key == ui.KeyEscape {
		a.clearBlockTextRange()
	}
	return false
}

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/mathrender"
)

type blockField struct {
	doc     *richtext.Document
	code    *editor.State
	version uint64
	nodeID  string

	// ShapeText does not retain layouts itself. Cache the measured row height
	// while the block text, width and font stay unchanged.
	height        float32
	heightWidth   float32
	heightFont    ui.Font
	heightTheme   richtext.Theme
	heightVersion uint64
	heightValid   bool
	lastUsed      uint64
	restoreFocus  bool
}
type blockDrag struct{ ID string }
type blockSession struct {
	componentChoice        map[string]string
	doc                    *blocks.Document
	emptyBody              *blocks.Node // View-only paragraph until the first edit.
	fields                 map[string]*blockField
	active, focus          string
	attachmentFocus        bool
	focusAt                int
	list                   ui.ListState
	split                  splitScrollState
	foldedHeadings         map[string]bool
	foldPresentation       bool
	restoreRich            bool
	restoreHeading         int
	selection              map[string]bool
	tableID                string
	cells                  blocks.Rect
	cellAnchor             [2]int
	tableSelection         string // Empty while editing text; otherwise cell/range/row/column/table.
	tableSelectionFocus    bool
	tableResize            tableResizeState
	tableInsert            *tableInsertRequest
	properties             bool
	propertyID             string
	props                  map[string]string
	formulaOpen            bool
	formulaID, formulaText string
	version                uint64
	images                 map[string]*ui.Bitmap
	imagePending           map[string]bool
	imageErrors            map[string]bool
	lastTextID             string
	lastText               time.Time
	lastTextVersion        uint64
	chosen                 ui.Selection[string]
	selectAllID            string
	selectAllPending       bool
	textDrag               blockTextDrag
	tables                 map[string]tableCache
	fieldEpoch             uint64
	sourceRevision         uint64
	visibleCache           []*blocks.Node
	visibleCacheVersion    uint64
	visibleCacheFold       uint64
	foldVersion            uint64
	numberingReplay        bool
	headingPositions       []headingPosition
	blankDeletionInput     *blankDeletionInput
}

const maxCachedBlockFields = 256

type tableCache struct {
	node    *blocks.Node
	version uint64
	table   *blocks.Table
	simple  bool
	rows    *ui.ListState
	preview *markdown.Options
	cells   map[string]int
}

func newBlockSession(source, format string, sourceRevision uint64) (*blockSession, error) {
	doc, err := blocks.Parse(source, format)
	if err != nil {
		return nil, err
	}
	return &blockSession{doc: doc, fields: map[string]*blockField{}, version: doc.Version, sourceRevision: sourceRevision, selection: map[string]bool{}, images: map[string]*ui.Bitmap{}, imagePending: map[string]bool{}, imageErrors: map[string]bool{}, tables: map[string]tableCache{}, headingPositions: blockHeadingPositions(doc)}, nil
}

func (s *blockSession) insideTable(id string) bool {
	for parent, _ := s.doc.Parent(id); parent != nil; parent, _ = s.doc.Parent(parent.ID) {
		if parent.Kind == "td" || parent.Kind == "th" {
			return true
		}
	}
	return false
}

func (a *app) structured() bool {
	return a.blockEditor != nil && (a.mode == "Write" || a.mode == "Read")
}

func (a *app) splitPreview(c *ui.Context) {
	if a.blockEditor == nil || a.blockEditor.sourceRevision != a.sourceRevision {
		s, err := newBlockSession(a.current.Source, a.current.Format, a.sourceRevision)
		if err != nil {
			ui.Text(c, err.Error()).TextColor(c.Theme().Danger)
			return
		}
		a.blockEditor = s
	}
	if a.current.Format == "xml" || len(a.blockEditor.doc.Root.Children) > 0 {
		a.blockView(c, true)
	} else {
		documentScroll(c).Children(func() { markdown.View(c, a.current.Source, &a.preview).FillWidth() })
	}
}
func (a *app) enableBlocks() bool {
	if a.current == nil {
		return false
	}
	caret := 0
	if a.doc != nil {
		_, caret = a.doc.Selection()
	}
	a.capture()
	a.flushSource()
	session, err := newBlockSession(a.current.Source, a.current.Format, a.sourceRevision)
	if a.fail(err) {
		return false
	}
	a.blockEditor = session
	remaining := caret
	session.doc.Root.Walk(func(n *blocks.Node) {
		if session.active != "" || !blocks.IsText(n) || n.Kind == "title" {
			return
		}
		length := blocks.ToRich(n, blocks.RichOptions{}).Len()
		if remaining <= length {
			session.active = n.ID
			field := a.blockField(n, a.documentColor)
			field.doc.SetSelection(remaining, remaining)
			a.doc = field.doc
		} else {
			remaining -= length + 1
		}
	})
	return true
}

func (a *app) captureBlocks() {
	s := a.blockEditor
	if s == nil {
		return
	}
	a.applyBlankDeletionInput()
	// Ordinary typing cannot change heading order. Inspect the whole outline
	// only after structural commands or a field changes its paragraph shape.
	headingStructureChanged := s.doc.Version != s.version
	for id, f := range s.fields {
		docChanged := f.doc != nil && f.doc.Version() != f.version
		codeChanged := f.code != nil && f.code.Buffer.Version() != f.version
		if !docChanged && !codeChanged {
			continue
		}
		n := s.doc.Find(id)
		emptyBody := n == nil && s.emptyBody != nil && s.emptyBody.ID == id
		if emptyBody {
			n = s.emptyBody
		}
		if n == nil {
			delete(s.fields, id)
			continue
		}
		if f.doc != nil && f.doc.Version() != f.version {
			f.version = f.doc.Version()
			replacement := blocks.FromRich(f.doc.Text(), n)
			if len(replacement) != 1 || headingLevel(replacement[0]) != headingLevel(n) {
				headingStructureChanged = true
			}
			for _, node := range replacement {
				if node.Kind == "pre" {
					a.applyCodeFence(f.doc, node)
					break
				}
			}
			p, at := s.doc.Parent(id)
			count := 1
			if emptyBody {
				p, at, count = s.doc.Root, len(s.doc.Root.Children), 0
			}
			if p == nil {
				continue
			}
			if err := s.doc.Splice(p.ID, at, count, replacement...); a.fail(err) {
				continue
			}
			if emptyBody {
				s.emptyBody = nil
				// The first edit promotes the view-only field into a list row.
				// Transfer its caret to the row so later keystrokes keep arriving.
				s.active, s.focus = replacement[0].ID, replacement[0].ID
				_, s.focusAt = f.doc.Selection()
			}
			if len(replacement) == 1 && s.lastTextID == id && s.doc.Version == s.lastTextVersion+1 && time.Since(s.lastText) < 700*time.Millisecond {
				s.doc.Coalesce()
			}
			s.lastTextID, s.lastText = id, time.Now()
			s.lastTextVersion = s.doc.Version
			if len(replacement) > 1 || replacement[0].Kind == "pre" {
				_, caret := f.doc.Selection()
				start := 0
				for _, node := range replacement {
					if start > caret {
						break
					}
					s.active, s.focus, s.focusAt = node.ID, node.ID, caret-start
					start += len([]rune(node.Plain())) + 1
				}
				delete(s.fields, id)
			}
			if len(replacement) == 1 && f.doc.Text().String() == "/" {
				a.insertOpen = true
				a.insertQuery = ""
				a.slashPending = true
				a.slashOffset = 0
			}
		}
		if f.code != nil && f.code.Buffer.Version() != f.version {
			f.version = f.code.Buffer.Version()
			text := f.code.Buffer.String()
			a.fail(s.doc.Transform(id, func(n *blocks.Node) { n.Children = []*blocks.Node{blocks.New("code", blocks.Text(text))} }))
		}
	}
	if s.doc.Version != s.version {
		if headingStructureChanged {
			a.renumberBlockHeadings()
		}
		s.version = s.doc.Version
		// Match the large rich/source editors: the block tree is authoritative
		// until autosave or a source-consuming command flushes it. Ordinary
		// typing must not hash and serialize every block in a large document.
		a.blockPending = true
		if len(a.current.Source) <= 200000 {
			a.flushSource()
		}
		a.markDirty()
	}
}

func (a *app) blockUndo(redo bool) {
	s := a.blockEditor
	if s == nil {
		return
	}
	a.captureBlocks()
	a.clearBlockTextRange()
	active, caret := s.active, 0
	selectedTable, selectedRange, selectedKind := s.tableID, s.cells, s.tableSelection
	if field := s.fields[active]; field != nil {
		if field.doc != nil {
			_, caret = field.doc.Selection()
		}
		if field.code != nil {
			caret = field.code.Selection().Head
		}
	}
	s.lastTextID = ""
	if redo {
		s.doc.Redo()
	} else {
		s.doc.Undo()
	}
	a.syncBlockTitleMerges()
	s.fields = map[string]*blockField{}
	a.focusAfterBlockRemoval(0)
	if node := s.doc.Find(active); node != nil && (blocks.IsText(node) || node.Kind == "pre") {
		a.focusBlock(active, caret)
	}
	s.numberingReplay = true
	a.captureBlocks()
	s.numberingReplay = false
	if selectedKind != "" && s.doc.Find(selectedTable) != nil {
		a.selectTable(selectedTable, selectedRange, selectedKind)
	}
}

func (a *app) blockField(n *blocks.Node, color ui.Color) *blockField {
	s := a.blockEditor
	if f := s.fields[n.ID]; f != nil {
		f.lastUsed = s.fieldEpoch
		return f
	}
	text := blocks.ToRich(n, blocks.RichOptions{Color: func(name string) ui.Color { return a.namedColor("color", name, color) }, Background: func(name string) ui.Color { return a.namedColor("highlight", name, ui.Transparent) }, Object: func(object *blocks.Node) *richtext.Attachment { return a.inlineObject(object, color) }})
	if n.Attr("align") == "" {
		if _, cell := a.tableCell(n.ID); cell != nil && cell.Node.Attr("align") != "" {
			var paragraphs []richtext.Paragraph
			for _, p := range text.Paragraphs() {
				switch cell.Node.Attr("align") {
				case "center":
					p.Style.Align = ui.Center
				case "right":
					p.Style.Align = ui.End
				}
				paragraphs = append(paragraphs, p)
			}
			text = richtext.TextOf(paragraphs...)
		}
	}
	if parent, _ := s.doc.Parent(n.ID); parent != nil && parent.Kind == "ol" {
		var paragraphs []richtext.Paragraph
		for _, p := range text.Paragraphs() {
			p.Style.List = richtext.NoList
			paragraphs = append(paragraphs, p)
		}
		text = richtext.TextOf(paragraphs...)
	}
	f := &blockField{nodeID: n.ID, doc: richtext.NewDocument(text), lastUsed: s.fieldEpoch}
	f.version = f.doc.Version()
	s.fields[n.ID] = f
	if s.active == "" || s.active == n.ID {
		s.active = n.ID
		a.doc = f.doc
	}
	return f
}

// pruneFields bounds retained editor state after the user scrolls through a
// long document. Stable fields can be reconstructed from their block node;
// dirty or focused fields remain resident so no edit or selection is lost.
func (s *blockSession) pruneFields(limit int) {
	if limit <= 0 || len(s.fields) <= limit {
		return
	}
	type candidate struct {
		id   string
		used uint64
	}
	candidates := make([]candidate, 0, len(s.fields))
	for id, f := range s.fields {
		if id == s.active || id == s.focus || f == nil {
			continue
		}
		if f.doc != nil && f.doc.Version() != f.version {
			continue
		}
		if f.code != nil && f.code.Buffer.Version() != f.version {
			continue
		}
		candidates = append(candidates, candidate{id: id, used: f.lastUsed})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].used < candidates[j].used })
	remove := len(s.fields) - limit
	for i := 0; i < remove && i < len(candidates); i++ {
		delete(s.fields, candidates[i].id)
	}
}

func blockColor(name string, fallback ui.Color) ui.Color {
	if strings.HasPrefix(name, "#") {
		return ui.Hex(name)
	}
	palette := map[string]string{"gray": "#787774", "red": "#d44c47", "orange": "#d9730d", "yellow": "#b99527", "green": "#448361", "blue": "#337ea9", "purple": "#9065b0", "pink": "#c14c8a", "light-gray": "#f1f1ef", "light-red": "#fbe4e4", "light-orange": "#faebdd", "light-yellow": "#fbf3db", "light-green": "#edf3ec", "light-blue": "#e7f3f8", "light-purple": "#f4f0f7"}
	if hex := palette[name]; hex != "" {
		return ui.Hex(hex)
	}
	return fallback
}

func (a *app) inlineObject(n *blocks.Node, color ui.Color) *richtext.Attachment {
	label := n.Plain()
	switch n.Kind {
	case "latex":
		f, err := mathrender.Layout(n.Plain(), false, a.lib.Settings.FontSize, color, 0)
		if err == nil {
			return &richtext.Attachment{Name: n.Plain(), Width: f.Width, Height: f.Ascent + f.Depth, Draw: f.Draw}
		}
		label = "Invalid formula"
	case "time":
		label = n.Attr("date")
		if label == "" {
			label = n.Attr("time")
		}
		if label == "" {
			label = "Reminder"
		}
	case "cite", "doc-link":
		if title := n.Attr("title"); title != "" {
			label = "@" + title
		} else {
			label = "@Document"
		}
	case "button":
		if label == "" {
			label = n.Attr("text")
		}
		if label == "" {
			label = "Button"
		}
	case "img":
		path := n.Attr("href")
		if path == "" {
			path = n.Attr("path")
		}
		if image := a.blockImage(path); image != nil {
			return &richtext.Attachment{Name: n.Attr("caption"), Image: image, Width: float32(n.Float("width", 320))}
		}
	}
	if label == "" {
		label = n.Kind
	}
	font := ui.Font{Size: 13}
	layout := ui.ShapeText(label, font, 0)
	w, h := layout.Size()
	return &richtext.Attachment{Name: label, Width: w + 16, Height: h + 6, Draw: func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.Alpha(.08), 5)
		p.TextLayout(layout, r.X+8, r.Y+3, color)
	}}
}

func (a *app) blockImage(path string) *ui.Bitmap {
	if path == "" || a.blockEditor == nil {
		return nil
	}
	s := a.blockEditor
	if bitmap := s.images[path]; bitmap != nil {
		return bitmap
	}
	if s.imageErrors[path] {
		return nil
	}
	if isRemoteImageURL(path) {
		if a.win == nil {
			return nil
		}
		if s.imagePending[path] {
			return nil
		}
		s.imagePending[path] = true
		go func(session *blockSession, raw string) {
			data, contentType, err := fetchRemoteImage(raw)
			if err != nil && isWelcomeImageURL(raw) {
				data, err = os.ReadFile(filepath.Join(a.assetRoot(), "assets", "mory-welcome.png"))
				contentType = "image/png"
			}
			var bitmap *ui.Bitmap
			if err == nil {
				var source ui.ImageSource
				source, err = decodeImage(data, raw, contentType)
				if err == nil {
					bitmap, _ = source.(*ui.Bitmap)
					if bitmap == nil {
						err = fmt.Errorf("remote image is not a bitmap")
					}
				}
			}
			a.win.Update(func() {
				if a.blockEditor != session {
					return
				}
				delete(session.imagePending, raw)
				if err != nil {
					session.imageErrors[raw] = true
				} else {
					session.images[raw] = bitmap
				}
				a.win.Invalidate()
			})
		}(s, path)
		return nil
	}
	root, err := os.OpenRoot(a.assetRoot())
	if err != nil {
		return nil
	}
	defer root.Close()
	data, err := root.ReadFile(filepath.FromSlash(path))
	if err != nil {
		s.imageErrors[path] = true
		return nil
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		s.imageErrors[path] = true
		return nil
	}
	s.images[path] = bitmap
	return bitmap
}

func (a *app) blockView(c *ui.Context, readOnly bool) {
	// List hover is useful in a library, but looks like selected text in a
	// document. Keep selection feedback while leaving mere hover unpainted.
	theme := *c.Theme()
	theme.SurfaceHover = ui.Transparent
	ui.Themed(c.Key("document-blocks"), &theme).Background(ui.Transparent).Grow(1).FillWidth().MinHeight(0).Children(func() {
		a.blockListView(c, readOnly)
	})
}

func (a *app) blockListView(c *ui.Context, readOnly bool) {
	s := a.blockEditor
	a.captureBlocks()
	// While the page header is visible, inserting a block above the first body
	// row must grow the document downward instead of anchoring that row and
	// scrolling the cover/title away. Deeper in the document keep row anchoring.
	s.list.KeepOffset = a.mode != "Split" && a.pageScroll.Y < a.pageHeaderSpace()
	s.fieldEpoch++
	s.pruneFields(maxCachedBlockFields)
	visible := s.visibleBlocks()
	if !readOnly && len(visible) == 0 {
		// No body blocks exist to receive a promoted selection.
		s.selectAllPending = false
		// An empty document still has a mouse and keyboard target. Merely viewing
		// it must not insert a paragraph into the source or its undo history.
		if s.emptyBody == nil {
			s.emptyBody = blocks.Paragraph("")
		}
		if a.bodyFocus {
			a.focusBlock(s.emptyBody.ID, 0)
		}
		s.chosen.Clear()
		ui.Scroll(c.Key("empty-body")).Grow(1).FillWidth().TrackScroll(&a.pageScroll).Padding(a.pageHeaderSpace(), 0, 0).Children(func() { a.blockText(c, s.emptyBody, false) })
		return
	}
	s.list.Key = func(i int) any { return visible[i].ID }
	if !readOnly && a.bodyFocus {
		var target *blocks.Node
		s.doc.Root.Walk(func(n *blocks.Node) {
			if target == nil && n.Kind != "title" && (blocks.IsText(n) || n.Kind == "pre") {
				target = n
			}
		})
		// Documents made only of non-text blocks still need a typing target.
		if target == nil {
			target = blocks.Paragraph("")
			if a.fail(s.doc.Splice(s.doc.Root.ID, 0, 0, target)) {
				a.bodyFocus = false
				return
			}
		}
		a.focusBlock(target.ID, 0)
		visible = s.visibleBlocks()
	}
	s.list.Selection = &s.chosen
	if s.foldPresentation {
		s.list.Selection = nil
		s.list.Reorder = nil
	}
	s.list.MenuKeepsSelection = true
	if !readOnly && !s.foldPresentation {
		s.list.Reorder = func(rows []int, to int) {
			if len(rows) == 0 {
				return
			}
			dest := len(s.doc.Root.Children)
			if to < len(visible) {
				_, dest = s.doc.Parent(visible[to].ID)
			}
			ids := []string{}
			for _, row := range rows {
				ids = append(ids, visible[row].ID)
			}
			for _, id := range ids {
				a.fail(s.doc.Move(id, s.doc.Root.ID, dest))
			}
			a.captureBlocks()
		}
	}
	syncSplit := readOnly && a.mode == "Split"
	if syncSplit {
		s.split.sync(c, a.code, &s.list, a.current.Source, a.current.Format, visible)
	}
	list := ui.List(c, &s.list, len(visible), func(i int) {
		if syncSplit {
			ui.Column(c).FillWidth().Draw(func(_ *ui.Painter, r ui.Rect) {
				s.split.rows[i] = r
			}).Children(func() { a.blockNode(c, visible[i], readOnly, 0) })
		} else {
			a.blockNode(c, visible[i], readOnly, 0)
		}
	}).Grow(1).Gap(7).Label("Document blocks")
	if !readOnly {
		a.dismissBlockSelectionOnBlankClick(list)
		a.updateBlockTextDrag(c, list)
	}
	for id, geometry := range s.textDrag.geometry {
		if geometry.epoch != s.fieldEpoch {
			delete(s.textDrag.geometry, id)
		}
	}
	if !readOnly && s.attachmentFocus {
		s.attachmentFocus = false
		list.Focus()
	}
	if !readOnly && list.Focused() {
		a.textFocused = true
	}
	if !readOnly {
		list.HandleInput(func(event ui.InputEvent) bool {
			if event.Kind == ui.InputCommand && (event.Text == "undo" || event.Text == "redo") {
				a.blockUndo(event.Text == "redo")
				return true
			}
			return false
		})
	}
	if !readOnly && !s.foldPresentation && s.selectAllPending {
		s.selectAllPending = false
		a.selectAllBlocks()
		list.Focus()
		s.list.Selection = &s.chosen
	}
	if !readOnly && !s.foldPresentation && s.chosen.Len() > 0 && !c.FocusTakesText() {
		copyCommand, copyControl := list.Shortcut(ui.Cmd, ui.KeyC), list.Shortcut(ui.Ctrl, ui.KeyC)
		if copyCommand || copyControl {
			a.copyBlocks(c, false)
		}
		cutCommand, cutControl := list.Shortcut(ui.Cmd, ui.KeyX), list.Shortcut(ui.Ctrl, ui.KeyX)
		if cutCommand || cutControl {
			a.copyBlocks(c, true)
		}
		// Keep repeated Select All inclusive of blocks hidden by heading folds.
		_ = list.Shortcut(ui.Ctrl, ui.KeyA)
		list.ObserveInput(func(event ui.InputEvent) {
			if isSelectAllInput(event) {
				s.selectAllPending = true
			}
			if event.Kind == ui.InputCommand && event.Text == "delete" {
				a.deleteBlocks()
			}
		})
		backspace := list.Shortcut(0, ui.KeyBackspace)
		forwardDelete := list.Shortcut(0, ui.KeyDelete)
		if backspace || forwardDelete {
			a.deleteBlocks()
			c.AnimationFrame()
		}
	}
	if syncSplit {
		list.FillWidth().Margin(0, -documentScrollGutter, 0, 0).Padding(4, documentScrollGutter, 48, 0).TrackScroll(&s.split.scroll).Draw(func(_ *ui.Painter, r ui.Rect) {
			s.split.viewport = r
			clear(s.split.rows)
		}).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			s.split.geometryScroll = s.split.scroll.Y
			// Programmatic movement must not be echoed back as user input.
			if s.split.driven {
				s.split.lastPreview = s.split.scroll.Y
				s.split.driven = false
			}
		})
	} else {
		list.Margin(0, -documentScrollGutter, 0, -headingGutterWidth).Padding(a.pageHeaderSpace()+4, documentScrollGutter, 48, headingGutterWidth).TrackScroll(&a.pageScroll)
	}
	if !readOnly && !s.foldPresentation && s.chosen.Len() > 0 {
		ui.Row(c).Gap(8).Padding(6).Children(func() {
			if ghostButton(c, a.tr("Copy blocks")).KeepFocus().Clicked() {
				a.copyBlocks(c, false)
			}
			if ghostButton(c, a.tr("Cut blocks")).KeepFocus().Clicked() {
				a.copyBlocks(c, true)
			}
			if ghostButton(c, a.tr("Delete selected blocks")).KeepFocus().Clicked() {
				a.deleteBlocks()
			}
		})
	}
}

func (a *app) blockNode(c *ui.Context, n *blocks.Node, readOnly bool, depth int) {
	if depth > 80 {
		return
	}
	s := a.blockEditor
	t := c.Theme()
	row := ui.Row(c.Key(n.ID)).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(6)
	row.Children(func() {
		if !readOnly && depth == 0 && !s.foldPresentation {
			handle := ghostButton(c.Key("handle"), "⠿").Label(a.tr("Block actions ") + n.Kind).Tooltip(a.tr("Block actions ") + n.Kind).Padding(3).Width(21).Drag(blockDrag{n.ID})
			if !row.Hovered() && !handle.Hovered() && !handle.Focused() && !s.chosen.Has(n.ID) {
				handle.Opacity(0)
			}
			if handle.Clicked() {
				s.active = n.ID
				// A handle explicitly selects a block; typing into its text clears it.
				s.chosen.Clear()
				s.chosen.Add(n.ID)
			}
			handle.PopoverMenu(func(m *ui.Menu) { a.blockMenu(m, n) })
		}
		body := ui.Column(c).Grow(1).MinWidth(0).Gap(5)
		if color := n.Attr("background-color"); color != "" && n.Kind != "callout" && n.Kind != "table" {
			body.Background(a.namedColor("background", color, ui.Transparent)).Padding(8).Radius(5)
		}
		if _, over := ui.DragOver[blockDrag](body); over {
			body.Border(1, t.Accent)
		}
		if drag, ok := ui.Drop[blockDrag](body); ok && !readOnly {
			p, index := s.doc.Parent(n.ID)
			if p != nil {
				a.fail(s.doc.Move(drag.ID, p.ID, index))
				a.captureBlocks()
			}
		}
		body.Children(func() {
			switch {
			case blocks.IsText(n):
				a.blockText(c, n, readOnly)
			case n.Kind == "table":
				a.blockTable(c, n, readOnly, depth)
			case n.Kind == "grid":
				a.blockColumns(c, n, readOnly, depth)
			case n.Kind == "pre":
				a.blockCode(c, n, readOnly)
			case n.Kind == "details" || n.Kind == "tabs" || n.Kind == "tab-item":
				a.docusaurusComponent(c, n, readOnly, depth)
			case n.Kind == "mdx-source":
				ui.Text(c, a.tr("MDX source · edit in Source mode")).FontSize(12).TextColor(t.TextMuted)
				ui.Text(c, n.Plain()).Font("Menlo, Luo").FontSize(12)
			case n.Kind == "latex":
				a.blockMath(c, n, readOnly)
			case n.Kind == "img":
				a.blockPicture(c, n, readOnly)
			case n.Kind == "hr":
				ui.Box(c).Height(1).FillWidth().Background(t.Border).Margin(12, 0)
			case n.Kind == "callout":
				accent := ui.Hex(blocks.CalloutColor(n))
				ui.Row(c).Padding(14).Radius(8).Background(blockColor(n.Attr("background-color"), accent.Alpha(.08))).Border(1, blockColor(n.Attr("border-color"), accent.Alpha(.3))).Gap(12).Children(func() {
					emoji := n.Attr("emoji")
					if emoji == "" {
						emoji = "💡"
					}
					ui.Text(c, emoji).FontSize(22)
					ui.Column(c).Grow(1).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if readOnly {
								ui.Text(c, strings.ToUpper(blocks.CalloutType(n))).Bold().TextColor(accent)
							} else {
								kind := blocks.CalloutType(n)
								if ui.Select(c, &kind, calloutTypes).Label(a.tr("Callout type")).Width(132).Changed() {
									a.changeCalloutType(n.ID, kind)
								}
							}
							if title := n.Attr("title"); title != "" {
								ui.Text(c, title).Bold()
							}
						})
						for _, child := range blocks.Visible(n.Children) {
							a.blockNode(c, child, readOnly, depth+1)
						}
					})
				})
				if !readOnly {
					a.writeBelowBlock(c, n, "Write below callout")
				}
			case n.Kind == "blockquote":
				ui.Column(c).BorderWidth(0, 0, 0, 3).BorderColor(t.Accent.Alpha(.5)).Padding(4, 0, 4, 14).Children(func() {
					for _, child := range blocks.Visible(n.Children) {
						a.blockNode(c, child, readOnly, depth+1)
					}
				})
			case n.Kind == "ul" || n.Kind == "ol" || n.Kind == "column" || n.Kind == "markdown-group":
				children := blocks.Visible(n.Children)
				font := a.writingFont(".page")
				indent := a.docTheme.ListIndent(font)
				gap := indent * 0.25
				markerWidth, _ := ui.ShapeText(fmt.Sprintf("%d.", len(children)), font, 0).Size()
				for i, child := range children {
					if n.Kind == "ol" && child.Kind == "li" {
						// Reserve one marker column so wrapped text and multi-digit items align.
						ui.Row(c).AlignItems(ui.Start).Padding(0, 0, 0, max(0, indent-markerWidth-gap)).Gap(gap).Children(func() {
							ui.Textf(c, a.tr("%d."), i+1).Font(font.Family).FontSize(font.Size).LineHeight(font.LineHeight).Width(markerWidth).Shrink(0).TextAlign(ui.End).TextColor(t.Text)
							ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.blockNode(c, child, readOnly, depth+1) })
						})
					} else {
						a.blockNode(c, child, readOnly, depth+1)
					}
				}
			case n.Kind == "sub-page-list":
				for _, note := range a.lib.Notes {
					if note.Parent == a.current.ID && !note.Deleted {
						if ghostButton(c, a.displayTitle(note.Title)).Clicked() {
							a.openNote(note)
						}
					}
				}
			case n.Kind == "source" || n.Kind == "figure" || n.Kind == "bookmark" || n.Kind == "file" || n.Kind == "attachment" || n.Kind == "video":
				a.blockFile(c, n)
			case n.Kind == "countdown":
				a.blockCountdown(c, n, readOnly)
			default:
				ui.Column(c).Padding(12).Radius(6).Border(1, t.Border).Gap(8).Children(func() {
					ui.Text(c, n.Kind).Bold()
					if n.Plain() != "" {
						ui.Text(c, n.Plain())
					}
					if !readOnly && ghostButton(c, a.tr("Edit block properties")).Clicked() {
						a.editBlockProperties(n)
					}
				})
			}
		})
	})
	if level := headingLevel(n); level > 0 && depth == 0 && a.mode != "Split" {
		row.Children(func() {
			left := float32(-headingGutterWidth)
			top := float32(4)
			if field := s.fields[n.ID]; field != nil && field.doc != nil {
				if boxes := field.doc.VisibleParagraphs(); len(boxes) > 0 {
					top = boxes[0].Top + max(0, min(boxes[0].Height, 40)-24)/2
				}
			}
			button := a.headingToggle(c.Key("heading-toggle"), level, n.Plain(), s.headingFolded(n)).Absolute().Left(left).Top(top)
			if !row.Hovered() && !button.Hovered() && !button.Focused() && !s.headingFolded(n) {
				button.Opacity(0)
			}
			if button.Clicked() {
				a.toggleHeading(n)
				c.AnimationFrame()
			}
		})
	}
}

func (a *app) blockText(c *ui.Context, n *blocks.Node, readOnly bool) {
	s := a.blockEditor
	field := a.blockField(n, c.Theme().Text)
	font := a.writingFont(".page")
	if s.insideTable(n.ID) {
		font = a.docTheme.Font("table", font)
	}
	richTheme := a.docTheme.Rich(c.Theme(), font)
	if s.textDrag.active {
		// The document range paints selection; hide the captured editor's
		// independent local highlight without changing its drag anchor.
		richTheme.Selection = ui.RGBA(1, 1, 1, 0)
	}
	if len(n.Kind) == 2 && n.Kind[0] == 'h' && n.Kind[1] > '6' {
		richTheme.Headings[5].Size = a.docTheme.Length(n.Kind, "font-size", font.Size, font.Size, font.Size) / font.Size
	}
	ed := richtext.EditorBase(c.Key("text"), field.doc, richtext.EditorOptions{
		Label: "Block text " + n.ID, ReadOnly: readOnly, Font: font, Theme: richTheme, NoScrollbar: true,
		Spans: a.blockDragSpans(n, field.doc, font, richTheme, c), SpansVersion: a.findState.epoch + s.textDrag.epoch,
		OnLink: a.openLink, OnLinkCommand: func() { a.doc = field.doc; a.linkURL = field.doc.Formatting().Link; a.linkOpen = true },
		Menu: func(m *ui.Menu) {
			m.EditItems()
			a.webSearchMenu(m)
			if table, cell := a.tableCell(n.ID); cell != nil && !readOnly {
				m.Separator()
				if m.Item(a.tr("Select row")).Chosen() {
					a.selectTable(table.ID, blocks.Rect{Top: cell.Row, Bottom: cell.Row + cell.Rows - 1, Left: 0, Right: blocks.ReadTable(table).Columns - 1}, "row")
				}
				if m.Item(a.tr("Select column")).Chosen() {
					a.selectTable(table.ID, blocks.Rect{Top: 0, Bottom: blocks.ReadTable(table).Rows - 1, Left: cell.Column, Right: cell.Column + cell.Columns - 1}, "column")
				}
				if m.Item(a.tr("Select cell")).Chosen() {
					a.selectTable(table.ID, blocks.Rect{Top: cell.Row, Bottom: cell.Row, Left: cell.Column, Right: cell.Column}, "cell")
				}
			}
		},
		OnKey: func(key ui.Key, mods ui.Modifiers) bool {
			if readOnly {
				return false
			}
			if a.blockTextRangeKey(key, mods) {
				return true
			}
			if key == ui.KeyBackspace && mods == 0 && a.backspaceToTitle(field.doc, n.ID) {
				return true
			}
			// New fields created by a structural edit have no local undo stack.
			// Route the native editor's defaults to the document-wide history.
			if key == ui.KeyZ && (mods == ui.Cmd || mods == ui.Cmd|ui.Shift) {
				a.blockUndo(mods&ui.Shift != 0)
				return true
			}
			if key == ui.KeyV && (mods == ui.Cmd || mods == ui.Ctrl) && a.pasteTableCells(n.ID, a.services.ReadClipboard()) {
				return true
			}
			if s.tableSelection != "" {
				return a.tableSelectionKey(key, mods)
			}
			if s.insideTable(n.ID) && isBlockDeleteKey(key, mods) {
				anchor, caret := field.doc.Selection()
				if anchor == caret && (key == ui.KeyBackspace && caret == 0 || key == ui.KeyDelete && caret == field.doc.Text().Len()) {
					return true
				}
			}
			if isBlockDeleteKey(key, mods) && a.exitEmptyBlock(n.ID) {
				return true
			}
			return key == ui.KeyEnter && mods == 0 && a.exitEmptyList(n.ID)
		},
		OnCommand: func(command string) bool {
			if !readOnly && a.blockTextRangeCommand(command) {
				return true
			}
			if !readOnly && command == "paste" {
				return a.pasteTableCells(n.ID, a.services.ReadClipboard())
			}
			if !readOnly && (command == "undo" || command == "redo") {
				a.blockUndo(command == "redo")
				return true
			}
			return false
		},
	}).FillWidth()
	s.textDrag.geometry[n.ID].handle = ed
	if !readOnly {
		a.bindBlockRangeInput(c, ed, n.ID)
	}
	if a.modeCycleFocus && !readOnly && s.active == n.ID {
		ed.Focus()
		a.modeCycleFocus = false
	}
	a.hoverDocumentLink(c, ed, field.doc, font, richTheme)
	width := ed.LayoutBounds().W
	if width < 80 {
		width = 600
	}
	height := field.height
	version := field.doc.Version()
	if !field.heightValid || field.heightVersion != version || field.heightWidth != width || field.heightFont != font || field.heightTheme != *richTheme {
		height = float32(0)
		for _, p := range field.doc.Text().Paragraphs() {
			f := font
			if p.Style.Heading > 0 {
				h := richTheme.Headings[p.Style.Heading-1]
				f.Size *= h.Size
				f.Weight = h.Weight
			}
			text := pText(p)
			if text == "" {
				text = " "
			}
			inset := float32(p.Style.Indent) * richTheme.Indent * font.Size
			if p.Style.List != richtext.NoList {
				inset += richTheme.Indent * font.Size
			}
			_, h := ui.ShapeText(text, f, max(40, width-inset)).Size()
			for _, run := range p.Runs {
				if run.Attributes.Attachment != nil {
					h = max(h, run.Attributes.Attachment.Height+6)
				}
			}
			height += h + 8
		}
		field.height = height
		field.heightVersion = version
		field.heightWidth = width
		field.heightFont = font
		field.heightTheme = *richTheme
		field.heightValid = true
	}
	// Use the renderer's actual line boxes once available. Plain-text estimates
	// miss rich runs, CJK wrapping and theme changes and can leave dead space.
	paragraphs := 0
	var lastStyle richtext.ParagraphStyle
	for _, p := range field.doc.Text().Paragraphs() {
		paragraphs++
		lastStyle = p.Style
	}
	if boxes := field.doc.VisibleParagraphs(); len(boxes) == paragraphs && paragraphs > 0 {
		last := boxes[len(boxes)-1]
		height = last.Top + last.Height - boxes[0].Top
		if lastStyle.Heading > 0 {
			height += richTheme.Headings[lastStyle.Heading-1].Bottom * font.Size
		}
	}
	ed.Height(max(32, height+2))
	if n == s.emptyBody {
		ed.Height(180)
	}
	if field.restoreFocus {
		ed.Focus()
		field.restoreFocus = false
	}
	if ed.Focused() {
		a.textFocused = true
		s.active = n.ID
		a.doc = field.doc
		// List navigation must not consume Enter, arrows, or Select All in an editor.
		s.list.Selection = nil
		s.chosen.Clear()
		if s.tableSelection == "" {
			a.trackTableCaret(n.ID)
		}
	}
	if s.focus == n.ID {
		ed.Focus()
		s.list.Selection = nil
		field.doc.SetSelection(min(s.focusAt, field.doc.Text().Len()), min(s.focusAt, field.doc.Text().Len()))
		if a.bodyFocus {
			if a.bodyInput != "" {
				field.doc.InsertText(a.bodyInput)
			}
			a.bodyFocus, a.bodyInput = false, ""
		}
		s.focus = ""
	}
	a.bindWebSearchEditor(c, ed, field.doc, nil)
	if !readOnly {
		a.trackAutoSpace(field.doc)
		a.taskCheckboxControls(c, ed, field.doc, font, richTheme, 0)
		if s.insideTable(n.ID) {
			a.tableCellShortcuts(ed, n, field)
		} else {
			a.bodyIndentShortcuts(ed, field.doc)
		}
		a.headingStartEnter(ed, field.doc)
		// Ctrl+A is also supported on macOS, where the native binding is Cmd+A.
		if ed.Shortcut(ui.Ctrl, ui.KeyA) {
			field.doc.SetSelection(0, field.doc.Text().Len())
		}
		ed.OnPaste(func(text string) bool {
			if a.pasteTableCells(n.ID, text) {
				return true
			}
			a.queueInlineCode(field.doc, text)
			return false
		})
		ed.ObserveInput(func(event ui.InputEvent) {
			a.observeBlockTextDrag(n, event)
			a.observeEditingAssist(field.doc, event)
			if event.Kind == ui.InputPointerDown {
				s.tableSelection = ""
				a.trackTableCaret(n.ID)
			}
			if s.blankDeletionInput != nil {
				a.captureBlocks()
			}
			a.observeBlockSelectAll(n.ID, event)
			a.observeCodeFence(field.doc, event)
			if event.Kind != ui.InputKeyDown || s.textDrag.active {
				return
			}
			anchor, caret := field.doc.Selection()
			if anchor != caret {
				return
			}
			if isBlockDeleteKey(event.Key, event.Mods) && a.emptyBlockTarget(n.ID) != nil {
				// OnKey consumes the structural deletion before native formatting.
				return
			}
			if a.calloutBoundaryInput(n.ID, field, event) {
				return
			}
			if s.insideTable(n.ID) && a.tableBoundaryInput(n, field, event) {
				return
			}
			if event.Key == ui.KeyBackspace && caret == 0 && event.Mods == 0 {
				// Observers run before OnKey. Leave the first paragraph intact for
				// the joint title/body transaction instead of merging into XML title.
				if a.lib.Settings.BackspaceToTitle && a.firstBodyBlock() == n && n.Kind == "p" {
					return
				}
				if a.queueBlankDeletion(n.ID, field, -1) {
					return
				}
				a.mergeBlock(n.ID, -1)
			} else if event.Key == ui.KeyDelete && caret == field.doc.Text().Len() && event.Mods == 0 {
				if a.queueBlankDeletion(n.ID, field, 1) {
					return
				}
				a.mergeBlock(n.ID, 1)
			} else if (event.Key == ui.KeyUp || event.Key == ui.KeyLeft) && caret == 0 && event.Mods == 0 {
				a.focusAdjacent(n.ID, -1)
			} else if (event.Key == ui.KeyDown || event.Key == ui.KeyRight) && caret == field.doc.Text().Len() && event.Mods == 0 {
				a.focusAdjacent(n.ID, 1)
			}
		})
	}
	if n.Attr("folded") != "true" {
		for _, child := range n.Children {
			if blocks.IsBlock(child) {
				a.blockNode(c, child, readOnly, 1)
			}
		}
	}
}

func (a *app) focusAdjacent(id string, direction int) {
	s := a.blockEditor
	var all []*blocks.Node
	s.doc.Root.Walk(func(n *blocks.Node) {
		if (blocks.IsText(n) || n.Kind == "pre") && n.Kind != "title" {
			all = append(all, n)
		}
	})
	for i, n := range all {
		if n.ID == id && i+direction >= 0 && i+direction < len(all) {
			dest := all[i+direction]
			offset := 0
			if direction < 0 {
				offset = len([]rune(dest.Plain()))
			}
			a.focusBlock(dest.ID, offset)
			return
		}
	}
}
func (a *app) mergeBlock(id string, direction int) {
	s := a.blockEditor
	a.captureBlocks()
	p, index := s.doc.Parent(id)
	if p == nil {
		return
	}
	other := index + direction
	// Lossless Markdown separators are not editable blocks. Cross only blank
	// separators; unknown raw content must not disappear during a text join.
	for other >= 0 && other < len(p.Children) && p.Children[other].Kind == "#raw" && strings.TrimSpace(p.Children[other].Text) == "" {
		other += direction
	}
	if other < 0 || other >= len(p.Children) {
		return
	}
	current, adjacent := p.Children[index], p.Children[other]
	if current.Kind == "p" && blocks.ToRich(current, blocks.RichOptions{}).Len() == 0 && (blocks.IsText(adjacent) || adjacent.Kind == "pre") {
		// Removing an empty insertion target must not absorb or reformat code
		// and headings. Leave the caret in the adjacent editable text instead.
		if a.fail(s.doc.Remove(id)) {
			return
		}
		delete(s.fields, id)
		s.lastTextID = ""
		offset := 0
		if direction < 0 {
			offset = len([]rune(adjacent.Plain()))
		}
		a.focusBlock(adjacent.ID, offset)
		a.captureBlocks()
		return
	}
	if !blocks.IsText(adjacent) {
		return
	}
	left, right := index, other
	if left > right {
		left, right = right, left
	}
	first, second := p.Children[left], p.Children[right]
	caret := len([]rune(first.Plain()))
	merged := first.Clone()
	merged.Children = append(merged.Children, second.Clone().Children...)
	if a.fail(s.doc.Splice(p.ID, left, right-left+1, merged)) {
		return
	}
	s.lastTextID = ""
	s.fields = map[string]*blockField{}
	s.focus = merged.ID
	s.focusAt = caret
	a.captureBlocks()
}

func (a *app) blockMenu(m *ui.Menu, n *blocks.Node) {
	s := a.blockEditor
	if m.Item(a.tr("Insert paragraph below")).Chosen() {
		if n.Kind == "callout" || n.Kind == "pre" {
			a.leaveBlock(n.ID, 1, true)
		} else {
			p, index := s.doc.Parent(n.ID)
			if p != nil {
				fresh := blocks.Paragraph("")
				a.fail(s.doc.Splice(p.ID, index+1, 0, fresh))
				s.focus = fresh.ID
			}
		}
	}
	if m.Item(a.tr("Duplicate block")).Chosen() {
		p, index := s.doc.Parent(n.ID)
		if p != nil {
			copy := n.Clone()
			blocks.FreshIDs(copy)
			a.fail(s.doc.Splice(p.ID, index+1, 0, copy))
		}
	}
	folded := n.Attr("folded") == "true"
	if headingLevel(n) > 0 {
		folded = s.headingFolded(n)
	}
	if m.Item(a.tr("Fold content")).Checked(folded).Chosen() {
		if headingLevel(n) > 0 {
			a.toggleHeading(n)
		} else {
			a.fail(s.doc.Transform(n.ID, func(n *blocks.Node) {
				if folded {
					n.Set("folded", "")
				} else {
					n.Set("folded", "true")
				}
			}))
		}
	}
	if m.Item(a.tr("Properties…")).Chosen() {
		a.editBlockProperties(n)
	}
	m.Submenu(a.tr("Background"), func(m *ui.Menu) {
		for _, color := range []string{"Default", "light-gray", "light-red", "light-orange", "light-yellow", "light-green", "light-blue", "light-purple"} {
			if m.Item(a.tr(color)).Chosen() {
				a.fail(s.doc.Transform(n.ID, func(n *blocks.Node) {
					if color == "Default" {
						n.Set("background-color", "")
					} else {
						n.Set("background-color", color)
					}
				}))
			}
		}
	})
	m.Separator()
	if m.Item(a.tr("Delete block")).Chosen() {
		a.removeBlocks([]string{n.ID})
	}
	a.captureBlocks()
}

func (a *app) blockCode(c *ui.Context, n *blocks.Node, readOnly bool) {
	s := a.blockEditor
	f := s.fields[n.ID]
	if f == nil || f.code == nil {
		b := editor.NewBuffer(n.Plain())
		b.SetLanguage(codeLanguage(n.Attr("lang")))
		f = &blockField{nodeID: n.ID, code: &editor.State{Buffer: b, SoftWrap: n.Attr("wrap") == "true"}, version: b.Version(), lastUsed: s.fieldEpoch}
		s.fields[n.ID] = f
	} else {
		f.lastUsed = s.fieldEpoch
	}
	if title := n.Attr("caption"); title != "" {
		ui.Text(c, title).FontSize(12).Bold().Padding(8).FillWidth().Background(c.Theme().Surface)
	}
	ui.Row(c).Gap(8).Children(func() {
		language := n.Attr("lang")
		languageInput := ui.TextInput(c, &language).Label(a.tr("Code language")).Placeholder(a.tr("Plain text")).Width(140).Disabled(readOnly)
		if languageInput.Focused() {
			s.list.Selection = nil
		}
		if languageInput.Changed() {
			a.fail(s.doc.Transform(n.ID, func(n *blocks.Node) { n.Set("lang", language) }))
			f.code.Buffer.SetLanguage(codeLanguage(language))
		}
		wrap := n.Attr("wrap") == "true"
		if ui.Checkbox(c, &wrap, a.tr("Wrap")).Disabled(readOnly).Changed() {
			a.fail(s.doc.Transform(n.ID, func(n *blocks.Node) { n.Set("wrap", strconv.FormatBool(wrap)) }))
			f.code.SoftWrap = wrap
		}
		if ghostButton(c, a.tr("Copy code")).Clicked() {
			c.Services().WriteClipboard(f.code.Buffer.String())
		}
	})
	f.code.ReadOnly = readOnly
	// The document owns structural and code edits together. Consuming these
	// events prevents the code buffer's separate history from swallowing menu
	// undo, or losing redo after a document-level undo rebuilt the field.
	f.code.OnInput = func(event ui.InputEvent) bool {
		if a.blockEditor != s || readOnly || a.mode != "Write" {
			return false
		}
		a.observeBlockSelectAll(n.ID, event)
		if event.Kind == ui.InputKeyDown && event.Key == ui.KeyA && event.Mods == ui.Ctrl {
			f.code.Select(0, len([]rune(f.code.Buffer.String())))
			return true
		}
		if event.Kind == ui.InputKeyDown && isBlockDeleteKey(event.Key, event.Mods) && a.exitEmptyBlock(n.ID) {
			return true
		}
		if a.codeBoundaryInput(n.ID, f, event) {
			return true
		}
		for _, action := range []struct{ name, key, command string }{
			{"Undo", "Cmd+Z", "undo"}, {"Redo", "Cmd+Shift+Z", "redo"},
		} {
			matches := event.Kind == ui.InputCommand && event.Text == action.command
			if event.Kind == ui.InputKeyDown {
				mods, key, err := parseKey(a.keyFor(action.name, action.key))
				matches = err == nil && event.Mods == mods && event.Key == key
			}
			if matches {
				s.active = n.ID
				a.blockUndo(action.command == "redo")
				return true
			}
		}
		return false
	}
	f.code.Font = a.writingFont("pre")
	f.code.Theme = editor.DefaultTheme(c.Theme())
	f.code.Theme.Background = a.docTheme.Color("pre", "background-color", c.Theme().Surface)
	f.code.Theme.Text = a.docTheme.Color("pre", "color", c.Theme().Text)
	for kind, selector := range map[editor.TokenKind]string{editor.TokenComment: "comment", editor.TokenKeyword: "keyword", editor.TokenTag: "tag", editor.TokenString: "string", editor.TokenNumber: "number", editor.TokenConstant: "boolean", editor.TokenType: "class-name", editor.TokenAttribute: "attr-name", editor.TokenFunction: "function"} {
		style := f.code.Theme.Tokens[kind]
		style.Color = a.docTheme.Color(".token."+selector, "color", style.Color)
		f.code.Theme.Tokens[kind] = style
	}
	f.code.Theme.LineNumber = a.docTheme.Color(".line-numbers", "color", c.Theme().TextMuted)
	if a.docTheme.Value(".line-numbers", "display") == "none" {
		f.code.LineNumbers = editor.LineNumbersOff
	} else {
		f.code.LineNumbers = editor.LineNumbersOn
	}
	if strings.Contains(n.Attr("code-meta"), "showLineNumbers") {
		f.code.LineNumbers = editor.LineNumbersOn
	}
	f.code.LineBackgrounds = docusaurusCodeHighlights(f.code.Buffer.String(), n.Attr("code-meta"), c.Theme().Accent.Alpha(.10))
	if c.Theme().Dark {
		f.code.Theme = editor.DefaultTheme(c.Theme())
	}
	lines := strings.Count(f.code.Buffer.String(), "\n") + 1
	f.code.ContextMenu = a.webSearchMenu
	ed := editor.View(c.Key("code"), f.code).Height(float32(min(24, max(3, lines)))*22 + 12).FillWidth().Label(a.tr("Code editor"))
	a.bindWebSearchEditor(c, ed, nil, f.code)
	if a.modeCycleFocus && !readOnly && s.active == n.ID {
		ed.Focus()
		a.modeCycleFocus = false
	}
	if ed.Focused() {
		s.active = n.ID
		a.textFocused = true
		s.list.Selection = nil
		s.chosen.Clear()
	}
	if s.focus == n.ID && !readOnly {
		ed.Focus()
		s.list.Selection = nil
		at := min(s.focusAt, len([]rune(f.code.Buffer.String())))
		f.code.Select(at, at)
		if a.bodyFocus {
			if a.bodyInput != "" {
				f.code.Insert(a.bodyInput)
			}
			a.bodyFocus, a.bodyInput = false, ""
		}
		s.focus = ""
	}
	if !readOnly {
		a.writeBelowBlock(c, n, "Write below code")
	}
}

func codeLanguage(name string) *editor.Language {
	name = strings.ToLower(strings.TrimSpace(name))
	ext := map[string]string{"python": "py", "javascript": "js", "typescript": "ts", "rust": "rs", "ruby": "rb", "shell": "sh", "bash": "sh", "csharp": "cs", "cpp": "cpp", "plaintext": "txt", "markdown": "md"}[strings.ToLower(name)]
	if ext == "" {
		ext = name
	}
	return editor.LanguageFor("code." + ext)
}

func (a *app) blockMath(c *ui.Context, n *blocks.Node, readOnly bool) {
	formula, err := mathrender.Layout(n.Plain(), true, a.lib.Settings.FontSize+2, c.Theme().Text, 0)
	if err != nil {
		ui.Text(c, err.Error()).TextColor(c.Theme().Danger)
	} else {
		ui.Box(c).Height(formula.Ascent + formula.Depth + 24).FillWidth().Draw(func(p *ui.Painter, r ui.Rect) {
			formula.Draw(p, ui.Rect{X: r.X + max(0, (r.W-formula.Width)/2), Y: r.Y + 12, W: r.W, H: r.H})
		}).Label(a.tr("Equation ") + n.Plain())
	}
	if !readOnly && ghostButton(c, a.tr("Edit equation")).Clicked() {
		s := a.blockEditor
		s.formulaID = n.ID
		s.formulaText = n.Plain()
		s.formulaOpen = true
	}
}

func (a *app) blockFile(c *ui.Context, n *blocks.Node) {
	source := n
	if n.Kind == "figure" {
		for _, child := range n.Children {
			if child.Kind == "source" {
				source = child
				break
			}
		}
	}
	name := source.Attr("name")
	if name == "" {
		name = source.Attr("title")
	}
	path := source.Attr("path")
	if path == "" {
		path = source.Attr("href")
	}
	if path == "" {
		path = source.Attr("src")
	}
	if name == "" {
		name = filepath.Base(path)
	}
	if ghostButton(c, "↗  "+name).Clicked() {
		a.openLink(path)
	}
	if path != "" && !strings.Contains(path, "://") {
		preview := n.Attr("view-type") == "Preview" || n.Kind == "video"
		if preview {
			if bitmap := a.fileThumbnail(path); bitmap != nil {
				ui.Image(c, bitmap).MaxWidth(600).Height(240).Fit(ui.Contain).Label(a.tr("Attachment thumbnail ") + name)
			}
		}
		ui.Row(c).Gap(8).Children(func() {
			if ghostButton(c, a.tr("Quick Look")).Label(a.tr("Preview ") + name).Clicked() {
				a.quickLook(path)
			}
			if a.mode == "Write" {
				if ui.Checkbox(c, &preview, a.tr("Preview thumbnail")).Changed() {
					a.fail(a.blockEditor.doc.Transform(n.ID, func(n *blocks.Node) {
						if preview {
							n.Set("view-type", "Preview")
						} else {
							n.Set("view-type", "Card")
						}
					}))
					a.captureBlocks()
				}
			}
		})
	}
}

func (a *app) blockCountdown(c *ui.Context, n *blocks.Node, readOnly bool) {
	duration := n.Int("duration", 300)
	start := int64(n.Int("start-time", 0))
	remaining := duration
	if start > 0 {
		remaining = max(0, duration-int(time.Now().UnixMilli()-start)/1000)
		c.After(time.Second)
	}
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, a.tr("%02d:%02d"), remaining/60, remaining%60).FontSize(30)
		if !readOnly {
			if ghostButton(c, a.tr("Start / reset")).Clicked() {
				a.fail(a.blockEditor.doc.Transform(n.ID, func(n *blocks.Node) { n.Set("start-time", fmt.Sprint(time.Now().UnixMilli())) }))
			}
			if ghostButton(c, a.tr("Stop")).Clicked() {
				a.fail(a.blockEditor.doc.Transform(n.ID, func(n *blocks.Node) { n.Set("start-time", "") }))
			}
		}
	})
}

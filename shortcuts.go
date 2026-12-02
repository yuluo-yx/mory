package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
)

type shortcut struct {
	Name, Key string
	// Native responder-chain commands use menu roles and leave Run nil.
	Run func()
}

func (a *app) actions() []shortcut {
	edit := func(fn func(*richtext.Document)) func() {
		return func() {
			if a.current != nil && a.mode == "Write" && a.doc != nil {
				if n, _ := a.tableSelectedCells(); n != nil {
					a.formatTableSelection(fn)
					return
				}
				fn(a.doc)
				a.capture()
			}
		}
	}
	toggle := func(name string, fn func(*richtext.Document)) func() {
		return func() {
			if n, _ := a.tableSelectedCells(); n != nil {
				a.toggleTableFormat(name)
				return
			}
			edit(fn)()
		}
	}
	items := []shortcut{
		{"Open welcome guide", "", a.openWelcome},
		{"Search notes", "Cmd+J", func() { a.home("All notes"); a.searchFocus = a.current == nil }},
		{"Import folder", "", func() { a.chooseLocal(true) }},
		{"Insert image or attachment", "", a.chooseAttachment},
		{"Plugins", "", func() { a.pluginsOpen = true }},
		{"New folder", "", func() { a.folderName, a.folderFrom = "", ""; a.folderOpen = true }},
		{"New note", "Cmd+N", func() { a.createNote("", "") }},
		{"New Markdown document", "", func() { a.createBlankNote("Markdown", a.folder, "") }},
		{"New MDX document", "", func() { a.createBlankNote("MDX", a.folder, "") }},
		{"New DocxXML document", "", func() { a.createBlankNote("DocxXML", a.folder, "") }},
		{"Quick note", "Cmd+Alt+N", a.quickNote},
		{"Import", "Cmd+O", a.chooseImport},
		{"Open local file", "Cmd+Shift+O", func() { a.chooseLocal(false) }},
		{"Save", "Cmd+S", func() { a.save() }},
		{"Export", "Cmd+Shift+E", a.exportMenuOpen},
		{"Print", "Cmd+Alt+P", a.printDocument},
		{"Library", "Cmd+Shift+F", func() { a.home("All notes") }},
		{"Focus mode", "Cmd+Shift+L", func() { a.focus = !a.focus }},
		{"Insert block", "Cmd+P", func() { a.insertOpen = true; a.insertQuery = "" }},
		{"Settings", "Cmd+,", func() { a.settingsOpen = true }},
		{"Shortcuts", "", func() { a.helpOpen = true }},
		{"Cycle editor mode", "Cmd+/", a.cycleEditorMode},
		{"Find", "Cmd+F", a.openFind},
		{"Web search", "", a.searchSelectedText},
		{"Replace", "Cmd+Alt+F", a.openFind},
		{"Write mode", "Cmd+Alt+1", func() { a.changeMode("Write") }},
		{"Read mode", "Cmd+Alt+2", func() { a.changeMode("Read") }},
		{"Source mode", "Cmd+Alt+3", func() { a.changeMode("Source") }},
		{"Split mode", "Cmd+Alt+4", func() { a.changeMode("Split") }},
		{"Outline", "Cmd+Shift+H", func() { a.outline = !a.outline }},
		{"Formatting toolbar", "Cmd+Shift+T", func() { a.setFormattingToolbarVisible(!a.formattingToolbarVisible()) }},
		{"Bold", "Cmd+B", toggle("Bold", (*richtext.Document).ToggleBold)},
		{"Italic", "Cmd+I", toggle("Italic", (*richtext.Document).ToggleItalic)},
		{"Underline", "Cmd+U", toggle("Underline", (*richtext.Document).ToggleUnderline)},
		{"Strikethrough", "Cmd+Shift+X", toggle("Strikethrough", (*richtext.Document).ToggleStrikethrough)},
		{"Inline code", "Cmd+Ctrl+C", toggle("Inline code", (*richtext.Document).ToggleCode)},
		{"Link", "Cmd+K", func() {
			if a.current != nil && a.mode == "Write" && a.doc != nil {
				a.linkURL, a.linkOpen = a.doc.Formatting().Link, true
			}
		}},
		{"Bullets", "Cmd+Shift+8", edit(func(d *richtext.Document) { d.ToggleList(richtext.Bullets) })},
		{"Numbers", "Cmd+Shift+7", edit(func(d *richtext.Document) { d.ToggleList(richtext.Numbers) })},
		{"Tasks", "Cmd+Shift+9", edit(func(d *richtext.Document) { d.ToggleList(richtext.Tasks) })},
		{"Quote", "Cmd+Shift+B", edit((*richtext.Document).ToggleQuote)},
		{"Code block", "Cmd+Alt+C", a.toggleCodeBlock},
		{"Indent", "Cmd+]", edit(func(d *richtext.Document) { d.Indent(1) })},
		{"Outdent", "Cmd+[", edit(func(d *richtext.Document) { d.Indent(-1) })},
		{"Align left", "Cmd+Shift+J", edit(func(d *richtext.Document) { d.SetAlign(ui.Start) })},
		{"Align center", "Cmd+Shift+M", edit(func(d *richtext.Document) { d.SetAlign(ui.Center) })},
		{"Align right", "Cmd+Shift+R", edit(func(d *richtext.Document) { d.SetAlign(ui.End) })},
		{"Undo", "Cmd+Z", func() {
			if a.structured() {
				a.blockUndo(false)
			} else if a.doc != nil && a.mode == "Write" {
				a.undoAssistedRich(false)
				a.capture()
			}
		}},
		{"Redo", "Cmd+Shift+Z", func() {
			if a.structured() {
				a.blockUndo(true)
			} else if a.doc != nil && a.mode == "Write" {
				a.undoAssistedRich(true)
				a.capture()
			}
		}},
		{"Paste", "Cmd+V", a.pasteStructured},
		{"Cut", "Cmd+X", nil}, {"Copy", "Cmd+C", nil}, {"Select all", "Cmd+A", nil},
		{"Close window", "Cmd+W", nil}, {"Quit", "Cmd+Q", nil},
		{"Hide", "Cmd+H", nil}, {"Hide others", "Cmd+Alt+H", nil},
		{"Full screen", "Ctrl+Cmd+F", nil},
		{"Open in new window", "", func() {
			if a.current != nil {
				a.openWindow(a.current)
			}
		}},
		{"Outline on Left", "", func() { a.setOutlineSide("Left") }},
		{"Outline on Right", "", func() { a.setOutlineSide("Right") }},
	}
	for level := 0; level <= 9; level++ {
		items = append(items, shortcut{fmt.Sprintf("Heading %d", level), fmt.Sprintf("Cmd+Ctrl+%d", level), func() { a.setHeading(level) }})
	}
	return items
}

func (a *app) keyFor(name, fallback string) string {
	// Older settings saved every default, including Cmd+/ for help. Reassign
	// that default until the user explicitly configures the new cycle action.
	if name == "Shortcuts" {
		if _, configured := a.lib.Settings.Keys["Cycle editor mode"]; !configured {
			if key, _ := canonicalKey(a.lib.Settings.Keys[name]); key == "Cmd+/" {
				return ""
			}
		}
	}
	if key, ok := a.lib.Settings.Keys[name]; ok {
		return key
	}
	return fallback
}

// Keep switching on the normal capture/flush path so unsaved edits in either
// editor are visible immediately in the next mode. Source-only guards remain.
func (a *app) cycleEditorMode() {
	if a.current == nil || a.settingsOpen || a.helpOpen || a.cssOpen {
		return
	}
	previous := a.mode
	next := map[string]string{"Write": "Source", "Source": "Read", "Read": "Split", "Split": "Write"}[previous]
	if next == "" {
		next = "Write"
	}
	a.changeMode(next)
	a.modeCycleFocus = a.mode != previous && a.mode != "Read"
	if a.modeCycleFocus && a.mode == "Write" && a.blockEditor != nil && a.blockEditor.active == "" {
		a.focusAfterBlockRemoval(0)
	}
}

func parseKey(source string) (ui.Modifiers, ui.Key, error) {
	var mods ui.Modifiers
	key := ui.KeyUnknown
	parts := strings.Split(source, "+")
	for i, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if i < len(parts)-1 {
			switch part {
			case "cmd", "command", "meta", "super":
				mods |= ui.Cmd
			case "ctrl", "control":
				mods |= ui.Ctrl
			case "alt", "option", "opt":
				mods |= ui.Alt
			case "shift":
				mods |= ui.Shift
			default:
				return 0, 0, fmt.Errorf("unknown modifier: %s", part)
			}
			continue
		}
		if len(part) >= 2 && part[0] == 'f' && func() bool {
			n, err := strconv.Atoi(part[1:])
			if err == nil && n >= 1 && n <= 12 {
				key = ui.KeyF1 + ui.Key(n-1)
				return true
			}
			return false
		}() {
		} else if len(part) == 1 && part[0] >= 'a' && part[0] <= 'z' {
			key = ui.KeyA + ui.Key(part[0]-'a')
		} else if len(part) == 1 && part[0] >= '0' && part[0] <= '9' {
			key = ui.Key0 + ui.Key(part[0]-'0')
		} else {
			key = map[string]ui.Key{",": ui.KeyComma, "/": ui.KeySlash, ".": ui.KeyPeriod, "[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "space": ui.KeySpace, "enter": ui.KeyEnter, "tab": ui.KeyTab, "escape": ui.KeyEscape, "backspace": ui.KeyBackspace, "delete": ui.KeyDelete, "left": ui.KeyLeft, "right": ui.KeyRight, "up": ui.KeyUp, "down": ui.KeyDown, "home": ui.KeyHome, "end": ui.KeyEnd, "return": ui.KeyEnter, "esc": ui.KeyEscape, "pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown, "-": ui.KeyMinus, "=": ui.KeyEqual, ";": ui.KeySemicolon, "\"": ui.KeyQuote, "backslash": ui.KeyBackslash, "`": ui.KeyBackquote}[part]
		}
	}
	if key == ui.KeyUnknown {
		return 0, 0, fmt.Errorf("invalid shortcut: %s", source)
	}
	return mods, key, nil
}

func (a *app) handleShortcuts(c *ui.Context) {
	if a.settingsOpen || a.helpOpen || a.cssOpen {
		return
	}
	actions := a.actions()
	assigned := map[string]bool{}
	for _, action := range actions {
		key, _ := canonicalKey(a.keyFor(action.Name, action.Key))
		if key != "" {
			assigned[key] = true
		}
		if action.Run == nil || isTextAction(action.Name) && (!a.textFocused || a.mode != "Write" || a.renameOpen || a.linkOpen) {
			continue
		}
		if mods, k, err := parseKey(key); err == nil && c.Shortcut(mods, k) {
			action.Run()
		}
	}
	// Consume disabled/rebound defaults only when no other action owns them.
	for _, action := range actions {
		if isTextAction(action.Name) && (!a.textFocused || a.mode != "Write") {
			continue
		}
		key, _ := canonicalKey(action.Key)
		if key != "" && !assigned[key] {
			if mods, k, err := parseKey(key); err == nil {
				_ = c.Shortcut(mods, k)
			}
		}
	}
}

func isTextAction(name string) bool {
	if strings.HasPrefix(name, "Heading ") {
		return true
	}
	switch name {
	case "Bold", "Italic", "Underline", "Strikethrough", "Inline code", "Link", "Bullets", "Numbers", "Tasks", "Quote", "Code block", "Indent", "Outdent", "Align left", "Align center", "Align right", "Undo", "Redo", "Paste":
		return true
	}
	return false
}

func (a *app) setHeading(level int) {
	if a.current == nil || a.doc == nil || a.mode != "Write" {
		return
	}
	if n, _ := a.tableSelectedCells(); n != nil {
		a.formatTableSelection(func(d *richtext.Document) { d.SetHeading(min(6, level)) })
		return
	}
	if level > 6 && a.blockEditor == nil {
		if !a.enableBlocks() {
			return
		}
	}
	if a.blockEditor != nil {
		s := a.blockEditor
		n := s.doc.Find(s.active)
		if n == nil || !blocks.IsText(n) {
			return
		}
		a.captureBlocks()
		anchor, caret := a.doc.Selection()
		before := s.doc.Version
		// Formatting is a separate user command, not part of preceding typing.
		s.lastTextID = ""
		a.fail(s.doc.Transform(n.ID, func(n *blocks.Node) {
			n.Kind = "p"
			if level > 0 {
				n.Kind = fmt.Sprintf("h%d", level)
			}
		}))
		formatted := s.doc.Version != before
		delete(s.fields, n.ID)
		a.doc = a.blockField(s.doc.Find(n.ID), a.documentColor).doc
		a.doc.SetSelection(anchor, caret)
		version := a.doc.Version()
		a.numberHeading(a.doc, level)
		numbered := a.doc.Version() != version
		a.captureBlocks()
		if formatted && numbered {
			// The prefix and heading style belong to the same undo step.
			s.doc.Coalesce()
		}
	} else {
		doc := a.doc
		anchor, caret := doc.Selection()
		start, end := doc.Text().ParagraphRange(caret)
		prefix := ""
		if level > 0 && anchor == caret && len(headingNumbers(doc.Text().Slice(start, end).String())) == 0 {
			prefix = nextHeadingNumber(a.precedingHeadings(doc, start), level)
		}
		// Apply the style and derived prefix atomically so one Undo restores
		// both the original paragraph and its selection.
		doc.Edit(func(e *richtext.Edit) {
			e.FormatParagraphs(min(anchor, caret), max(anchor, caret), func(p *richtext.ParagraphStyle) {
				p.Heading = max(0, min(level, 6))
				if p.Heading > 0 {
					p.List, p.Checked, p.CodeBlock = richtext.NoList, false, false
				}
			})
			if prefix != "" {
				e.ReplaceString(start, start, prefix, e.Text().AttributesAt(start))
				e.Select(anchor+len(prefix), caret+len(prefix))
			}
		})
		a.capture()
	}
}

package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

// Keep a persistent control identity, not an Element (which expires each frame)
// or a cached selection. Menu actions must read the selection at invocation time.
type webSearchState struct {
	context *ui.Context
	handle  ui.Handle
	noteID  string
	mode    string
	doc     *richtext.Document
	code    *editor.State
}

func (a *app) bindWebSearchEditor(c *ui.Context, ed ui.Element, doc *richtext.Document, code *editor.State) {
	if a.current == nil || !ed.Focused() {
		return
	}
	s := &a.webSearch
	// Reuse the handle as focus moves between blocks. Allocating one on every
	// focus change would retain unnecessary bindings in the UI engine.
	if bound := c.Resolve(s.handle); bound.Valid() && bound != ed {
		// A later control can take focus during this same build pass.
		s.handle = ui.Handle{}
	}
	s.context, s.noteID, s.mode, s.doc, s.code = c, a.current.ID, a.mode, doc, code
	ed.Bind(&s.handle)
}

func (a *app) selectedWebSearchText() string {
	s := &a.webSearch
	if a.current == nil || s.noteID != a.current.ID || s.mode != a.mode || s.context == nil || !s.handle.Focused(s.context) {
		return ""
	}
	if s.code != nil {
		return s.code.SelectedText()
	}
	if s.doc != nil {
		anchor, caret := s.doc.Selection()
		return s.doc.Text().Slice(min(anchor, caret), max(anchor, caret)).String()
	}
	return ""
}

func (a *app) canSearchSelectedText() bool {
	return strings.TrimSpace(a.selectedWebSearchText()) != ""
}

// Native menus persist between frames; update only when availability changes.
func (a *app) refreshWebSearchMenu() {
	item := a.webSearchMenuItem
	if item == nil {
		return
	}
	enabled := a.canSearchSelectedText()
	if item.IsEnabled() != enabled {
		item.SetEnabled(enabled)
	}
}

func (a *app) searchSelectedText() {
	text := a.selectedWebSearchText()
	if strings.TrimSpace(text) == "" {
		return
	}
	raw, err := webSearchURL(a.lib.Settings.SearchEngine, text)
	if err != nil {
		a.linkOpenFailed(err)
		return
	}
	a.openLink(raw)
}

// Extend each editor's existing menu, preserving its edit and table actions.
func (a *app) webSearchMenu(m *ui.Menu) {
	m.Separator()
	if m.Item(a.tr("Web search")).Disabled(!a.canSearchSelectedText()).Chosen() {
		a.searchSelectedText()
	}
}

func webSearchURL(engine, query string) (string, error) {
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("select text before searching the web")
	}
	var base string
	switch engine {
	case "", "Google":
		base = "https://www.google.com/search"
	case "Bing":
		base = "https://www.bing.com/search"
	case "DuckDuckGo":
		base = "https://duckduckgo.com/"
	default:
		return "", fmt.Errorf("unsupported search engine %q", engine)
	}
	return base + "?" + (url.Values{"q": {query}}).Encode(), nil
}

// Tests and native E2E can capture launches without opening a user's browser.
var openWebURL = platformOpenWebURL

func openExternalLink(raw, browser string) error {
	if !ui.SafeToOpen(raw) {
		return fmt.Errorf("unsupported external link")
	}
	scheme, _, _ := strings.Cut(raw, ":")
	if strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https") {
		if browser != "" && browser != "System" {
			return openWebURL(raw, browser)
		}
	}
	return openExternal(raw)
}

// Snapshot the preference on the UI thread; settings may change while macOS
// launches the browser. The nil-window path also supports the native UI tester.
func (a *app) launchExternalLink(raw string) {
	browser := a.lib.Settings.LinkBrowser
	if a.win == nil {
		a.linkOpenFailed(openExternalLink(raw, browser))
		return
	}
	win := a.win
	go func() {
		err := openExternalLink(raw, browser)
		win.Update(func() { a.linkOpenFailed(err) })
	}()
}

func (a *app) linkOpenFailed(err error) {
	if err != nil {
		a.problem = err.Error()
		a.status = "Could not open link"
	}
}

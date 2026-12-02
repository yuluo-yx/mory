package main

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestWebSearchURL(t *testing.T) {
	query := " cats & dogs + 中文? #/\n$(open example) "
	for engine, host := range map[string]string{"": "www.google.com", "Google": "www.google.com", "Bing": "www.bing.com", "DuckDuckGo": "duckduckgo.com"} {
		t.Run(engine, func(t *testing.T) {
			raw, err := webSearchURL(engine, query)
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(raw)
			if err != nil || u.Host != host || u.Scheme != "https" || u.Query().Get("q") != query || len(u.Query()) != 1 || u.Fragment != "" {
				t.Fatalf("incorrect search destination %q: %v", raw, err)
			}
		})
	}
	for _, tc := range [][2]string{{"Unknown", "query"}, {"Google", " \n\t"}} {
		if _, err := webSearchURL(tc[0], tc[1]); err == nil {
			t.Fatal("expected invalid search error", tc)
		}
	}
}

func captureWebLinks(t *testing.T) (*[]string, *[]string) {
	t.Helper()
	var system, chosen []string
	oldExternal, oldWeb := openExternal, openWebURL
	openExternal = func(raw string) error { system = append(system, raw); return nil }
	openWebURL = func(raw, browser string) error { chosen = append(chosen, browser+" "+raw); return nil }
	t.Cleanup(func() { openExternal, openWebURL = oldExternal, oldWeb })
	return &system, &chosen
}

func TestWebSearchLinkRouting(t *testing.T) {
	system, chosen := captureWebLinks(t)
	a := testApp(t)
	a.createNote("body", "Links")
	a.lib.Settings.LinkBrowser = "Firefox"
	for _, raw := range []string{"https://example.test/a?q=1", "HTTP://example.test/"} {
		a.openLink(raw)
	}
	a.openLink("mailto:person@example.test")
	if len(*chosen) != 2 || len(*system) != 1 || (*system)[0] != "mailto:person@example.test" {
		t.Fatal("web preference leaked into another protocol", *system, *chosen)
	}
	for _, preference := range []string{"", "System"} {
		a.lib.Settings.LinkBrowser = preference
		a.openLink("https://example.test/default")
	}
	if len(*system) != 3 || len(*chosen) != 2 {
		t.Fatal("system default did not use existing opener", *system, *chosen)
	}
	a.lib.Settings.LinkBrowser = "Firefox"
	for _, raw := range []string{"file:///tmp/example.txt", "assets/example.txt", "javascript:alert(1)", "data:text/html,hi", "https://example.test/\nunsafe", "https://example.test/\\unsafe", "//example.test/path", "mory-inline:missing"} {
		a.openLink(raw)
	}
	a.openLink("#heading")
	if a.preview.Anchor != "#heading" {
		t.Fatal("anchor stopped using the document handler")
	}
	target, err := a.lib.Create("Target", "destination", "markdown")
	if err != nil {
		t.Fatal(err)
	}
	a.openLink("mory:" + target.ID)
	if a.current != target || len(*system) != 3 || len(*chosen) != 2 {
		t.Fatal("internal or file links reached a browser", *system, *chosen)
	}
	openWebURL = func(string, string) error { return errors.New("Firefox is not installed") }
	a.openLink("https://example.test/missing")
	if a.problem != "Firefox is not installed" || a.status != "Could not open link" || len(*system) != 3 {
		t.Fatal("browser failure was hidden or fell back", a.problem, a.status, *system)
	}
	if err := openExternalLink("file:///tmp/file", "Firefox"); err == nil {
		t.Fatal("external launcher accepted a file URL")
	}
}

func TestWebSearchFocusedSelection(t *testing.T) {
	for _, tc := range []struct{ name, source, mode string }{
		{"rich", "Alpha 中文 & + omega", "Write"},
		{"structured", "<p>Alpha 中文 &amp; + omega</p><p>Other paragraph</p>", "Write"},
		{"source", "Alpha 中文 & + omega", "Source"},
		{"split", "Alpha 中文 & + omega", "Split"},
		{"code", "```text\nAlpha 中文 & + omega\n```", "Write"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			system, chosen := captureWebLinks(t)
			a := testApp(t)
			a.createNote(tc.source, "Web selection")
			a.changeMode(tc.mode)
			a.lib.Settings.SearchEngine = "Bing"
			a.lib.Settings.LinkBrowser = "Firefox"
			a.buildMenu(&mygo.MenuItem{Label: "Updates"})
			if a.webSearchMenuItem == nil || a.webSearchMenuItem.IsEnabled() {
				t.Fatal("native search menu enabled without a focused selection")
			}
			tt := ui.NewTester(a.view, 1280, 900)
			label := "Document editor"
			if tc.mode == "Source" || tc.mode == "Split" {
				label = "Source editor"
			} else if tc.name == "code" {
				label = "Code editor"
			} else if a.blockEditor != nil {
				label = "Block text " + firstBlock(a, "p").ID
			}
			click(t, tt, label)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Frame()
			if doc := a.webSearch.doc; doc != nil {
				anchor, caret := doc.Selection()
				doc.SetSelection(max(anchor, caret), min(anchor, caret))
			}
			text := a.selectedWebSearchText()
			if !strings.Contains(text, "Alpha 中文 & + omega") || !a.canSearchSelectedText() {
				t.Fatalf("focused selection unavailable: %q, state=%+v", text, a.webSearch)
			}
			if !a.webSearchMenuItem.IsEnabled() {
				t.Fatal("native search menu did not enable for selected text")
			}
			// Navigation can precede the next frame; reject a formerly focused
			// editor immediately when its note or presentation no longer matches.
			current, mode := a.current, a.mode
			a.current = nil
			if a.canSearchSelectedText() {
				t.Fatal("selection survived closing its note")
			}
			a.current, a.mode = current, "Read"
			if a.canSearchSelectedText() {
				t.Fatal("selection survived an editor mode change")
			}
			a.mode = mode
			a.searchSelectedText()
			if len(*chosen) != 1 || len(*system) != 0 {
				t.Fatal("search action did not launch preferred browser", *chosen, *system)
			}
			raw := strings.TrimPrefix((*chosen)[0], "Firefox ")
			u, err := url.Parse(raw)
			if err != nil || u.Host != "www.bing.com" || u.Query().Get("q") != text {
				t.Fatal("action searched the wrong selection", raw, err)
			}
			a.lib.Settings.SearchEngine = "Unsupported"
			a.searchSelectedText()
			if !strings.Contains(a.problem, "unsupported search engine") || len(*chosen) != 1 {
				t.Fatal("invalid search engine silently launched", a.problem, *chosen)
			}
			a.problem = ""
			a.lib.Settings.SearchEngine = "Bing"
			// Right-click inside the editor keeps its actual selected text.
			if err := tt.RightClick(label); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("Web search"); err != nil {
				t.Fatal("missing editor search menu", err, tt.Menu())
			}
			if len(*chosen) != 2 {
				t.Fatal("context menu did not search", *chosen)
			}
			// A find input owns focus even though its match remains selected in
			// the document. That stale selection must never launch a web search.
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Type("Alpha")
			if a.canSearchSelectedText() || a.webSearchMenuItem.IsEnabled() {
				t.Fatal("find field exposed stale document selection or enabled menu")
			}
			a.searchSelectedText()
			if len(*chosen) != 2 {
				t.Fatal("unfocused search launched a browser")
			}
			tt.Key(0, ui.KeyEscape)
			click(t, tt, label)
			tt.Key(0, ui.KeyRight)
			if a.canSearchSelectedText() || a.webSearchMenuItem.IsEnabled() {
				t.Fatal("empty selection or its native menu remained enabled")
			}
			a.searchSelectedText()
			if len(*chosen) != 2 {
				t.Fatal("empty search launched a browser")
			}
		})
	}
}

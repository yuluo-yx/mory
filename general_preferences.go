package main

import (
	"os"

	"github.com/yuluo-yx/mory/internal/library"
)

func (a *app) setStringPreference(value *string, next string) {
	previous := *value
	*value = next
	if !a.savePreferences() {
		*value = previous
	}
}

func (a *app) setBoolPreference(value *bool, next bool) {
	previous := *value
	*value = next
	if !a.savePreferences() {
		*value = previous
	}
}

// Restore only during primary startup; explicit file opens and new windows win.
func (a *app) restoreStartupDocument() {
	if a.current != nil || a.lib.Settings.StartupView != "Last document" {
		return
	}
	var latest *library.Note
	for _, n := range a.lib.Notes {
		if n.Deleted || n.Opened.IsZero() {
			continue
		}
		if n.External != "" {
			if _, err := os.Stat(n.External); err != nil {
				continue
			}
		}
		if latest == nil || n.Opened.After(latest.Opened) {
			latest = n
		}
	}
	if latest != nil {
		a.openNote(latest)
	}
}

func validNewNoteType(kind string) string {
	switch kind {
	case "MDX", "DocxXML":
		return kind
	default:
		return "Markdown"
	}
}

func (a *app) defaultNewNoteType() string {
	kind := a.lib.Settings.NewNoteType
	if kind == "" || kind == "Remember last" {
		kind = a.lib.Settings.LastNewNoteType
	}
	return validNewNoteType(kind)
}

func (a *app) createBlankNote(kind, folder, parent string) {
	if !a.save() {
		return
	}
	kind = validNewNoteType(kind)
	format, source, filename := "markdown", "", ""
	if kind == "DocxXML" {
		format, source = "xml", "<p></p>"
	} else if kind == "MDX" {
		filename = "Untitled.mdx"
	}
	var n *library.Note
	var err error
	if filename != "" {
		n, err = a.lib.CreateFile("", source, format, filename)
	} else {
		n, err = a.lib.Create("", source, format)
	}
	if a.fail(err) {
		return
	}
	n.Folder, n.Parent = folder, parent
	a.folder = folder
	a.openNote(n)
	if a.current == n && !a.saveFailed {
		a.setStringPreference(&a.lib.Settings.LastNewNoteType, kind)
	}
}

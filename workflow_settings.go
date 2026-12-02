package main

import "github.com/egoist/mygo/ui"

func (a *app) preferenceChoice(c *ui.Context, label, description string, value *string, fallback string, options []string) {
	settingsRow(c, a.tr(label), a.tr(description), func() {
		selected := *value
		valid := false
		for _, option := range options {
			valid = valid || selected == option
		}
		if !valid {
			selected = fallback
		}
		if a.selectText(c, &selected, options).Label(a.tr(label)).Width(170).Changed() {
			a.setStringPreference(value, selected)
		}
	})
}

func (a *app) workflowSettings(c *ui.Context) {
	settingsGroup(c, a.tr("Startup & new documents"), func() {
		a.preferenceChoice(c, "Open at startup", "Choose where to begin when you launch Mory.", &a.lib.Settings.StartupView, "Library", []string{"Library", "Last document"})
		settingsDivider(c)
		a.preferenceChoice(c, "Default new document type", "Used by New note and Quick note. Choose a type from File to remember it.", &a.lib.Settings.NewNoteType, "Remember last", []string{"Remember last", "Markdown", "MDX", "DocxXML"})
	})
	settingsGroup(c, a.tr("Writing behavior"), func() {
		settingsRow(c, a.tr("Backspace to title"), a.tr("At the start of the first plain paragraph in Write mode, merge it into the title."), func() {
			value := a.lib.Settings.BackspaceToTitle
			if ui.Switch(c, &value).Label(a.tr("Backspace to title")).Changed() {
				a.setBoolPreference(&a.lib.Settings.BackspaceToTitle, value)
			}
		})
		settingsDivider(c)
		settingsRow(c, a.tr("Automatic CJK spacing"), a.tr("In Write mode, separate Chinese text from Latin letters and numbers. Code, links and formulas are preserved."), func() {
			value := a.lib.Settings.AutoSpace
			if ui.Switch(c, &value).Label(a.tr("Automatic CJK spacing")).Changed() {
				a.setBoolPreference(&a.lib.Settings.AutoSpace, value)
			}
		})
	})
	settingsGroup(c, a.tr("Links & web search"), func() {
		browsers := availableLinkBrowsers()
		// Preserve an unavailable saved choice so the UI matches launch errors.
		selected := a.lib.Settings.LinkBrowser
		found := selected == ""
		for _, browser := range browsers {
			found = found || browser == selected
		}
		if !found {
			browsers = append(browsers, selected)
		}
		a.preferenceChoice(c, "Open web links with", "Choose an installed browser for document links and web searches.", &a.lib.Settings.LinkBrowser, "System", browsers)
		settingsDivider(c)
		a.preferenceChoice(c, "Web search engine", "Search selected editor text from the context menu or Edit menu.", &a.lib.Settings.SearchEngine, "Google", []string{"Google", "Bing", "DuckDuckGo"})
	})
}

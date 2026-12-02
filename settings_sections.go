package main

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// Section headings sit outside the shared surface so rows read as one group.
func settingsGroup(c *ui.Context, title string, content func()) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, title).Label(title+" section").Role(ui.RoleHeading).FontSize(13).Bold().Padding(0, 4)
		ui.Column(c).FillWidth().Radius(16).Background(c.Theme().Surface).
			Border(1, c.Theme().Border.Alpha(0.65)).Children(content)
	})
}

func settingsCard(c *ui.Context, title string, content func()) {
	settingsGroup(c, title, func() {
		ui.Column(c).FillWidth().Padding(18, 20).Gap(12).Children(content)
	})
}

func settingsDivider(c *ui.Context) {
	ui.Divider(c).FillWidth().Height(1).Background(c.Theme().Border.Alpha(0.65))
}

// Text may wrap while trailing controls retain their intrinsic size.
func settingsRow(c *ui.Context, title, description string, control func()) {
	ui.Row(c).FillWidth().Padding(16, 20).Gap(20).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, title).Label(title + " description").FillWidth()
			if description != "" {
				ui.Text(c, description).FillWidth().FontSize(13).TextColor(c.Theme().TextMuted)
			}
		})
		if control != nil {
			ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(control)
		}
	})
}

func (a *app) settingsContent(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(28).Padding(0, 0, 8).Children(func() {
		switch a.settingsTab {
		case "Editor":
			a.editorSettings(c)
		case "Themes":
			settingsGroup(c, a.tr("Appearance & Style"), func() {
				settingsRow(c, a.tr("Appearance"), "", func() {
					if a.selectText(c, &a.lib.Settings.Appearance, []string{"System", "Light", "Dark"}).Label(a.tr("Appearance")).Width(152).Changed() {
						a.savePreferences()
					}
				})
			})
			a.themeControls(c)
		case "Plugins":
			settingsGroup(c, a.tr("Your writing workbench"), func() {
				settingsRow(c, a.tr("Plugins"), a.tr("JavaScript transforms run locally in moejs."), func() {
					if ui.Button(c, a.tr("Manage")).Clicked() {
						a.pluginsOpen = true
					}
				})
				settingsDivider(c)
				settingsRow(c, a.tr("Your writing workbench"), a.tr("Add .js files exporting transform({ title, markdown }). Return { markdown } or { message }."), nil)
			})
		case "About":
			a.aboutSettings(c)
		default:
			a.generalSettings(c)
		}
	})
}

func (a *app) generalSettings(c *ui.Context) {
	settingsGroup(c, a.tr("Language"), func() {
		settingsRow(c, a.tr("Application language"), "", func() {
			language := "English"
			if a.lib.Settings.Language == "zh-CN" {
				language = "简体中文"
			}
			if ui.Select(c, &language, []string{"English", "简体中文"}).Label(a.tr("Application language")).Width(152).Changed() {
				code := "en"
				if language == "简体中文" {
					code = "zh-CN"
				}
				a.setLanguage(code)
			}
		})
	})
	settingsGroup(c, a.tr("Library & Storage"), func() {
		settingsRow(c, a.tr("Library & Storage"), a.lib.Dir, func() {
			if ui.Button(c, a.tr("Reveal library in Finder")).Clicked() {
				a.reveal(a.lib.Dir)
			}
		})
	})
	settingsGroup(c, a.tr("Default application"), func() {
		settingsRow(c, a.tr("Default application"), a.tr("Open .md, .markdown and .mdx files with Mory from Finder."), nil)
		settingsDivider(c)
		ui.Row(c).FillWidth().Padding(12, 20).Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
			if a.associationStatus != "" {
				ui.Text(c, a.associationStatus).FontSize(13).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0)
			}
			if ui.Button(c, a.tr("Make Mory the default Markdown app")).Clicked() {
				a.makeMarkdownDefault()
			}
		})
	})
	a.workflowSettings(c)
}

func (a *app) aboutSettings(c *ui.Context) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(0, 20, 4).Children(func() {
		ui.Image(c, appIcon()).Width(76).Height(76).Radius(18).Clip().Fit(ui.Contain).Label(a.tr("Mory app icon"))
		ui.Text(c, "Mory").FontSize(28).Bold()
		ui.Text(c, a.tr("A calm, local writing space for macOS.")).FontSize(14).TextColor(c.Theme().TextMuted)
		version := applicationVersion()
		ui.Text(c, a.trf("Version %s", version)).Label(a.tr("Application version")).Value(version).
			FontSize(12).TextColor(c.Theme().TextMuted).Padding(4, 10).Radius(12).Background(c.Theme().SurfaceHover.Alpha(0.5))
	})
	a.updateSettings(c)
	settingsGroup(c, a.tr("Made for your writing"), func() {
		settingsRow(c, a.tr("Made for your writing"), a.tr("Write and organize Markdown, MDX and DocxXML documents in a native macOS app. Switch between Write, Source, Split and Read to suit your work."), nil)
		settingsDivider(c)
		settingsRow(c, a.tr("Your work stays local"), a.tr("Your library and document history stay on this Mac. No account or background server is required. Import existing files and export your work whenever you need it."), nil)
	})
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Padding(0, 4).Children(func() {
		ui.Text(c, a.tr("Open source · MIT License")).FontSize(12).TextColor(c.Theme().TextMuted)
		if ghostButton(c, a.tr("Project on GitHub")).Clicked() {
			a.fail(openExternal("https://github.com/yuluo-yx/mory"))
		}
	})
}

func (a *app) editorSettings(c *ui.Context) {
	settingsGroup(c, a.tr("Editor Preferences"), func() {
		settingsRow(c, fmt.Sprintf(a.tr("Text size: %.0f"), a.lib.Settings.FontSize), "", func() {
			if ui.Button(c, "−").Label(a.tr("Smaller text")).Width(32).Disabled(a.lib.Settings.FontSize <= 12).Clicked() {
				a.lib.Settings.FontSize = max(12, a.lib.Settings.FontSize-1)
				a.docTheme = nil
				a.savePreferences()
			}
			if ui.Button(c, "+").Label(a.tr("Larger text")).Width(32).Disabled(a.lib.Settings.FontSize >= 30).Clicked() {
				a.lib.Settings.FontSize = min(30, a.lib.Settings.FontSize+1)
				a.docTheme = nil
				a.savePreferences()
			}
		})
		settingsDivider(c)
		settingsRow(c, a.tr("Show formatting toolbar"), a.tr("Hide the toolbar for more writing space. Formatting shortcuts remain available."), func() {
			visible := a.formattingToolbarVisible()
			if ui.Switch(c, &visible).Label(a.tr("Show formatting toolbar")).Changed() {
				a.setFormattingToolbarVisible(visible)
			}
		})
		settingsDivider(c)
		settingsRow(c, a.tr("Page placement"), a.tr("Position the cover, title and body together within the writing area."), func() {
			position := a.pagePosition()
			if a.selectText(c, &position, []string{"Left", "Center", "Right"}).Label(a.tr("Document position")).Width(140).Changed() {
				a.setPagePosition(position)
			}
		})
		settingsDivider(c)
		ui.Column(c).FillWidth().Padding(16, 20).Gap(8).Children(func() { a.pageWidthControls(c) })
	})
	settingsGroup(c, a.tr("Document outline"), func() {
		settingsRow(c, a.tr("Font size"), "", func() {
			size := fmt.Sprintf("%.0f", a.outlineFontSize())
			if ui.Select(c, &size, []string{"12", "13", "14", "15", "16", "17", "18", "19", "20", "21", "22"}).Label(a.tr("Outline text size")).Width(80).Changed() {
				value, err := strconv.Atoi(size)
				if err == nil {
					a.setOutlineFontSize(float32(value))
				}
			}
			if ghostButton(c, a.tr("Use default size")).Disabled(a.outlineFontSize() == defaultOutlineFontSize).Clicked() {
				a.setOutlineFontSize(defaultOutlineFontSize)
			}
		})
		ui.Column(c).FillWidth().Padding(0, 20, 16).Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14).Radius(8).Background(c.Theme().Background).Gap(6).Children(func() {
				ui.Text(c, a.tr("Outline preview")).Label(a.tr("Outline font preview")).FontSize(a.outlineFontSize())
				ui.Text(c, a.tr("Nested heading preview")).FontSize(a.outlineFontSize()).Padding(0, 0, 0, 12).TextColor(c.Theme().TextMuted)
			})
		})
		settingsDivider(c)
		settingsRow(c, a.tr("Outline position"), "", func() {
			side := a.outlineSide()
			if a.selectText(c, &side, []string{"Left", "Right"}).Label(a.tr("Outline placement")).Width(140).Changed() {
				a.setOutlineSide(side)
			}
		})
		settingsDivider(c)
		settingsRow(c, a.tr("Show outline"), "", func() { ui.Switch(c, &a.outline).Label(a.tr("Show outline")) })
	})
	a.historySettings(c)
}

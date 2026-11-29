package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) overlays(c *ui.Context) {
	a.syncNoteActionState()
	a.libraryOverlays(c)
	a.themeOverlay(c)
	a.blockOverlays(c)
	ui.Modal(c, &a.pluginsOpen, func() {
		ui.Column(c).Width(480).Gap(14).Children(func() {
			ui.Text(c, a.tr("Your writing workbench")).FontSize(22).Bold().LetterSpacing(-0.3)
			ui.Text(c, a.tr("JavaScript transforms run locally in moejs.")).TextColor(c.Theme().TextMuted)
			for _, p := range a.plugins {
				ui.Row(c.Key(p.Name)).Gap(10).AlignItems(ui.Center).Children(func() {
					enabled := !a.lib.Settings.DisabledPlugins[p.Name]
					if ui.Checkbox(c, &enabled, a.tr(p.Name)).Grow(1).Changed() {
						a.lib.Settings.DisabledPlugins[p.Name] = !enabled
						a.savePreferences()
					}
					if ui.Button(c, a.tr("Run")).Label(a.tr("Run ") + p.Name).Disabled(!enabled || a.current == nil).Clicked() {
						a.runPlugin(p)
						if a.problem == "" {
							a.pluginsOpen = false
						}
					}
				})
			}
			ui.Text(c, a.tr("Add .js files exporting transform for editing or exportDocument for the export menu.")).FontSize(12)
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, a.tr("Open plugin folder")).Clicked() {
					a.reveal(a.lib.Dir + "/plugins")
				}
				if ui.Button(c, a.tr("Reload plugins")).Clicked() {
					a.reloadPlugins()
				}
				if ui.PrimaryButton(c, a.tr("Done")).Clicked() {
					a.pluginsOpen = false
				}
			})
		})
	})
	a.insertMenu(c)
	a.tablePicker(c)
	if !a.insertOpen && !a.tablePickerOpen {
		a.slashPending = false
	}
	ui.Modal(c, &a.linkOpen, func() {
		ui.Column(c).Width(380).Gap(14).Children(func() {
			ui.Text(c, a.tr("Add a link")).FontSize(22)
			submit := formSubmitted(ui.TextInput(c, &a.linkURL).Label(a.tr("Link URL")).Placeholder("https://example.com").FillWidth().AutoFocus())
			ui.Row(c).Gap(8).Children(func() {
				if (ui.PrimaryButton(c, a.tr("Apply link")).Clicked() || submit) && a.doc != nil {
					a.applyLink(strings.TrimSpace(a.linkURL))
					a.linkOpen = false
					a.capture()
				}
				if ui.Button(c, a.tr("Remove link")).Clicked() && a.doc != nil {
					a.applyLink("")
					a.linkOpen = false
					a.capture()
				}
			})
		})
	})
	ui.Modal(c, &a.renameOpen, func() {
		submit := false
		if a.target == nil {
			return
		}
		t := c.Theme()
		ui.Column(c).Width(440).Gap(14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, a.tr("Document details")).FontSize(20).Bold().LetterSpacing(-0.3)
					ui.Text(c, a.tr("Configure note title, layout and metadata")).FontSize(12).TextColor(t.TextMuted)
				})
			})

			// Note Name Input Card
			ui.Column(c).Padding(12).Radius(8).Background(t.Surface).Border(1, t.Border.Alpha(0.6)).Gap(6).Children(func() {
				ui.Text(c, a.tr("Note name")).FontSize(12).Bold().TextColor(t.TextMuted)
				submit = formSubmitted(ui.TextInput(c, &a.renameTitle).Label(a.tr("Note name")).Placeholder(a.tr("Untitled")).FillWidth().AutoFocus())
			})

			a.documentControls(c)

			// Actions Footer
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if ui.Button(c, a.tr("Favorite")).Padding(5, 10).Radius(6).Clicked() {
					a.mutate(a.target, func() { a.target.Starred = !a.target.Starred })
					a.renameOpen = false
				}
				if ui.Button(c, a.tr("Pin")).Padding(5, 10).Radius(6).Clicked() {
					a.mutate(a.target, func() { a.target.Pinned = !a.target.Pinned })
					a.renameOpen = false
				}
				if ui.Button(c, a.tr("Duplicate")).Padding(5, 10).Radius(6).Clicked() {
					a.duplicate(a.target)
					a.renameOpen = false
				}
				if ui.Button(c, a.tr("Move…")).Padding(5, 10).Radius(6).Clicked() {
					a.moveFolder = a.target.Folder
					a.moveParent = a.target.Parent
					a.renameOpen = false
					a.moveOpen = true
				}
			})

			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, a.tr(deleteLabel(a.target))).Padding(5, 10).Radius(6).TextColor(ui.Hex("#ff3b30")).Clicked() {
					a.trash(a.target)
					a.renameOpen = false
				}
				ui.Box(c).Grow(1)
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, a.tr("Cancel")).Padding(5, 14).Radius(6).Clicked() {
						a.renameOpen = false
					}
					if (ui.PrimaryButton(c, a.tr("Rename")).Padding(5, 16).Radius(6).Clicked() || submit) && a.renameOpen {
						if strings.TrimSpace(a.renameTitle) == "" {
							a.problem = "Give your note a name."
						} else {
							a.mutate(a.target, func() {
								a.target.Title = strings.TrimSpace(a.renameTitle)
								if a.target == a.current {
									a.syncMetadata()
								}
							})
							a.renameOpen = false
						}
					}
				})
			})
		})
	})
	ui.Modal(c, &a.moveOpen, func() {
		ui.Column(c).Width(400).Gap(14).Children(func() {
			ui.Text(c, a.tr("Move document")).FontSize(24)
			ui.Text(c, a.tr("Folder (leave empty for the library root)"))
			submit := formSubmitted(ui.TextInput(c, &a.moveFolder).Label(a.tr("Folder name")).FillWidth().AutoFocus())
			ui.Text(c, a.tr("Parent document"))
			choices := []string{a.tr("None")}
			ids := map[string]string{"None": ""}
			selected := a.tr("None")
			for _, n := range a.lib.Notes {
				if n.Deleted || n == a.target {
					continue
				}
				label := a.displayTitle(n.Title) + " · " + n.ID[:6]
				choices = append(choices, label)
				ids[label] = n.ID
				if n.ID == a.moveParent {
					selected = label
				}
			}
			if ui.Select(c, &selected, choices).Label(a.tr("Parent document")).FillWidth().Changed() {
				a.moveParent = ids[selected]
			}
			if ui.Button(c, a.tr("Cancel")).Clicked() {
				a.moveOpen, a.batchMove = false, false
				a.moveFolder, a.moveParent = "", ""
			}
			if (ui.PrimaryButton(c, a.tr("Move")).Clicked() || submit) && a.moveOpen {
				if a.batchMove {
					a.batch("Move")
					a.batchMove = false
					a.moveOpen = false
				} else if a.target != nil && a.canParent(a.target.ID, a.moveParent) {
					a.mutate(a.target, func() { a.target.Folder = strings.TrimSpace(a.moveFolder); a.target.Parent = a.moveParent })
					a.moveOpen = false
				} else {
					a.problem = "A document cannot be moved inside its own descendants."
				}
			}
		})
	})
	ui.Modal(c, &a.deleteOpen, func() {
		if a.target == nil {
			return
		}
		ui.Column(c).Width(400).Gap(16).Children(func() {
			ui.Text(c, a.tr("In the Trash")).FontSize(24)
			ui.Text(c, a.displayTitle(a.target.Title))
			ui.Text(c, a.noteSummary(a.target))
			restoreLabel, explanation := "Restore note", "Restore this note and its deleted child notes, or permanently delete the group. Permanent deletion cannot be undone."
			if a.target.FolderTrash {
				restoreLabel = "Restore folder"
				explanation = "Restore this folder with its subfolders, notes, and external file references. Permanently deleting this group keeps original external files on disk."
				ui.Text(c, a.trf("Folder: %s", a.target.Folder)).FontSize(12).TextColor(c.Theme().TextMuted).FillWidth()
			}
			ui.Text(c, a.tr(explanation)).FillWidth()
			ui.Row(c).Gap(10).Children(func() {
				if ui.PrimaryButton(c, a.tr(restoreLabel)).Clicked() && a.restoreNote(a.target) {
					a.deleteOpen = false
				}
				if ui.Button(c, a.tr("Delete permanently")).Clicked() && !a.fail(a.lib.Purge(a.target)) {
					a.deleteOpen = false
				}
				if ui.Button(c, a.tr("Cancel")).Clicked() {
					a.deleteOpen = false
				}
			})
		})
	})
	ui.Modal(c, &a.exportOpen, func() {
		ui.Column(c).Width(360).Gap(12).Children(func() {
			ui.Text(c, a.tr("Take your words with you")).FontSize(22).Bold().LetterSpacing(-0.3)
			for _, format := range []string{"Markdown", "DocxXML", "HTML", "PDF"} {
				if ui.Button(c, a.tr("Export ")+format).FillWidth().Clicked() {
					a.exportOpen = false
					a.chooseExport(format)
				}
			}
			for _, p := range a.plugins {
				if p.Exporter && !a.lib.Settings.DisabledPlugins[p.Name] {
					if ui.Button(c, a.tr("Export ")+strings.TrimPrefix(p.Name, "User: ")).FillWidth().Clicked() {
						a.exportOpen = false
						a.choosePluginExport(p)
					}
				}
			}
		})
	})
	a.coverGallery(c)
	showError := a.problem != ""
	ui.Modal(c, &showError, func() {
		ui.Column(c).Width(440).Gap(16).Children(func() {
			missing := a.current != nil && a.missingExternal == a.current.ID
			attachment := a.attachmentProblemText()
			if missing {
				ui.Text(c, a.tr("Original file is missing")).FontSize(21).Bold()
				ui.Text(c, a.tr("The file may have been moved or deleted. Mory still has its last loaded content. Retry after restoring the file, or close this document to continue.")).FillWidth()
				ui.Text(c, a.current.External).FontSize(12).TextColor(c.Theme().TextMuted).FillWidth()
			} else if attachment != "" {
				ui.Text(c, a.tr("Could not add attachment")).FontSize(21).Bold()
				ui.Text(c, attachment).FillWidth()
			} else {
				ui.Text(c, a.tr("Something needs your attention")).FontSize(21).Bold()
				ui.Text(c, a.localizedProblem(a.problem)).FillWidth()
			}
			if a.dirty && attachment == "" {
				message := "Your edits are still in memory. Export a copy before closing."
				if missing || a.saveFailed {
					message = "Your edits are still in memory. Closing this document saves a recovery copy first."
				}
				ui.Text(c, a.tr(message)).TextColor(c.Theme().TextMuted).FillWidth()
				if ui.Button(c, a.tr("Export a copy")).Clicked() {
					a.problem = ""
					a.chooseExport("Markdown")
				}
			}
			if missing || a.saveFailed {
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, a.tr("Retry")).Clicked() {
						a.retryDocumentIO()
					}
					if ui.Button(c, a.tr("Close document")).Clicked() {
						a.closeFailedDocument()
					}
					if missing && !a.dirty {
						if ui.Button(c, a.tr("Remove from list")).Clicked() {
							a.trash(a.current)
							if a.current == nil {
								a.problem, a.missingExternal = "", ""
							}
						}
					}
				})
			}
			if ui.PrimaryButton(c, a.tr("Dismiss")).Clicked() {
				a.problem = ""
				showError = false
			}
		})
	})
	if !showError {
		a.problem = ""
	}
}

func (a *app) canParent(id, parent string) bool {
	seen := map[string]bool{id: true}
	for parent != "" {
		if seen[parent] {
			return false
		}
		seen[parent] = true
		n := a.lib.Get(parent)
		if n == nil {
			return false
		}
		parent = n.Parent
	}
	return true
}
func (a *app) exportMenuOpen() {
	if a.current != nil {
		a.exportOpen = true
	}
}

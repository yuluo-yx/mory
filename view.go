package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/document"
	"github.com/yuluo-yx/mory/internal/library"
	"github.com/yuluo-yx/mory/internal/typography"
)

func (a *app) theme(c *ui.Context) {
	dark := c.Theme().Dark
	if a.lib.Settings.Appearance == "Dark" {
		dark = true
	} else if a.lib.Settings.Appearance == "Light" {
		dark = false
	}
	t := *ui.LightTheme()
	if dark {
		t = *ui.DarkTheme()
	}
	t.Font = typography.Text
	t.FontSize = 13
	t.Radius = 9
	if dark {
		t.Background = ui.Hex("#1c1c1e")
		t.Surface = ui.Hex("#2c2c2e")
		t.SurfaceHover = ui.Hex("#3a3a3c")
		t.SurfacePressed = ui.Hex("#48484a")
		t.Border = ui.Hex("#38383a")
		t.Text = ui.Hex("#f5f5f7")
		t.TextMuted = ui.Hex("#98989d")
	} else {
		t.Background = ui.Hex("#ffffff")
		t.Surface = ui.Hex("#f5f5f7")
		t.SurfaceHover = ui.Hex("#e8e8ed")
		t.SurfacePressed = ui.Hex("#dedee3")
		t.Border = ui.Hex("#e5e5ea")
		t.Text = ui.Hex("#1d1d1f")
		t.TextMuted = ui.Hex("#86868b")
	}
	accent := "#007aff"
	t.Accent = ui.Hex(accent)
	t.AccentHover = ui.Hex("#0062cc")
	t.AccentPressed = ui.Hex("#004db3")
	t.AccentText = ui.Hex("#ffffff")
	t.Selection = t.Accent.Alpha(0.25)
	t.Focus = t.Accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	c.SetTheme(&t)
	a.reloadTheme()
	a.documentColor = a.pageTheme(&t).Text
}

func (a *app) view(c *ui.Context) {
	// Input outside the block editor also breaks a consecutive Select All pair.
	c.Root().ObserveInput(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown {
			a.linkHover.pressed = true
			a.linkHover.pending = ""
		} else if event.Kind == ui.InputPointerUp {
			a.linkHover.pressed = false
		}
		if a.blockEditor != nil && !isSelectAllInput(event) {
			a.observeBlockSelectAll("", event)
		}
	})
	a.services = c.Services()
	a.theme(c)
	a.pollUpdates(c)
	a.capture()
	a.beginLinkHover(c)
	defer a.endLinkHover()
	a.restoreUnfoldedEditor()
	if a.win != nil {
		a.refreshDisk()
		c.After(2 * time.Second)
	}
	if a.dirty && !a.saveFailed {
		if time.Since(a.dirtySince) > 700*time.Millisecond {
			a.save()
		} else {
			c.After(750 * time.Millisecond)
		}
	}
	a.handleShortcuts(c)
	if (a.settingsOpen || a.helpOpen) && !a.cssOpen && c.Shortcut(0, ui.KeyEscape) {
		a.closeSettings()
	}
	if a.helpOpen {
		a.settingsTab = "Keyboard shortcuts"
	}
	a.textFocused = false

	vibrant := c.Vibrancy()
	if vibrant {
		c.Root().Background(ui.Transparent)
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(c.Theme().Background).Children(func() {
		var sidebar ui.Element
		if (!a.focus && !a.sidebarHidden) || a.settingsOpen || a.helpOpen {
			sidebar = a.sidebar(c)
		}
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			if a.settingsOpen || a.helpOpen {
				a.settingsPage(c)
			} else if a.current == nil {
				a.homeView(c)
			} else {
				a.editorView(c)
			}
		})
		if (!a.focus && !a.sidebarHidden) || a.settingsOpen || a.helpOpen {
			a.sidebarResizer(c, sidebar)
		} else {
			a.sidebarDragging = false
		}
	})
	a.overlays(c)
}

func ghostButton(c *ui.Context, label string) ui.Element {
	btn := ui.Button(c, label).Background(ui.Transparent).Border(0, ui.Transparent).Padding(6, 10).Radius(6).Cursor(ui.CursorPointer)
	if btn.Pressed() {
		btn.Scale(0.97, 0.97)
	}
	return btn
}

const sidebarFontSize float32 = 15

func (a *app) sidebar(c *ui.Context) ui.Element {
	t := c.Theme()
	vibrant := c.Vibrancy()
	sideBg := t.Surface
	if vibrant {
		sideBg = ui.Transparent
	}
	bar := c.TitleBar()
	topPadding := float32(40)
	if bar.Height > 0 {
		topPadding = max(topPadding, bar.Height+14)
	}

	windowWidth, _ := c.Size()
	// Separate navigation trees retain their own scroll and keyboard state.
	navigationKey := "library-sidebar"
	if a.settingsOpen || a.helpOpen {
		navigationKey = "settings-sidebar"
	}
	sideCol := ui.Column(c.Key(navigationKey)).Width(a.visibleSidebarWidth(windowWidth)).Shrink(0).Background(sideBg).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Padding(topPadding, 12, 12).Gap(6)
	if bar.Height > 0 {
		sideCol.DragWindow()
	}
	sideCol.Children(func() {
		if a.settingsOpen || a.helpOpen {
			a.settingsNavigation(c)
			return
		}
		// Window control placeholder & sidebar toggle
		ui.Row(c).Height(24).AlignItems(ui.Center).Justify(ui.End).Padding(0, 6).Children(func() {
			a.updateBadge(c)
			btn := ghostButton(c, "").Label(a.tr("Toggle sidebar")).Tooltip(a.tr("Toggle sidebar")).Padding(3, 5).Radius(5)
			btn.Children(func() {
				ui.Icon(c, iconSidebar()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btn.Clicked() {
				// Collapsing library navigation must not enter focus mode or hide the outline.
				a.sidebarHidden = !a.sidebarHidden
			}
		})

		// Active Section Item: [Home] / All notes
		isHome := a.current == nil && (a.section == "All notes" || a.section == "") && a.folder == ""
		homeBtn := ghostButton(c, "").Label(a.tr("All notes")).FillWidth().Padding(8, 12).Radius(8)
		if isHome {
			homeBtn.Background(t.Accent.Alpha(0.18))
		} else if homeBtn.Hovered() {
			homeBtn.Background(t.SurfaceHover)
		}
		homeBtn.Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				iconColor := t.TextMuted
				if isHome {
					iconColor = t.Accent
				}
				ui.Icon(c, iconHome()).Width(16).Height(16).TextColor(iconColor)
				txt := ui.Text(c, a.tr("Home")).FontSize(sidebarFontSize).Grow(1)
				if isHome {
					txt.Bold().TextColor(t.Accent)
				}
			})
		})
		if homeBtn.Clicked() {
			a.home("All notes")
		}

		ui.Box(c).Height(6)

		// Section: My documents Header
		ui.Row(c).Padding(6, 8, 4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.tr("My documents")).FontSize(sidebarFontSize - 1).TextColor(t.TextMuted).Bold().Grow(1).LetterSpacing(-0.1)
			ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
				btnFolder := ghostButton(c, "").Tooltip(a.tr("New folder")).Label(a.tr("New folder")).Padding(3, 5).Radius(4)
				btnFolder.Children(func() {
					ui.Icon(c, iconFolder()).Width(13).Height(13).TextColor(t.TextMuted)
				})
				if btnFolder.Clicked() {
					a.folderFrom = ""
					a.folderName = ""
					a.folderOpen = true
				}
				btnNote := ghostButton(c, "").Tooltip(a.tr("New note")).Label(a.tr("New note")).Padding(3, 5).Radius(4)
				btnNote.Children(func() {
					ui.Icon(c, iconPlus()).Width(13).Height(13).TextColor(t.TextMuted)
				})
				if btnNote.Clicked() {
					a.createNote("", "")
				}
			})
		})

		// Document & Folder Tree
		ui.Scroll(c).Grow(1).Gap(1).Children(func() {
			seen := map[string]bool{}

			// Render Folders
			for _, folder := range a.lib.Folders() {
				a.treeFolder(c, folder, 0, seen)
			}

			// Root level notes (no folder assigned)
			for _, n := range a.lib.Query("All notes", "", "", "Manual") {
				if n.Folder != "" {
					continue
				}
				if n.Parent != "" && a.lib.Get(n.Parent) != nil && !a.lib.Get(n.Parent).Deleted {
					continue
				}
				a.treeNote(c, n, 0, seen)
			}
		})

		// Keep Settings outside the scrollable document tree.
		ui.Box(c).Height(1).FillWidth().Background(t.Border.Alpha(0.5)).Margin(4, 0)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			settingsBtn := ghostButton(c, "").Label(a.tr("Settings")).Radius(6).Padding(7, 10).Grow(1)
			if a.settingsOpen {
				settingsBtn.Background(t.SurfaceHover)
			}
			settingsBtn.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSettings()).Width(16).Height(16).TextColor(t.TextMuted)
					ui.Text(c, a.tr("Settings")).FontSize(sidebarFontSize)
				})
			})
			if settingsBtn.Clicked() {
				a.settingsOpen = true
			}
		})

		// Accessibility bridges for automation & testing
		ui.Row(c).Height(1).Width(1).Opacity(0).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0).Children(func() {
			for _, sec := range []string{"Recent", "Favorites"} {
				if b := ui.Button(c, "").Label(a.tr(sec)).Height(1).Width(1).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0); b.Clicked() {
					a.home(sec)
				}
			}
			if b := ui.Button(c, "").Label(a.tr("Plugins")).Height(1).Width(1).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0); b.Clicked() {
				a.pluginsOpen = true
			}
			if b := ui.Button(c, "").Label(a.tr("↓   Import documents")).Height(1).Width(1).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0); b.Clicked() {
				a.chooseImport()
			}
			if b := ui.Button(c, "").Label(a.tr("▱   Import folder")).Height(1).Width(1).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0); b.Clicked() {
				a.chooseLocal(true)
			}
			if b := ui.Button(c, "").Label(a.tr("↗   Open local file")).Height(1).Width(1).Background(ui.Transparent).Border(0, ui.Transparent).Padding(0); b.Clicked() {
				a.chooseLocal(false)
			}
		})
	})
	return sideCol
}

func (a *app) treeFolder(c *ui.Context, folder string, depth int, seen map[string]bool) {
	t := c.Theme()
	isCollapsed := a.collapsedFolders[folder]
	isActiveFolder := a.folder == folder
	leftPad := float32(4 + depth*16)

	btnFolder := ghostButton(c.Key("folder-"+folder), "").Label(a.tr("Folder ")+folder).Tooltip(folder).Expanded(!isCollapsed).FillWidth().Height(30).Shrink(0).Scale(1, 1).Radius(6).Padding(4, 6, 4, leftPad)
	showControls := btnFolder.Hovered() || btnFolder.FocusWithin() || isActiveFolder
	if isActiveFolder {
		btnFolder.Background(t.Accent.Alpha(0.12))
	} else if btnFolder.Hovered() {
		btnFolder.Background(t.SurfaceHover)
	}

	btnFolder.Children(func() {
		// Fill the button so trailing actions stay at the sidebar's right edge.
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			// Invisible controls retain their layout slots without taking input.
			chevronIcon := iconChevronDown()
			if isCollapsed {
				chevronIcon = iconChevronRight()
			}
			btnChevron := ghostButton(c.Key("chev-"+folder), "").Width(15).Shrink(0).Padding(1, 2).Radius(3)
			if !showControls && !isCollapsed {
				btnChevron.Invisible()
			}
			btnChevron.Children(func() {
				ui.Icon(c, chevronIcon).Width(11).Height(11).TextColor(t.TextMuted)
			})
			if btnChevron.Clicked() {
				a.collapsedFolders[folder] = !isCollapsed
			}

			ui.Icon(c, iconFolder()).Width(14).Height(14).Shrink(0).TextColor(t.Accent)
			displayName := library.FolderName(folder)
			txt := ui.Text(c, displayName).FontSize(sidebarFontSize).Grow(1).MinWidth(0).SingleLine()
			if isActiveFolder {
				txt.Bold().TextColor(t.Accent)
			}

			// Reserve action width so hover never changes title truncation.
			actions := ui.Row(c).Gap(5).Shrink(0).AlignItems(ui.Center)
			if !showControls {
				actions.Invisible()
			}
			actions.Children(func() {
				btnAddSubFolder := ghostButton(c.Key("add-sf-"+folder), "").Tooltip(a.tr("New folder")).Padding(2, 3).Radius(4)
				btnAddSubFolder.Children(func() {
					ui.Icon(c, iconFolderPlus()).Width(13).Height(13).TextColor(t.TextMuted)
				})
				if btnAddSubFolder.Clicked() {
					a.folderFrom = ""
					a.folderName = folder + "/"
					a.folderOpen = true
				}

				btnAdd := ghostButton(c.Key("add-f-"+folder), "").Label(a.tr("New note")).Tooltip(a.tr("New note")).Padding(2, 3).Radius(4)
				btnAdd.Children(func() {
					ui.Icon(c, iconPlus()).Width(12).Height(12).TextColor(t.TextMuted)
				})
				if btnAdd.Clicked() {
					a.folder = folder
					a.createNote("", "")
				}

				btnMoreFolder := ghostButton(c.Key("more-f-"+folder), "").Tooltip(a.tr("Folder")).Padding(2, 3).Radius(4)
				btnMoreFolder.Children(func() {
					ui.Icon(c, iconMore()).Width(12).Height(12).TextColor(t.TextMuted)
				})
				btnMoreFolder.PopoverMenuButton(func(m *ui.Menu) {
					if m.Item(a.tr("New note")).Chosen() {
						a.folder = folder
						a.createNote("", "")
					}
					if m.Item(a.tr("New folder")).Chosen() {
						a.folderFrom = ""
						a.folderName = folder + "/"
						a.folderOpen = true
					}
					if m.Item(a.tr("Edit folder…")).Chosen() {
						a.folderFrom = folder
						a.folderName = folder
						a.folderOpen = true
					}
					if m.Item(a.tr("Open storage folder in Finder")).Chosen() {
						a.openStorageInFinder()
					}
					m.Separator()
					if m.Item(a.tr("Delete folder…")).Chosen() {
						a.folderDeleteTarget, a.folderDeleteOpen = folder, true
					}
				})
			})
		})
	})

	btnFolder.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.tr("New note")).Chosen() {
			a.folder = folder
			a.createNote("", "")
		}
		if m.Item(a.tr("Edit folder…")).Chosen() {
			a.folderFrom = folder
			a.folderName = folder
			a.folderOpen = true
		}
		if m.Item(a.tr("Open storage folder in Finder")).Chosen() {
			a.openStorageInFinder()
		}
		m.Separator()
		if m.Item(a.tr("Delete folder…")).Chosen() {
			a.folderDeleteTarget, a.folderDeleteOpen = folder, true
		}
	})

	if drag, ok := ui.Drop[noteDrag](btnFolder); ok {
		if n := a.lib.Get(drag.ID); n != nil {
			a.fail(a.lib.Move(n, folder, ""))
		}
	}
	if btnFolder.Clicked() {
		a.openHomeFolder(folder)
	}

	// Notes belonging directly to this folder (nested with indentation)
	if !isCollapsed {
		for _, n := range a.lib.Query("All notes", "", folder, "Manual") {
			if n.Parent != "" && a.lib.Get(n.Parent) != nil && !a.lib.Get(n.Parent).Deleted {
				continue
			}
			a.treeNote(c, n, depth+1, seen)
		}
	}
}

func (a *app) treeNote(c *ui.Context, n *library.Note, depth int, seen map[string]bool) {
	if seen[n.ID] || depth > 20 {
		return
	}
	seen[n.ID] = true

	// Check if this note has children
	hasChildren := false
	for _, child := range a.lib.Notes {
		if !child.Deleted && child.Parent == n.ID {
			hasChildren = true
			break
		}
	}
	isCollapsed := a.collapsedNotes[n.ID]

	leftPad := float32(4 + depth*16)
	b := ghostButton(c.Key("tree-"+n.ID), "").Label(a.tr("Open ")+a.displayTitle(n.Title)).Tooltip(a.displayTitle(n.Title)).FillWidth().Height(30).Shrink(0).Scale(1, 1).Padding(4, 6, 4, leftPad).Radius(6).Drag(noteDrag{n.ID})
	isActive := a.current == n
	showControls := b.Hovered() || b.FocusWithin() || isActive
	if isActive {
		b.Background(c.Theme().Accent.Alpha(0.12))
	} else if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		// Keep parent and child actions aligned regardless of title or indentation.
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			chevronIcon := iconChevronDown()
			if isCollapsed {
				chevronIcon = iconChevronRight()
			}
			btnChevron := ghostButton(c.Key("chev-n-"+n.ID), "").Width(15).Shrink(0).Padding(1, 2).Radius(3)
			if !hasChildren || (!showControls && !isCollapsed) {
				btnChevron.Invisible()
			}
			btnChevron.Children(func() {
				ui.Icon(c, chevronIcon).Width(11).Height(11).TextColor(c.Theme().TextMuted)
			})
			if btnChevron.Clicked() {
				a.collapsedNotes[n.ID] = !isCollapsed
			}

			ui.Icon(c, iconFileText()).Width(14).Height(14).Shrink(0).TextColor(c.Theme().TextMuted)
			txt := ui.Text(c, a.displayTitle(n.Title)).FontSize(sidebarFontSize).Grow(1).MinWidth(0).SingleLine()
			if isActive {
				txt.Bold().TextColor(c.Theme().Accent)
			}
			if n.Pinned {
				ui.Icon(c, iconPin()).Width(11).Height(11).Shrink(0).TextColor(c.Theme().TextMuted)
			}
			if n.Starred {
				ui.Icon(c, iconStar()).Width(11).Height(11).Shrink(0).TextColor(ui.Hex("#ff9500"))
			}

			actions := ui.Row(c).Gap(5).Shrink(0).AlignItems(ui.Center)
			if !showControls {
				actions.Invisible()
			}
			actions.Children(func() {
				btnAddSub := ghostButton(c.Key("add-sub-"+n.ID), "").Label(a.tr("New sub-note")).Tooltip(a.tr("New sub-note")).Padding(2, 3).Radius(4)
				btnAddSub.Children(func() {
					ui.Icon(c, iconPlus()).Width(11).Height(11).TextColor(c.Theme().TextMuted)
				})
				if btnAddSub.Clicked() {
					a.createChildNote(n)
				}

				btnMore := ghostButton(c.Key("more-n-"+n.ID), "").Label(a.tr("Actions ")+a.displayTitle(n.Title)).Tooltip(a.tr("Document actions")).Padding(2, 3).Radius(4)
				btnMore.Children(func() {
					ui.Icon(c, iconMore()).Width(12).Height(12).TextColor(c.Theme().TextMuted)
				})
				btnMore.PopoverMenuButton(func(m *ui.Menu) {
					a.noteMenu(m, n)
				})
			})
		})
	})

	if drag, ok := ui.Drop[noteDrag](b); ok {
		if moving := a.lib.Get(drag.ID); moving != nil {
			a.fail(a.lib.Move(moving, n.Folder, n.ID))
		}
	}
	if b.Clicked() {
		a.openNote(n)
	}
	b.PopoverMenu(func(m *ui.Menu) { a.noteMenu(m, n) })

	// Render children if not collapsed
	if !isCollapsed {
		for _, child := range a.lib.Notes {
			if !child.Deleted && child.Parent == n.ID {
				a.treeNote(c, child, depth+1, seen)
			}
		}
	}
}

func (a *app) homeView(c *ui.Context) {
	t := c.Theme()
	folders, notes := a.homeContents()
	bar := c.TitleBar()
	headerHeight := float32(52)
	if bar.Height > 0 {
		headerHeight = max(headerHeight, bar.Height)
	}

	leftPad := float32(24)
	if a.focus || a.sidebarHidden {
		leftPad = 84
		if bar.Left > 0 {
			leftPad = max(leftPad, bar.Left+16)
		}
	}

	header := ui.Row(c).Height(headerHeight).Shrink(0).Padding(0, 24, 0, leftPad).AlignItems(ui.Center).Gap(16).BorderWidth(0, 0, 1).BorderColor(t.Border)
	if bar.Height > 0 {
		header.DragWindow()
	}
	header.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.focus || a.sidebarHidden {
				btnSidebar := ghostButton(c, "").Label(a.tr("Toggle sidebar")).Tooltip(a.tr("Toggle sidebar")).Padding(4, 6).Radius(5)
				btnSidebar.Children(func() {
					ui.Icon(c, iconSidebar()).Width(15).Height(15).TextColor(t.TextMuted)
				})
				if btnSidebar.Clicked() {
					a.focus, a.sidebarHidden = false, false
				}
			}
			heading := "Home"
			if a.section == "Trash" {
				heading = "Mory Trash"
			}
			if a.folder != "" {
				if ghostButton(c, "").Label(a.tr("Parent folder")).Padding(5).Children(func() {
					ui.Icon(c, iconChevronLeft()).Size(16, 16)
				}).Clicked() {
					a.openHomeFolder(parentHomeFolder(a.folder, a.lib.Folders()))
				}
				heading = library.FolderName(a.folder)
			}
			ui.Text(c, a.tr(heading)).FontSize(17).Bold().LetterSpacing(-0.2).TextColor(t.Text).SingleLine().MaxWidth(220)
		})

		ui.Row(c).Grow(1).Justify(ui.Center).Children(func() {
			ui.Row(c).Width(340).Height(32).Padding(0, 10).Radius(8).Background(t.Surface).Border(1, t.Border.Alpha(0.6)).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconSearch()).Width(14).Height(14).TextColor(t.TextMuted)
				search := ui.TextInput(c, &a.query).Label(a.tr("Search notes")).Placeholder(a.tr("Search documents…")).Grow(1).Background(ui.Transparent).Border(0, ui.Transparent)
				if a.searchFocus {
					search.Focus()
					a.searchFocus = false
				}
				if search.Changed() {
					if a.save() {
						a.current = nil
					}
				}
				if a.lib.Settings.ShowShortcuts {
					ui.Text(c, a.shortcutHint("Search notes")).FontSize(11).TextColor(t.TextMuted.Alpha(0.7))
				}
			})
		})

		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			btnImport := ghostButton(c, "").Tooltip(a.tr("Import")).Padding(5, 8).Radius(6)
			btnImport.Children(func() {
				ui.Icon(c, iconDownload()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btnImport.Clicked() {
				a.chooseImport()
			}

			btnFolder := ghostButton(c, "").Tooltip(a.tr("New folder")).Padding(5, 8).Radius(6)
			btnFolder.Children(func() {
				ui.Icon(c, iconFolder()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btnFolder.Clicked() {
				a.folderFrom = ""
				a.folderName = ""
				a.folderOpen = true
			}

			if a.section != "Trash" {
				btn := ghostButton(c, "").Label(a.tr("Create note")).Padding(5, 10).Radius(6).Background(t.Accent)
				btn.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconPlus()).Width(14).Height(14).TextColor(t.AccentText)
					})
				})
				if btn.Clicked() {
					a.createNote("", "")
				}
			}
		})
	})

	ui.Column(c).Grow(1).Padding(24, 32, 20).Gap(18).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Row(c).Padding(3).Radius(8).Background(t.Surface).Gap(2).Children(func() {
				for _, tab := range []struct{ section, label string }{
					{"All notes", "My documents"}, {"Favorites", "Favorites"}, {"Trash", "Trash"},
				} {
					button := ghostButton(c, a.tr(tab.label)).Label(a.tr(tab.section)).Padding(5, 12).FontSize(13).Radius(6)
					if a.section == tab.section {
						button.Background(t.Background).TextColor(t.Text).Bold().Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
					} else {
						button.TextColor(t.TextMuted)
					}
					if button.Clicked() {
						a.home(tab.section)
					}
				}
			})

			if a.folder != "" {
				ui.Row(c).Padding(4, 10).Radius(6).Background(t.Accent.Alpha(0.1)).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconFolder()).Width(12).Height(12).TextColor(t.Accent)
					ui.Text(c, library.FolderName(a.folder)).FontSize(12).TextColor(t.Accent).Bold().SingleLine().MaxWidth(150).Tooltip(a.folder)
					if ghostButton(c, "×").Padding(0, 4).FontSize(11).Clicked() {
						a.openHomeFolder("")
					}
				})
			}

			ui.Box(c).Grow(1)

			manageLabel := "Select notes"
			if a.selecting {
				manageLabel = "Done selecting"
			}
			manageBtn := ghostButton(c, "").Label(a.tr(manageLabel)).Padding(5, 10).Radius(6)
			if a.selecting {
				manageBtn.Background(t.Accent.Alpha(0.12))
			} else if manageBtn.Hovered() {
				manageBtn.Background(t.SurfaceHover)
			}
			manageBtn.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconCheckSquare()).Width(13).Height(13).TextColor(t.TextMuted)
					txt := ui.Text(c, a.tr("Manage")).FontSize(12)
					if a.selecting {
						txt.Bold().TextColor(t.Accent)
					}
				})
			})
			if manageBtn.Clicked() {
				a.selecting = !a.selecting
				if !a.selecting {
					a.endSelection()
				}
			}

			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Icon(c, iconSliders()).Width(13).Height(13).TextColor(t.TextMuted)
				a.selectText(c, &a.order, []string{"Modified", "Created", "Title", "Manual"}).Width(126).Label(a.tr("Sort notes"))
			})

			ui.Row(c).Padding(2).Radius(7).Background(t.Surface).Gap(2).Children(func() {
				gridBtn := ghostButton(c, "").Label(a.tr("Grid view")).Padding(4, 7).Radius(5)
				if !a.lib.Settings.List {
					gridBtn.Background(t.Background).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.08))
				}
				gridBtn.Children(func() {
					col := t.TextMuted
					if !a.lib.Settings.List {
						col = t.Text
					}
					ui.Icon(c, iconGrid()).Width(13).Height(13).TextColor(col)
				})
				if gridBtn.Clicked() {
					a.lib.Settings.List = false
					a.savePreferences()
				}

				listBtn := ghostButton(c, "").Label(a.tr("List view")).Padding(4, 7).Radius(5)
				if a.lib.Settings.List {
					listBtn.Background(t.Background).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.08))
				}
				listBtn.Children(func() {
					col := t.TextMuted
					if a.lib.Settings.List {
						col = t.Text
					}
					ui.Icon(c, iconList()).Width(13).Height(13).TextColor(col)
				})
				if listBtn.Clicked() {
					a.lib.Settings.List = true
					a.savePreferences()
				}
			})
		})

		if a.section == "Trash" {
			ui.Text(c, a.tr("Deleted documents and their child notes are kept for 30 days, then permanently deleted. Mory Trash is separate from the system Trash.")).FontSize(12).TextColor(t.TextMuted).FillWidth()
		}
		a.batchBar(c, notes)

		ui.Scroll(c.Key("home-"+a.section+"-"+a.folder)).Label(a.tr("Library contents")).Grow(1).MinHeight(0).Gap(14).Padding(4, 8, 12, 4).Children(func() {
			if len(notes) == 0 && len(folders) == 0 {
				ui.Column(c).Padding(80, 20).Gap(14).AlignItems(ui.Center).Children(func() {
					if a.section == "Trash" {
						ui.Icon(c, iconTrash()).Size(32, 32).TextColor(t.TextMuted)
						if a.query != "" {
							ui.Text(c, a.tr("No matching documents in Trash.")).FontSize(20).TextColor(t.TextMuted)
						} else {
							ui.Text(c, a.tr("Trash is empty")).FontSize(20).Bold().TextColor(t.TextMuted)
						}
						return
					}
					ui.Text(c, a.tr("A little space for something new.")).FontSize(20).Bold().LetterSpacing(-0.3)
					ui.Text(c, a.tr("Create a note, import a document, or try another search.")).TextColor(t.TextMuted).FontSize(13)
					if ghostButton(c, a.tr("Create a blank note")).Padding(8, 16).Radius(6).Background(t.Surface).Clicked() {
						a.createNote("", "")
					}
				})
				return
			}
			if a.lib.Settings.List {
				for _, folder := range folders {
					a.folderCard(c, folder, true, 78)
				}
				for _, n := range notes {
					a.noteCard(c, n, true)
				}
			} else {
				width, _ := c.Size()
				if !a.focus && !a.sidebarHidden {
					width -= a.visibleSidebarWidth(width)
				}
				columns, height := homeGridGeometry(width - 76)
				ui.Grid(c).Columns(columns).Gap(24).Children(func() {
					for _, folder := range folders {
						a.folderCard(c, folder, false, height)
					}
					for _, n := range notes {
						a.noteCard(c, n, false)
					}
				})
			}
		})

		ui.Row(c).AlignItems(ui.Center).Children(func() {
			if len(folders) > 0 {
				ui.Textf(c, a.tr("%d folders · %d documents"), len(folders), len(notes)).FontSize(12).TextColor(t.TextMuted).Grow(1)
			} else {
				ui.Textf(c, a.tr("%d notes · On this Mac"), len(notes)).FontSize(12).TextColor(t.TextMuted).Grow(1)
			}
			if a.lib.Settings.ShowShortcuts {
				ui.Text(c, a.shortcutHints("New note", "Import", "Search notes")).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

func (a *app) noteCard(c *ui.Context, n *library.Note, list bool) {
	if !list && !n.Deleted {
		width, _ := c.Size()
		if !a.focus && !a.sidebarHidden {
			width -= a.visibleSidebarWidth(width)
		}
		_, height := homeGridGeometry(width - 76)
		a.paperNoteCard(c, n, height)
		return
	}
	t := c.Theme()
	dark := t.Dark
	height := float32(230)
	if list {
		height = 78
	}
	cardBg := t.Surface
	if !dark {
		cardBg = ui.Hex("#f8f8fa")
	}
	cardLabel, cardIcon := a.tr("Note ")+a.displayTitle(n.Title), iconFileText()
	if n.FolderTrash {
		cardLabel, cardIcon = a.tr("Trashed folder ")+n.Title, iconFolder()
	}
	card := ui.Column(c.Key("card-"+n.ID)).Height(height).MinWidth(0).Radius(12).Border(1, t.Border).Background(cardBg).Label(cardLabel).Focusable().Cursor(ui.CursorPointer)
	if !n.Deleted {
		card.Drag(noteDrag{n.ID})
	} else {
		// Keep the recovery action button accessible inside the clickable card.
		card.Role(ui.RoleGroup)
	}
	if card.Hovered() {
		card.Border(1, t.Border).Shadow(0, 8, 20, 0, ui.RGBA(0, 0, 0, 0.08)).Translate(0, -2)
	} else {
		card.Shadow(0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.03))
	}
	if a.selected[n.ID] {
		card.Border(2, t.Accent)
	}
	if drag, ok := ui.Drop[noteDrag](card); ok && !n.Deleted {
		a.reorderNote(drag.ID, n.ID)
	}

	card.Children(func() {
		if list {
			ui.Row(c).Fill().Padding(12, 16).AlignItems(ui.Center).Gap(12).Children(func() {
				if a.selecting {
					selected := a.selected[n.ID]
					if ui.Checkbox(c, &selected, "").Label(a.tr("Select ") + a.displayTitle(n.Title)).Changed() {
						a.selected[n.ID] = selected
					}
				}
				ui.Icon(c, cardIcon).Width(15).Height(15).TextColor(t.Accent)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.displayTitle(n.Title)).FontSize(14).Bold().LetterSpacing(-0.2).Grow(1).MinWidth(0).SingleLine()
						if n.Pinned {
							ui.Icon(c, iconPin()).Width(12).Height(12).TextColor(t.TextMuted)
						}
						if n.Starred {
							ui.Icon(c, iconStar()).Width(12).Height(12).TextColor(ui.Hex("#ff9500"))
						}
					})
					ui.Text(c, a.noteSummary(n)).FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
				btnMore := ghostButton(c, "").Label(a.tr("Actions ")+a.displayTitle(n.Title)).Padding(4, 6).Radius(5)
				btnMore.Children(func() {
					ui.Icon(c, iconMore()).Width(14).Height(14).TextColor(t.TextMuted)
				})
				if btnMore.Clicked() {
					a.openNoteActions(n)
				}
			})
			return
		}

		sheetBg := ui.Hex("#ffffff")
		if dark {
			sheetBg = ui.Hex("#18181a")
		}
		ui.Column(c).Grow(1).Padding(8, 8, 4).Radius(11, 11, 0, 0).Children(func() {
			ui.Column(c).Fill().Padding(12, 14).Radius(8).Background(sheetBg).Border(1, t.Border.Alpha(0.6)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.04)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if a.selecting {
						selected := a.selected[n.ID]
						if ui.Checkbox(c, &selected, "").Label(a.tr("Select ") + a.displayTitle(n.Title)).Changed() {
							a.selected[n.ID] = selected
						}
					}
					ui.Icon(c, cardIcon).Width(13).Height(13).TextColor(t.Accent)
					ui.Text(c, a.displayTitle(n.Title)).FontSize(12).Bold().LetterSpacing(-0.2).Grow(1).MinWidth(0).SingleLine()
					if n.Pinned {
						ui.Icon(c, iconPin()).Width(11).Height(11).TextColor(t.TextMuted)
					}
					if n.Starred {
						ui.Icon(c, iconStar()).Width(11).Height(11).TextColor(ui.Hex("#ff9500"))
					}
					btnActions := ghostButton(c, "").Label(a.tr("Actions ")+a.displayTitle(n.Title)).Padding(2, 4).Radius(4)
					btnActions.Children(func() {
						ui.Icon(c, iconMore()).Width(13).Height(13).TextColor(t.TextMuted)
					})
					if btnActions.Clicked() {
						a.openNoteActions(n)
					}
				})
				preview := n.Source
				if n.FolderTrash {
					preview = a.trf("Folder: %s", n.Folder)
				}
				if n.Format == "xml" {
					_, preview, _ = document.FromXML(preview)
				}
				preview = strings.NewReplacer("#", "", "**", "", "\n", " ").Replace(preview)
				rs := []rune(preview)
				if len(rs) > 130 {
					preview = string(rs[:130]) + "…"
				}
				ui.Text(c, preview).FontSize(10).TextColor(t.TextMuted.Alpha(0.85)).LineHeight(1.35).Grow(1).Clip().Margin(4, 0, 0)
			})
		})

		// Limit title layout itself so wrapped glyphs cannot overlap the metadata.
		ui.Column(c).Padding(8, 14, 12).Gap(4).Shrink(0).Children(func() {
			ui.Text(c, a.displayTitle(n.Title)).FontSize(14).Bold().LetterSpacing(-0.2).SingleLine()
			ui.Text(c, a.noteSummary(n)).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
	})

	if card.Clicked() {
		if a.selecting {
			a.selected[n.ID] = !a.selected[n.ID]
		} else if n.Deleted {
			a.openNoteActions(n)
		} else {
			a.openNote(n)
		}
	}
	card.PopoverMenu(func(m *ui.Menu) { a.noteMenu(m, n) })
}

func formatLabel(n *library.Note) string {
	if n.Format == "xml" {
		return "DocxXML"
	}
	return "Markdown"
}

func (a *app) noteMenu(m *ui.Menu, n *library.Note) {
	n = a.lib.Get(n.ID)
	if n == nil {
		return
	}
	if n.Deleted {
		if m.Item(a.tr("Restore")).Chosen() {
			a.restoreNote(n)
		}
		if m.Item(a.tr("Delete permanently…")).Chosen() {
			a.openNoteActions(n)
		}
		return
	}
	if m.Item(a.tr("Open")).Chosen() {
		a.openNote(n)
	}
	if m.Item(a.tr("New sub-note")).Chosen() {
		a.createChildNote(n)
	}
	if m.Item(a.tr("Open in new window")).Chosen() {
		a.openWindow(n)
	}
	if m.Item(a.tr("Copy absolute path")).Chosen() {
		a.copyDocumentPath(n)
	}
	if m.Item(a.tr("Show in Finder")).Chosen() {
		a.showDocumentInFinder(n)
	}
	if m.Item(a.tr("Rename…")).Chosen() {
		a.openNoteActions(n)
	}
	if m.Item(a.tr("Move…")).Chosen() {
		a.target = n
		a.moveFolder = n.Folder
		a.moveParent = n.Parent
		a.moveOpen = true
	}
	if m.Item(a.tr("Duplicate")).Chosen() {
		a.duplicate(n)
	}
	if m.Item(a.tr("Favorite")).Checked(n.Starred).Chosen() {
		a.mutate(n, func() { n.Starred = !n.Starred })
	}
	if m.Item(a.tr("Pin to top")).Checked(n.Pinned).Chosen() {
		a.mutate(n, func() { n.Pinned = !n.Pinned })
	}
	m.Separator()
	if m.Item(a.tr(deleteLabel(n))).Chosen() {
		a.trash(n)
	}
}

func (a *app) editorView(c *ui.Context) {
	t := c.Theme()
	n := a.current
	bar := c.TitleBar()
	headerHeight := float32(52)
	if bar.Height > 0 {
		headerHeight = max(headerHeight, bar.Height)
	}

	leftPad := float32(20)
	if a.focus || a.sidebarHidden {
		leftPad = 84
		if bar.Left > 0 {
			leftPad = max(leftPad, bar.Left+16)
		}
	}

	header := ui.Row(c).FillWidth().Height(headerHeight).Shrink(0).Padding(0, 20, 0, leftPad).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1).BorderColor(t.Border).Label(a.tr("Document header"))
	if bar.Height > 0 {
		header.DragWindow()
	}
	header.Children(func() {
		if a.focus || a.sidebarHidden {
			btnSidebar := ghostButton(c, "").Label(a.tr("Toggle sidebar")).Tooltip(a.tr("Toggle sidebar")).Padding(4, 6).Radius(5).Shrink(0)
			btnSidebar.Children(func() {
				ui.Icon(c, iconSidebar()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btnSidebar.Clicked() {
				a.focus, a.sidebarHidden = false, false
			}
		}

		btnBack := ghostButton(c, "").Label(a.tr("Back to library")).Padding(5, 8).Radius(6).Shrink(0)
		btnBack.Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconChevronLeft()).Width(16).Height(16).TextColor(t.Text)
			})
		})
		if btnBack.Clicked() {
			a.home("All notes")
		}

		location := a.documentLocation(n)
		// The path takes only the remaining room. The action group keeps its
		// intrinsic width against the trailing edge, including in full screen.
		ui.Text(c, location).Label(a.tr("Document location")).Value(location).Tooltip(location).Grow(1).MinWidth(0).SingleLine().TruncateMiddle().FontSize(14).TextColor(t.TextMuted)

		ui.Row(c.Key("header-actions")).Shrink(0).Gap(10).AlignItems(ui.Center).Label(a.tr("Document header actions")).Children(func() {
			ui.Row(c).Padding(2).Radius(7).Background(t.Surface).Gap(2).Children(func() {
				for _, mode := range []string{"Write", "Source", "Split", "Read"} {
					b := ghostButton(c, a.tr(mode)).Padding(4, 9).FontSize(12).Radius(5)
					if a.mode == mode {
						b.Background(t.Background).TextColor(t.Text).Bold().Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
					} else {
						b.TextColor(t.TextMuted)
					}
					if b.Clicked() {
						a.changeMode(mode)
					}
				}
			})

			btnStar := ghostButton(c, "").Label(a.tr("Toggle favorite")).Radius(6).Padding(5, 7)
			btnStar.Children(func() {
				starCol := t.TextMuted
				if n.Starred {
					starCol = ui.Hex("#ff9500")
				}
				ui.Icon(c, iconStar()).Width(15).Height(15).TextColor(starCol)
			})
			if btnStar.Clicked() {
				a.mutate(n, func() { n.Starred = !n.Starred })
			}

			btnOutline := ghostButton(c, "").Label(a.tr("Toggle outline")).Radius(6).Padding(5, 7)
			if a.outline {
				btnOutline.Background(t.Accent.Alpha(0.12))
			}
			btnOutline.Children(func() {
				outlineCol := t.TextMuted
				if a.outline {
					outlineCol = t.Accent
				}
				ui.Icon(c, iconOutline()).Width(15).Height(15).TextColor(outlineCol)
			})
			if btnOutline.Clicked() {
				a.outline = !a.outline
			}

			btnExport := ghostButton(c, "").Label(a.tr("Export note")).Radius(6).Padding(5, 7)
			btnExport.Children(func() {
				ui.Icon(c, iconShare()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btnExport.Clicked() {
				a.exportMenuOpen()
			}

			btnActions := ghostButton(c, "").Label(a.tr("Document actions")).Radius(6).Padding(5, 7)
			btnActions.Children(func() {
				ui.Icon(c, iconMore()).Width(15).Height(15).TextColor(t.TextMuted)
			})
			if btnActions.Clicked() {
				a.openNoteActions(n)
			}
		})
	})

	if a.current == nil {
		return
	}
	if a.mode == "Write" && a.doc != nil {
		if n, _ := a.tableSelectedCells(); n != nil {
			a.tableSelectionToolbar(c)
		} else if a.showToolbar || a.tableTextSelected() {
			a.toolbar(c)
		}
	}
	if a.findOpen && a.mode == "Write" {
		a.findBar(c)
	}
	// Dock changes take effect on the next frame, so a click cannot build the
	// same outline list twice (first on the left, then again on the right).
	outlineSide := a.outlineSide()
	// Find-bar visibility must not replace the editor's identity or keyboard focus.
	a.updatePageHeaderOffset(c)
	content := ui.Row(c.Key("document-content")).Grow(1).MinHeight(0).Clip().AlignItems(ui.Stretch).Justify(a.pageAlignment())
	content.Draw(func(_ *ui.Painter, r ui.Rect) { a.pageViewport = r })
	content.Children(func() {
		// Process the title's native input before the body consumes its focus
		// handoff. ZIndex keeps the floating header painted above the editor.
		a.pageHeaderOverlay(c)
		// Move the outline with the page so wide windows keep navigation nearby.
		group := ui.Row(c).Grow(1).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch)
		if width := a.documentPageWidth(); width > 0 && a.mode != "Split" {
			if a.outline && !a.focus {
				width += a.outlineWidth()
			}
			group.MaxWidth(width)
		}
		group.Children(func() {
			if a.outline && !a.focus && a.mode != "Split" && outlineSide == "Left" {
				a.outlineView(c)
			}
			// Scope the page theme through painting as well as widget creation,
			// so native text editors resolve the same scrollbar style they use.
			column := ui.Themed(c, a.pageTheme(c.Theme())).Grow(1).MinWidth(0).Padding(0, 40, 16)
			if width := a.documentPageWidth(); width > 0 && a.mode != "Split" {
				column.MaxWidth(width)
			}
			column.Children(func() {
				if a.mode == "Source" || a.mode == "Split" {
					ui.Box(c).Height(max(0, a.pageHeaderSpace()-a.pageHeaderOffset)).Shrink(0)
				}
				switch a.mode {
				case "Write":
					if a.blockEditor != nil {
						a.blockView(c, false)
						break
					}
					a.richDocumentEditor(c)
				case "Source":
					a.sourceEditor(c).Grow(1).FillWidth().MinHeight(0)
				case "Split":
					// Both panes must use the remaining height below the document header.
					// A centered row leaves the source editor at zero height and lets the preview overflow.
					ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(22).Children(func() {
						a.sourceEditor(c).Grow(1).MinWidth(0).MinHeight(0)
						ui.Box(c).Width(1).Shrink(0).Background(t.Border)
						ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Margin(0, -documentScrollGutter, 0, 0).Padding(0, documentScrollGutter, 0, 0).Clip().Children(func() { a.splitPreview(c) })
					})
				case "Read":
					if a.blockEditor != nil {
						a.blockView(c, true)
					} else {
						a.preview.Theme = &markdown.Theme{CodeFont: a.writingFont("pre").Family, ListIndent: a.docTheme.ListIndent(a.writingFont(".page")) / c.Theme().FontSize}
						documentScroll(c).TrackScroll(&a.pageScroll).Padding(a.pageHeaderSpace(), documentScrollGutter, 0, 0).Children(func() { markdown.View(c, a.markdownSource(), &a.preview).FillWidth() })
					}
				}
			})
			if a.outline && !a.focus && a.mode != "Split" && outlineSide == "Right" {
				a.outlineView(c)
			}
		})
	})
	a.capture()
	ui.Row(c).Height(30).Shrink(0).Padding(4, 24).Gap(16).BorderWidth(1, 0, 0).BorderColor(t.Border).AlignItems(ui.Center).Children(func() {
		status := a.status
		if a.structured() && a.blockEditor.selectAllID != "" {
			status = selectAllHint
		}
		ui.Text(c, a.statusText(status)).FontSize(11).TextColor(t.TextMuted).Grow(1)
		if a.statsSource != n.Source {
			text := n.Source
			if a.structured() {
				text = a.blockEditor.doc.Root.Plain()
			}
			a.words, a.characters = document.Counts(text)
			a.statsSource = n.Source
		}
		ui.Textf(c, a.tr("%d words  ·  %d characters"), a.words, a.characters).FontSize(11).TextColor(t.TextMuted)
		if ghostButton(c, a.tr("Focus")).Label(a.tr("Toggle focus mode")).Padding(2, 6).FontSize(11).Radius(4).Clicked() {
			a.focus = !a.focus
		}
	})
}

func (a *app) toolbar(c *ui.Context) {
	t := c.Theme()
	doc := a.doc
	f := doc.Formatting()
	ui.Row(c).Padding(6, 28).Gap(4).Wrap().BorderWidth(0, 0, 1).BorderColor(t.Border).AlignItems(ui.Center).Background(t.Surface.Alpha(0.5)).Children(func() {
		style := "Body"
		if f.Paragraph.Heading > 0 {
			style = fmt.Sprintf("Heading %d", f.Paragraph.Heading)
		}
		if a.selectText(c, &style, []string{"Body", "Heading 1", "Heading 2", "Heading 3", "Heading 4", "Heading 5", "Heading 6", "Heading 7", "Heading 8", "Heading 9"}).Label(a.tr("Paragraph style")).KeepFocus().Width(125).Changed() {
			level := 0
			fmt.Sscanf(style, "Heading %d", &level)
			a.setHeading(level)
		}
		for _, b := range []struct {
			text, label string
			on          bool
			run         func()
		}{{"B", "Bold", f.Bold == richtext.FormatOn, doc.ToggleBold}, {"I", "Italic", f.Italic == richtext.FormatOn, doc.ToggleItalic}, {"U", "Underline", f.Underline == richtext.FormatOn, doc.ToggleUnderline}, {"S", "Strikethrough", f.Strikethrough == richtext.FormatOn, doc.ToggleStrikethrough}, {"‹›", "Inline code", f.Code == richtext.FormatOn, doc.ToggleCode}, {"•", "Bullet list", f.Paragraph.List == richtext.Bullets, func() { doc.ToggleList(richtext.Bullets) }}, {"1.", "Numbered list", f.Paragraph.List == richtext.Numbers, func() { doc.ToggleList(richtext.Numbers) }}, {"☑", "Task list", f.Paragraph.List == richtext.Tasks, func() { doc.ToggleList(richtext.Tasks) }}, {"❝", "Quote", f.Paragraph.Quote, doc.ToggleQuote}, {"{}", "Code block", a.codeBlockActive(), a.toggleCodeBlock}} {
			button := ghostButton(c, b.text).Label(a.tr(b.label)).Tooltip(a.tr(b.label)).KeepFocus().Padding(4, 8).Radius(5)
			if b.on {
				button.Background(t.Accent.Alpha(0.15)).TextColor(t.Accent).Bold()
			} else if button.Hovered() {
				button.Background(t.SurfaceHover)
			}
			if button.Clicked() {
				b.run()
			}
		}
		if ghostButton(c, a.tr("Link")).KeepFocus().Clicked() {
			a.linkURL = doc.Formatting().Link
			a.linkOpen = true
		}
		if ghostButton(c, a.tr("+ Insert")).Label(a.tr("Insert block")).KeepFocus().Clicked() {
			a.insertOpen = true
			a.insertQuery = ""
		}
		ghostButton(c, a.tr("Color")).KeepFocus().PopoverMenuButton(func(m *ui.Menu) {
			for _, color := range []string{"Default", "gray", "red", "orange", "yellow", "green", "blue", "purple"} {
				if m.Item(a.tr(color)).Chosen() {
					value := blockColor(color, t.Text)
					if color == "Default" {
						value = ui.Color{}
					}
					doc.Format(func(attr *richtext.Attributes) { attr.Color = value })
					a.capture()
				}
			}
		})
		ghostButton(c, a.tr("Highlight")).KeepFocus().PopoverMenuButton(func(m *ui.Menu) {
			for _, color := range []string{"None", "light-gray", "light-red", "light-orange", "light-yellow", "light-green", "light-blue", "light-purple"} {
				if m.Item(a.tr(color)).Chosen() {
					value := blockColor(color, ui.Transparent)
					doc.Format(func(attr *richtext.Attributes) { attr.Background = value })
					a.capture()
				}
			}
		})
		ghostButton(c, a.tr("Align")).KeepFocus().PopoverMenuButton(func(m *ui.Menu) {
			for _, item := range []struct {
				name  string
				align ui.Align
			}{{"Left", ui.Start}, {"Center", ui.Center}, {"Right", ui.End}} {
				if m.Item(a.tr(item.name)).Chosen() {
					doc.SetAlign(item.align)
					a.capture()
				}
			}
		})
	})
}

func (a *app) outlineView(c *ui.Context) {
	t := c.Theme()
	// Start beside the document title, below the cover and its action row.
	top := float32(52)
	if a.current != nil && a.current.Cover != "" && a.loadAssetBitmap(a.current.Cover) != nil {
		top += documentCoverHeight + documentCoverBottomGap
	}
	top = max(16, top-a.pageHeaderOffset)
	ui.Column(c).Width(a.outlineWidth()).Shrink(0).MinHeight(0).Padding(top, 12, 16).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, a.tr("ON THIS PAGE")).FontSize(11).TextColor(t.TextMuted).Grow(1)
			for _, side := range []string{"Left", "Right"} {
				button := ghostButton(c, "").Label(a.tr("Outline on " + side)).Tooltip(a.tr("Outline on " + side)).Padding(3).Radius(4)
				if a.outlineSide() == side {
					button.Background(t.Accent.Alpha(0.15))
				}
				button.Children(func() { ui.Icon(c, outlinePositionIcon(side)).Size(16, 16).TextColor(t.TextMuted) })
				if button.Clicked() {
					a.setOutlineSide(side)
				}
			}
			// Collapse toward the docked edge while keeping the editor's caret active.
			hide := ghostButton(c, "").Label(a.tr("Hide outline")).Tooltip(a.tr("Hide outline")).KeepFocus().Padding(3).Radius(4)
			hide.Children(func() {
				icon := iconChevronLeft()
				if a.outlineSide() == "Right" {
					icon = iconChevronRight()
				}
				ui.Icon(c, icon).Size(16, 16).TextColor(t.TextMuted)
			})
			if hide.Clicked() {
				a.outline = false
				c.AnimationFrame()
			}
		})
		if a.structured() {
			s := a.blockEditor
			if a.structuredHeadingVersion != s.doc.Version {
				a.structuredHeadings = a.structuredHeadings[:0]
				s.doc.Root.Walk(func(n *blocks.Node) {
					if headingLevel(n) > 0 && strings.TrimSpace(n.Plain()) != "" {
						a.structuredHeadings = append(a.structuredHeadings, structuredHeading{id: n.ID, title: n.Plain(), level: int(n.Kind[1] - '0')})
					}
				})
				a.structuredHeadingVersion = s.doc.Version
			}
			a.outlineList.Key = func(i int) any { return a.structuredHeadings[i].id }
			ui.List(c, &a.outlineList, len(a.structuredHeadings), func(i int) {
				h := a.structuredHeadings[i]
				if a.outlineHeading(c.Key(h.id), h.title, h.level).Clicked() {
					a.focusBlock(h.id, 0)
				}
			}).Grow(1).FillWidth().Gap(4)
			return
		}
		source := a.markdownSource()
		draftLine := a.outlineDraftLine()
		if a.headingSource != source || a.headingDraftLine != draftLine {
			a.headingSource = source
			a.headingDraftLine = draftLine
			// Legacy edits can contain empty headings. Keep their source intact,
			// but do not let invisible navigation entries displace named sections.
			a.headings = a.headings[:0]
			for _, h := range document.HeadingsWithDraftList(source, draftLine) {
				if strings.TrimSpace(h.Text) != "" {
					a.headings = append(a.headings, h)
				}
			}
		}
		a.outlineList.Key = func(i int) any { return a.headings[i].Offset }
		ui.List(c, &a.outlineList, len(a.headings), func(i int) {
			h := a.headings[i]
			if a.outlineHeading(c.Key(h.Offset), h.Text, h.Level).Clicked() {
				if a.mode == "Write" {
					for pos, p := range a.doc.Text().Paragraphs() {
						if p.Style.Heading == h.Level && strings.TrimSpace(pText(p)) == h.Text {
							a.doc.SetSelection(pos, pos)
							break
						}
					}
				} else if a.mode == "Source" {
					a.code.Select(h.Offset, h.Offset)
				} else {
					a.preview.Anchor = markdown.Slug(h.Text)
					a.preview.AnchorVersion++
				}
			}
		}).Grow(1).FillWidth().Gap(4)
	})
}

func (a *app) outlineWidth() float32 {
	return max(240, a.outlineFontSize()*16)
}

func (a *app) outlineHeading(c *ui.Context, title string, level int) ui.Element {
	// Wrap long titles instead of hiding the section name behind an ellipsis.
	button := ghostButton(c, "").Label(a.tr("Heading ")+title).Tooltip(title).
		Padding(7, 8, 7, 8+float32(level-1)*12).
		Justify(ui.Start).TextAlign(ui.Start).FillWidth()
	button.Children(func() {
		ui.Text(c, title).FontSize(a.outlineFontSize()).LineHeight(1.4).FillWidth().MinWidth(0)
	})
	return button
}

func pText(p richtext.Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func (a *app) findBar(c *ui.Context) {
	ui.Row(c).Padding(8, 28).Gap(8).Children(func() {
		find := formSubmitted(ui.TextInput(c, &a.findText).Label(a.tr("Find text")).Placeholder(a.tr("Find…")).Width(180))
		replace := formSubmitted(ui.TextInput(c, &a.replaceText).Label(a.tr("Replace text")).Placeholder(a.tr("Replace with…")).Width(180))
		if ui.Button(c, a.tr("Next")).Clicked() || find {
			a.findNext()
		}
		if ui.Button(c, a.tr("Replace")).Clicked() || replace {
			anchor, caret := a.doc.Selection()
			start, end := min(anchor, caret), max(anchor, caret)
			r := []rune(a.doc.Text().String())
			if start < end && string(r[start:end]) == a.findText {
				a.doc.InsertText(a.replaceText)
				a.capture()
			}
			a.findNext()
		}
		if ghostButton(c, "×").Label(a.tr("Close find")).Clicked() {
			a.findOpen = false
			if a.structured() {
				session := a.blockEditor
				if session.doc.Find(session.active) != nil {
					_, caret := a.doc.Selection()
					a.focusBlock(session.active, caret)
				} else {
					a.focusAfterBlockRemoval(0)
				}
			} else {
				a.richEditor.Focus(c)
			}
		}
		if ui.Button(c, a.tr("Replace all")).Clicked() {
			a.replaceAll()
		}
	})
}

func (a *app) findNext() {
	if a.findText == "" {
		return
	}
	if a.structured() {
		a.findStructured()
		return
	}
	text := a.doc.Text().String()
	_, caret := a.doc.Selection()
	r := []rune(text)
	start := min(caret, len(r))
	part := string(r[start:])
	offset := strings.Index(part, a.findText)
	if offset < 0 {
		start = 0
		part = text
		offset = strings.Index(text, a.findText)
	}
	if offset >= 0 {
		pos := start + len([]rune(part[:offset]))
		a.doc.SetSelection(pos, pos+len([]rune(a.findText)))
	} else {
		a.status = "No matches"
	}
}

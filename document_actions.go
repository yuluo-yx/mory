package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/library"
)

// Keep the native menu's keyboard navigation, dismissal and focus restoration.
func (a *app) documentActionsMenu(c *ui.Context, button ui.Element, note *library.Note) {
	t := c.Theme()
	button.PopoverMenuButton(func(m *ui.Menu) {
		n := a.lib.Get(note.ID)
		if n == nil || n.Deleted {
			return
		}
		m.MaxWidth(280)
		if documentMenuItem(m, a.tr("Document details"), iconSliders()).Chosen() {
			a.openNoteActions(n)
		}
		if documentMenuToggle(m, a.tr("Read mode"), iconFileText(), a.mode == "Read") {
			if a.mode == "Read" {
				a.changeMode("Write")
			} else {
				a.changeMode("Read")
			}
		}
		if documentMenuToggle(m, a.tr("Focus mode"), iconGrid(), a.focus) {
			a.focus = !a.focus
		}
		if documentMenuToggle(m, a.tr("Show outline"), iconOutline(), a.outline) {
			a.outline = !a.outline
		}
		if documentMenuToggle(m, a.tr("Show formatting toolbar"), iconSliders(), a.formattingToolbarVisible()) {
			a.setFormattingToolbarVisible(!a.formattingToolbarVisible())
		}
		m.Separator()
		if documentMenuItem(m, a.tr("Find"), iconSearch()).Chosen() {
			a.openFind()
		}
		if documentMenuItem(m, a.tr("Move…"), iconFolder()).Chosen() {
			a.target, a.moveFolder, a.moveParent = n, n.Folder, n.Parent
			a.moveOpen = true
		}
		if documentMenuToggle(m, a.tr("Favorite"), iconStar(), n.Starred) {
			a.mutate(n, func() { n.Starred = !n.Starred })
		}
		if documentMenuToggle(m, a.tr("Pin to top"), iconPin(), n.Pinned) {
			a.mutate(n, func() { n.Pinned = !n.Pinned })
		}
		m.Separator()
		if documentMenuItem(m, a.tr("New sub-note"), iconPlus()).Chosen() {
			a.createChildNote(n)
		}
		if documentMenuItem(m, a.tr("Open in new window"), iconSidebar()).Chosen() {
			a.openWindow(n)
		}
		if documentMenuItem(m, a.tr("Duplicate"), iconFileText()).Chosen() {
			a.duplicate(n)
		}
		if documentMenuItem(m, a.tr("Export"), iconDownload()).Chosen() {
			a.exportMenuOpen()
		}
		if documentMenuItem(m, a.tr("Print"), iconFileText()).Chosen() {
			a.printDocument()
		}
		m.Separator()
		if documentMenuItem(m, a.tr("Choose cover…"), iconImage()).Chosen() {
			a.openCoverPicker(n.ID)
		}
		if documentMenuItem(m, a.tr("History…"), iconClock()).Chosen() {
			var err error
			a.revisions, err = a.lib.History(n.ID)
			if !a.fail(err) {
				a.historyOpen = true
			}
		}
		m.Separator()
		if documentMenuItem(m, a.tr(deleteLabel(n)), iconTrash()).Danger().Chosen() {
			a.trash(n)
		}
	}, ui.PopoverMenuButtonOptions{
		At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd,
		Panel: func(panel ui.Element) {
			panel.MinWidth(256).Padding(6).Radius(12).Background(t.Surface).
				Border(1, t.Border).NoShadow().Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.18))
		},
		Item: func(item ui.Element) { item.Padding(6, 8).Radius(6).FontSize(13) },
	})
}

// The row owns pointer and keyboard activation; the trailing switch is a visual
// indicator, avoiding two focus targets or a double toggle from one click.
func documentMenuToggle(m *ui.Menu, label string, icon *ui.SVG, enabled bool) bool {
	return m.Item(label).Checked(enabled).Content(func(content ui.MenuItemContent) {
		c := content.Context
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).IgnoreInput(true).Children(func() {
			ui.Icon(c, icon).Size(16, 16).TextColor(content.Text)
			ui.Text(c, label).Grow(1).MinWidth(0).TextColor(content.Text)
			ui.Switch(c, &enabled).Width(30).Height(18).AccessHidden(true)
		})
	}).Chosen()
}

func documentMenuItem(m *ui.Menu, label string, icon *ui.SVG) *ui.MenuItem {
	return m.Item(label).Content(func(content ui.MenuItemContent) {
		c := content.Context
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).IgnoreInput(true).Children(func() {
			ui.Icon(c, icon).Size(16, 16).TextColor(content.Text)
			ui.Text(c, label).Grow(1).MinWidth(0).TextColor(content.Text)
		})
	})
}

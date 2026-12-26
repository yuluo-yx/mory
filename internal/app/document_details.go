package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/document"
	"github.com/yuluo-yx/mory/internal/typography"
)

// File-level title attributes travel with DocxXML exports. Reading them does
// not normalize the original XML; only an explicit metadata edit rewrites it.
func (a *app) readMetadata() {
	n := a.current
	if n == nil || n.Format != "xml" {
		return
	}
	d, err := blocks.Parse(n.Source, "xml")
	if err != nil {
		return
	}
	for _, b := range d.Root.Children {
		if b.Kind == "title" {
			n.Title = b.Plain()
			n.Icon = b.Attr("icon")
			n.Cover = b.Attr("cover")
			x, _ := strconv.ParseFloat(b.Attr("cover-x"), 32)
			y, _ := strconv.ParseFloat(b.Attr("cover-y"), 32)
			n.CoverX, n.CoverY = float32(x), float32(y)
			return
		}
	}
}

func (a *app) syncMetadata() {
	n := a.current
	if n == nil {
		return
	}
	if n.Format == "xml" && a.blockEditor != nil {
		d := a.blockEditor.doc
		set := func(b *blocks.Node) {
			if b.Plain() != n.Title {
				b.Children = []*blocks.Node{blocks.Text(n.Title)}
			}
			b.Set("icon", n.Icon)
			b.Set("cover", n.Cover)
			b.Set("cover-x", fmt.Sprint(n.CoverX))
			b.Set("cover-y", fmt.Sprint(n.CoverY))
		}
		var title *blocks.Node
		for _, b := range d.Root.Children {
			if b.Kind == "title" {
				title = b
				break
			}
		}
		if title == nil {
			title = blocks.New("title")
			set(title)
			a.fail(d.Splice(d.Root.ID, 0, 0, title))
		} else {
			a.fail(d.Transform(title.ID, set))
		}
		a.captureBlocks()
	}
	a.markDirty()
}

const documentCoverHeight float32 = 216

func (a *app) sourceEditor(c *ui.Context) ui.Element {
	a.code.ContextMenu = a.webSearchMenu
	ed := editor.View(c.Key(a.current.ID), a.code).Label(a.tr("Source editor"))
	a.bindWebSearchEditor(c, ed, nil, a.code)
	if a.modeCycleFocus {
		ed.Focus()
		a.modeCycleFocus = false
	}
	if a.sourceListDraft != nil && !ed.Focused() {
		a.sourceListDraft = nil
		c.AnimationFrame()
	}
	if a.bodyFocus {
		a.code.Select(0, 0)
		if a.bodyInput != "" {
			a.code.Insert(a.bodyInput)
		}
		ed.Focus()
		a.bodyFocus = false
		a.bodyInput = ""
	}
	return ed
}

func (a *app) documentCover(c *ui.Context) {
	n := a.current
	if n == nil {
		return
	}

	// 1. Full-width Cover Banner (Notion / Craft style)
	if n.Cover != "" {
		bitmap := a.loadAssetBitmap(n.Cover)
		if bitmap != nil {
			handle := ui.Box(c).FillWidth().Height(documentCoverHeight).Shrink(0).Clip().Label(a.tr("Document cover")).
				HandleInput(a.scrollDocumentFromHeader)
			handle.Draw(func(p *ui.Painter, r ui.Rect) {
				bw, bh := bitmap.Size()
				w, h := float32(bw), float32(bh)
				if w <= 0 || h <= 0 {
					return
				}
				scale := max(r.W/w, r.H/h)
				dw, dh := w*scale, h*scale
				p.Clip(r, 0, func() {
					p.Image(bitmap, ui.Rect{X: r.X + (r.W-dw)*(n.CoverX+1)/2, Y: r.Y + (r.H-dh)*(n.CoverY+1)/2, W: dw, H: dh}, ui.Cover)
				})
			})
			if dx, dy, ok := handle.Dragged(); ok {
				n.CoverX = max(-1, min(1, n.CoverX+dx/150))
				n.CoverY = max(-1, min(1, n.CoverY+dy/150))
				a.syncMetadata()
			}
			handle.Children(func() {
				controls := ui.Row(c).Fill().Padding(10, 12).Justify(ui.End).AlignItems(ui.Start).Gap(6).PassThrough()
				if !handle.Hovered() && !controls.Hovered() {
					controls.Opacity(0)
				}
				controls.Children(func() {
					btnChange := ghostButton(c, "").Label(a.tr("Choose cover…")).Tooltip(a.tr("Change cover")).Padding(5, 10).Radius(6).Background(ui.Hex("#000000").Alpha(0.65))
					btnChange.Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconImage()).Width(13).Height(13).TextColor(ui.Hex("#ffffff"))
							ui.Text(c, a.tr("Change cover")).FontSize(12).TextColor(ui.Hex("#ffffff"))
						})
					})
					if btnChange.Clicked() {
						a.openCoverPicker(n.ID)
					}

					btnRemove := ghostButton(c, "").Label(a.tr("Remove cover")).Tooltip(a.tr("Remove cover")).Padding(5, 8).Radius(6).Background(ui.Hex("#000000").Alpha(0.65))
					btnRemove.Children(func() {
						ui.Icon(c, iconTrash()).Width(13).Height(13).TextColor(ui.Hex("#ffffff"))
					})
					if btnRemove.Clicked() {
						n.Cover = ""
						a.syncMetadata()
					}
				})
			})
		}
	}
}

func (a *app) documentHeader(c *ui.Context) {
	t := c.Theme()
	n := a.current
	if n == nil {
		return
	}

	// 2. Hover / Action Bar above title (Add icon / Add cover)
	const actionPadding = 8
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(2, 0, 8).MarginStart(-actionPadding).Children(func() {
		if n.Icon == "" {
			btnAddIcon := ghostButton(c, "").Label(a.tr("Add icon")).Padding(4, actionPadding).Radius(6)
			btnAddIcon.Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSmile()).Width(14).Height(14).TextColor(t.TextMuted)
					ui.Text(c, a.tr("Add icon")).FontSize(12).TextColor(t.TextMuted)
				})
			})
			if btnAddIcon.Clicked() {
				n.Icon = "📝"
				a.syncMetadata()
			}
		}
		if n.Cover == "" {
			btnAddCover := ghostButton(c, "").Label(a.tr("Choose cover…")).Tooltip(a.tr("Add cover")).Padding(4, actionPadding).Radius(6)
			btnAddCover.Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconImage()).Width(14).Height(14).TextColor(t.TextMuted)
					ui.Text(c, a.tr("Add cover")).FontSize(12).TextColor(t.TextMuted)
				})
			})
			if btnAddCover.Clicked() {
				a.openCoverPicker(n.ID)
			}
		}
	})

	// 3. Document Icon & Title Header
	ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(0, 0, 6).Children(func() {
		if n.Icon != "" {
			iconBtn := ghostButton(c, "").Label(a.tr("Change icon")).Padding(4, actionPadding).MarginStart(-actionPadding).Radius(8)
			if iconBtn.Hovered() {
				iconBtn.Background(t.SurfaceHover)
			}
			iconBtn.Children(func() {
				ui.Text(c, n.Icon).FontSize(34)
			})
			if iconBtn.Clicked() {
				a.iconPickerOpen = !a.iconPickerOpen
			}
			ui.Popover(c, iconBtn, &a.iconPickerOpen, func() {
				ui.Column(c).Width(240).Padding(12).Gap(10).Radius(10).Background(t.Background).Border(1, t.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.12)).Children(func() {
					ui.Text(c, a.tr("Choose icon")).FontSize(12).Bold().TextColor(t.TextMuted)
					ui.Grid(c).Columns(6).Gap(4).Children(func() {
						for _, emoji := range []string{"📝", "🏡", "💡", "🚀", "📖", "🎨", "🌿", "☕️", "📌", "🎯", "📊", "💻", "✨", "🔥", "🛠️", "📚", "🌱", "📘"} {
							emojiBtn := ghostButton(c, emoji).Padding(4, 6).Radius(6).FontSize(18)
							if emojiBtn.Hovered() {
								emojiBtn.Background(t.SurfaceHover)
							}
							if emojiBtn.Clicked() {
								n.Icon = emoji
								a.syncMetadata()
								a.iconPickerOpen = false
							}
						}
					})
					ui.Box(c).Height(1).FillWidth().Background(t.Border)
					if ghostButton(c, a.tr("Remove icon")).FillWidth().Padding(4, 8).Radius(6).TextColor(ui.Hex("#ff3b30")).Clicked() {
						n.Icon = ""
						a.syncMetadata()
						a.iconPickerOpen = false
					}
				})
			})
		}
		title := ui.TextInput(c, &n.Title).Label(a.tr("Document title")).Placeholder(a.tr("Untitled")).PlaceholderColor(t.TextMuted).
			Font(typography.Display).FontSize(32).Bold().LetterSpacing(-0.5).Grow(1).PaddingX(0).Background(ui.Transparent).Border(0, ui.Transparent)
		if title.Focused() && a.blockEditor != nil {
			a.blockEditor.tableSelection = ""
		}
		assist := a.assistState()
		if assist.titleFocus {
			title.Focus().SetTextSelection(assist.titleCaret, assist.titleCaret)
			assist.titleFocus = false
		}
		title.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyZ && (k.Mods == ui.Cmd || k.Mods == ui.Cmd|ui.Shift) && a.undoTitleMerge(k.Mods&ui.Shift != 0) {
				return true
			}
			if k.Key != ui.KeyEnter || k.Mods != 0 || a.mode == "Read" {
				return false
			}
			// Handle Enter as it arrives; Submitted is read only after the entire
			// native event batch, when more text may already have reached the title.
			if !a.bodyFocus {
				a.submittedTitle = k.Text()
				a.bodyFocus = true
			}
			return true
		})
		title.ObserveInput(func(event ui.InputEvent) {
			if event.Kind == ui.InputCommand && (event.Text == "undo" || event.Text == "redo") {
				// TextInput queues native menu undo after observation. A successful
				// cross-editor undo resets its external value before that queue runs.
				if a.undoTitleMerge(event.Text == "redo") {
					value := n.Title
					assist.menuTitle = &value
				}
			}
			if a.bodyFocus && event.Kind == ui.InputText {
				// Native text clients bypass HandleInput. Preserve the submitted
				// title and move text received before the focus frame into the body.
				a.bodyInput += event.Text
			}
		})
		changed := title.Changed()
		if assist.menuTitle != nil {
			n.Title = *assist.menuTitle
			assist.menuTitle = nil
			changed = false
			c.AnimationFrame()
		}
		if a.bodyFocus {
			n.Title = a.submittedTitle
		}
		if changed {
			a.syncMetadata()
		}
	})

	// 4. Metadata Info Line
	if !n.HideInfo {
		info := a.tr("Modified ") + a.dateText(n.Updated, true)
		if n.ShowCreated {
			info = a.tr("Created ") + a.dateText(n.Created, false) + " · " + info
		}
		ui.Text(c, info).FontSize(11).TextColor(t.TextMuted).Padding(2, 0, 8)
	}
	ui.Box(c).Height(14)
}

func (a *app) loadAssetBitmap(path string) *ui.Bitmap {
	key := a.assetRoot() + "/" + path
	if bitmap, ok := a.assetBitmaps[key]; ok {
		return bitmap
	}
	root, err := os.OpenRoot(a.assetRoot())
	if err != nil {
		return nil
	}
	defer root.Close()
	b, err := root.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil
	}
	bitmap, _ := ui.DecodeBitmap(b)
	if a.assetBitmaps == nil {
		a.assetBitmaps = map[string]*ui.Bitmap{}
	}
	a.assetBitmaps[key] = bitmap
	return bitmap
}

func (a *app) documentControls(c *ui.Context) {
	t := c.Theme()
	n := a.target
	if n == nil {
		return
	}

	// 1. Document Icon Card
	ui.Column(c).Padding(12).Radius(8).Background(t.Surface).Border(1, t.Border.Alpha(0.6)).Gap(10).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.tr("Icon")).FontSize(13).Bold()
			if ui.TextInput(c, &n.Icon).Label(a.tr("Document icon")).Width(90).Placeholder("Emoji…").Changed() {
				if n == a.current {
					a.syncMetadata()
				} else {
					a.fail(a.lib.Save(n))
				}
			}
		})
	})

	// 2. Metadata & Attributes Card
	ui.Column(c).Padding(12).Radius(8).Background(t.Surface).Border(1, t.Border.Alpha(0.6)).Gap(8).Children(func() {
		show := !n.HideInfo
		if ui.Checkbox(c, &show, a.tr("Document information")).Changed() {
			a.mutate(n, func() { n.HideInfo = !show })
		}
		if ui.Checkbox(c, &n.ShowCreated, a.tr("Created date")).Changed() {
			a.mutate(n, func() {})
		}
	})

	// 3. Cover & History Actions
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, a.tr("Choose cover…")).Padding(5, 10).Radius(6).Clicked() {
			a.openCoverPicker(n.ID)
		}
		if n.Cover != "" && ui.Button(c, a.tr("Remove cover")).Padding(5, 10).Radius(6).Clicked() {
			n.Cover = ""
			if n == a.current {
				a.syncMetadata()
			} else {
				a.fail(a.lib.Save(n))
			}
		}
		ui.Box(c).Grow(1)
		if ui.Button(c, a.tr("History…")).Padding(5, 10).Radius(6).Clicked() {
			var err error
			a.revisions, err = a.lib.History(n.ID)
			if !a.fail(err) {
				if a.current != n {
					a.openNote(n)
				}
				a.historyOpen = true
				a.renameOpen = false
			}
		}
	})
}

func (a *app) chooseCover(id string) {
	if a.win == nil {
		return
	}
	options := mygo.OpenDialogOptions{Parent: a.win, Title: a.tr("Choose document cover"), Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "webp"}}}}
	go func() {
		paths, err := openDialog(options)
		var data []byte
		if err == nil && len(paths) > 0 {
			data, err = document.ReadAsset(paths[0])
		}
		a.win.Update(func() {
			if a.fail(err) || len(paths) == 0 {
				return
			}
			a.setCoverAsset(id, data, filepath.Base(paths[0]))
		})
	}()
}

func (a *app) setCoverAsset(id string, data []byte, name string) {
	n := a.lib.Get(id)
	if n == nil {
		return
	}
	// A file dialog can outlive navigation. Store against its original document,
	// not whichever document happens to be open when the dialog completes.
	root := a.lib.Dir
	if n.External != "" {
		root = filepath.Dir(n.External)
	}
	path, err := document.StoreAsset(data, name, root)
	if a.fail(err) {
		return
	}
	n.Cover = path
	n.CoverX, n.CoverY = 0, 0
	if n == a.current {
		a.syncMetadata()
	} else {
		a.fail(a.lib.Save(n))
	}
}

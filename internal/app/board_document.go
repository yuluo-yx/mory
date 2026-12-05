package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/board"
	"github.com/yuluo-yx/mory/internal/document"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

type documentBoard struct {
	editor                          *nativeBoardEditor
	session                         *blockSession
	noteID, blockID, path           string
	expanded                        bool
	savedRevision, observedRevision uint64
	changedAt                       time.Time
	failure                         bool
	lastDocumentVersion             uint64
	wrote                           bool
}

func boardPicturePath(n *blocks.Node) string {
	for _, key := range []string{"href", "src", "path"} {
		if p := n.Attr(key); p != "" {
			return p
		}
	}
	return ""
}

func (a *app) readBoardAsset(path string) ([]byte, error) {
	if path == "" || strings.Contains(path, "://") {
		return nil, errors.New("board asset must be local")
	}
	root, err := os.OpenRoot(a.assetRoot())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, document.MaxAssetBytes+1))
	if len(data) > document.MaxAssetBytes {
		return nil, errors.New("board asset is too large")
	}
	return data, err
}

func (a *app) isBoardPicture(n *blocks.Node) bool {
	path := boardPicturePath(n)
	if a.boardPictures == nil {
		a.boardPictures = map[string]bool{}
	}
	key := a.assetRoot() + "\x00" + path
	if found, ok := a.boardPictures[key]; ok {
		return found
	}
	if !strings.HasSuffix(strings.ToLower(path), ".png") || strings.Contains(path, "://") {
		a.boardPictures[key] = false
		return false
	}
	data, err := a.readBoardAsset(path)
	if err != nil {
		return false
	}
	_, err = board.DecodePNG(data)
	found := err == nil
	a.boardPictures[key] = found
	return found
}

func (a *app) openBoard(n *blocks.Node) {
	if a.current == nil {
		return
	}
	if a.board != nil && !a.finishBoard() {
		return
	}
	if !a.save() {
		return
	}
	if a.blockEditor == nil && !a.enableBlocks() {
		return
	}
	scene := board.New()
	if n != nil {
		data, err := a.readBoardAsset(boardPicturePath(n))
		if a.fail(err) {
			return
		}
		scene, err = board.DecodePNG(data)
		if a.fail(err) {
			return
		}
	} else {
		a.consumeSlash()
		asset, err := renderBoardAsset(scene)
		if a.fail(err) {
			return
		}
		path, err := document.StoreAsset(asset, "board.png", a.assetRoot())
		if a.fail(err) {
			return
		}
		n = blocks.New("img")
		n.Set("href", path)
		n.Set("caption", "Drawing")
		n.Set("width", "640")
		a.insertNodes(n)
		if !a.save() {
			return
		}
	}
	// Canvas interaction owns focus; document-row selection must not paint behind it.
	a.blockEditor.chosen.Clear()
	a.blockEditor.attachmentFocus = false
	a.board = &documentBoard{editor: newNativeBoardEditor(scene), session: a.blockEditor, noteID: a.current.ID, blockID: n.ID, path: boardPicturePath(n), expanded: true}
	a.board.editor.ChooseImage = a.chooseBoardImage
	a.insertOpen = false
	a.textFocused = false
}

func (a *app) flushBoard() bool {
	b := a.board
	if b == nil {
		return true
	}
	b.editor.CommitText()
	if b.editor.Revision() == b.savedRevision {
		return true
	}
	if a.current == nil || a.current.ID != b.noteID || a.blockEditor != b.session {
		return !a.fail(errors.New("the document changed while the board was open"))
	}
	node := b.session.doc.Find(b.blockID)
	if node == nil || node.Kind != "img" || boardPicturePath(node) != b.path {
		return !a.fail(errors.New("the board changed outside this editing session"))
	}
	data, err := renderBoardAsset(b.editor.Scene())
	if a.fail(err) {
		b.failure = true
		return false
	}
	path, err := document.StoreAsset(data, "board.png", a.assetRoot())
	if a.fail(err) {
		b.failure = true
		return false
	}
	coalesce := b.wrote && b.session.doc.Version == b.lastDocumentVersion
	err = b.session.doc.Transform(node.ID, func(n *blocks.Node) { n.Set("href", path); delete(n.Attrs, "src"); delete(n.Attrs, "path") })
	if a.fail(err) {
		b.failure = true
		return false
	}
	if coalesce {
		b.session.doc.Coalesce()
	}
	b.wrote, b.lastDocumentVersion = true, b.session.doc.Version
	b.path = path
	b.savedRevision = b.editor.Revision()
	b.failure = false
	a.captureBlocks()
	return true
}

func (a *app) finishBoard() bool {
	if a.board == nil {
		return true
	}
	if !a.save() {
		return false
	}
	a.board.session.chosen.Clear()
	a.board.session.attachmentFocus = false
	a.board = nil
	return true
}

func (a *app) tickBoard() {
	b := a.board
	if b == nil {
		return
	}
	revision := b.editor.Revision()
	if revision != b.observedRevision {
		b.observedRevision = revision
		b.changedAt = time.Now()
		b.failure = false
	}
	if revision != b.savedRevision && !b.failure && !b.editor.Busy() && time.Since(b.changedAt) >= time.Second {
		if !a.save() {
			b.failure = true
		}
	}
}

func (a *app) boardPanel(c *ui.Context) {
	b := a.board
	if b == nil {
		return
	}
	b.editor.View(c, b.expanded, a.tr, func() { a.finishBoard() }, func() {
		if a.board == b {
			if b.expanded {
				a.finishBoard()
			} else {
				b.expanded = true
			}
		}
	})
	if a.board == b && (b.failure || a.saveFailed) {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, a.tr("Drawing could not be saved. Your changes are still open.")).TextColor(c.Theme().Danger)
			if ui.Button(c, a.tr("Retry")).Clicked() {
				b.failure = false
				a.save()
			}
		})
	}
	c.After(time.Second)
}

func (a *app) expandedBoard(c *ui.Context) {
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Padding(40, 12, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if ghostButton(c, a.tr("Back to document")).Clicked() {
				a.finishBoard()
			}
		})
		if a.board != nil {
			a.boardPanel(c)
		}
	})
}

func (a *app) boardPicture(c *ui.Context, n *blocks.Node, readOnly bool) bool {
	if !a.isBoardPicture(n) {
		return false
	}
	host := ui.Row(c.Key("board-preview-" + n.ID)).FillWidth().Justify(ui.Center)
	state := ui.Local(host, "resize", func() boardPreviewResize { return boardPreviewResize{} })
	host.Children(func() {
		height := float32(max(160, min(900, n.Int("height", 360))))
		surface := ui.Column(c).MinWidth(0).MaxWidthPercent(100).Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(12).Clip()
		if state.active {
			surface.Width(state.width)
			height = state.height
		} else if n.Int("height", 0) > 0 {
			surface.Width(float32(max(240, n.Int("width", 640))))
		} else {
			surface.FillWidth()
		}
		surface.Children(func() {
			preview := ui.Box(c).FillWidth().Height(height).Background(c.Theme().Background).Focusable().Label(a.tr("Drawing preview"))
			preview.Children(func() {
				if bitmap := a.blockImage(boardPicturePath(n)); bitmap != nil {
					ui.Image(c, bitmap).Fill().Fit(ui.Contain)
				}
			})
			if !readOnly {
				preview.HandleInput(func(e ui.InputEvent) bool {
					if e.Kind == ui.InputPointerDown && e.Clicks == 2 {
						a.openBoard(n)
						return true
					}
					return false
				})
				if preview.Shortcut(0, ui.KeyEnter) {
					a.openBoard(n)
				}
				// Reserve no footer: reveal a centered overlay without moving the preview.
				ui.Row(c).Absolute().Top(12).Left(12).Right(12).Justify(ui.Center).PassThrough().Children(func() {
					bar := ui.Row(c.Key("drawing-actions")).Padding(5).Gap(4).Background(c.Theme().Background).
						Border(1, c.Theme().Border).Radius(10).Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, .08)).Label(a.tr("Drawing"))
					if !surface.Hovered() && !surface.FocusWithin() && !bar.FocusWithin() {
						bar.Opacity(0)
					}
					bar.Children(func() {
						edit := ghostButton(c, "").Label(a.tr("Edit drawing")).Tooltip(a.tr("Edit drawing")).Gap(7)
						edit.Children(func() {
							ui.Icon(c, iconDrawing()).Size(16, 16)
							ui.Text(c, a.tr("Edit drawing")).FontSize(13)
						})
						if edit.Clicked() {
							a.openBoard(n)
						}
					})
				})
				a.boardPreviewResizeControl(c, n, surface, preview, host, state)
			}
		})
	})
	return true
}

func (a *app) chooseBoardImage() {
	if a.board == nil || a.win == nil {
		return
	}
	session := a.board
	options := mygo.OpenDialogOptions{Parent: a.win, Title: a.tr("Insert image into drawing")}
	go func() {
		paths, err := openDialog(options)
		if err != nil || len(paths) == 0 {
			a.win.Update(func() { a.fail(err) })
			return
		}
		data, err := document.ReadAsset(paths[0])
		var picture image.Image
		if err == nil {
			var config image.Config
			config, _, err = image.DecodeConfig(bytes.NewReader(data))
			if err == nil && (config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000) {
				err = errors.New("drawing images must not exceed 16 megapixels or 8192 pixels per side")
			}
			if err == nil {
				picture, _, err = image.Decode(bytes.NewReader(data))
			}
		}
		var encoded bytes.Buffer
		if err == nil {
			err = png.Encode(&encoded, picture)
		}
		a.win.Update(func() {
			if a.fail(err) || a.board != session {
				return
			}
			bounds := picture.Bounds()
			a.fail(session.editor.AddImage("data:image/png;base64,"+base64.StdEncoding.EncodeToString(encoded.Bytes()), float64(bounds.Dx()), float64(bounds.Dy())))
		})
	}()
}

// A self-contained PNG keeps the native preview and editable scene atomic across
// history, duplication and existing Markdown/XML asset exports.
func renderBoardAsset(scene board.Scene) ([]byte, error) {
	data, err := board.SVG(scene)
	if err != nil {
		return nil, err
	}
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return nil, err
	}
	width, height := svg.Size()
	scale := math.Min(2, 1600/math.Max(float64(width), float64(height)))
	w, h := max(1, int(math.Ceil(float64(width)*scale))), max(1, int(math.Ceil(float64(height)*scale)))
	var output *image.RGBA
	hasImages := false
	for _, el := range scene.Elements {
		hasImages = hasImages || el.Kind == "image"
	}
	if !hasImages {
		output = svg.Image(w, h, color.Black)
	} else {
		output = image.NewRGBA(image.Rect(0, 0, w, h))
		background := scene
		background.Elements = nil
		backgroundSVG, err := board.SVG(background)
		if err != nil {
			return nil, err
		}
		backgroundImage, err := ui.ParseSVG(backgroundSVG)
		if err != nil {
			return nil, err
		}
		draw.Draw(output, output.Bounds(), backgroundImage.Image(w, h, color.Black), image.Point{}, draw.Src)
		bounds := board.ViewBox(scene)
		originX, originY := bounds.X, bounds.Y
		for _, el := range scene.Elements {
			if el.Kind == "image" {
				raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(el.Image, "data:image/png;base64,"))
				if err != nil {
					return nil, err
				}
				img, err := png.Decode(bytes.NewReader(raw))
				if err != nil {
					return nil, err
				}
				angle := el.Angle
				co, si := math.Cos(angle), math.Sin(angle)
				sx, sy := el.W/float64(img.Bounds().Dx())*scale, el.H/float64(img.Bounds().Dy())*scale
				cx, cy := (el.X+el.W/2-originX)*scale, (el.Y+el.H/2-originY)*scale
				matrix := f64.Aff3{co * sx, -si * sy, cx - co*el.W*scale/2 + si*el.H*scale/2, si * sx, co * sy, cy - si*el.W*scale/2 - co*el.H*scale/2}
				xdraw.CatmullRom.Transform(output, matrix, img, img.Bounds(), draw.Over, nil)
			} else {
				layer := scene
				// Endpoints are already resolved in the full scene. A single render
				// layer must not retain references to targets outside that layer.
				el.StartBinding, el.EndBinding = "", ""
				layer.Elements = []board.Element{el}
				layer.Background = "transparent"
				fragment, err := board.SVG(layer)
				if err != nil {
					return nil, err
				}
				// Use the full scene's viewBox so each vector layer shares image coordinates.
				start := bytes.Index(fragment, []byte("viewBox=\""))
				if start < 0 {
					return nil, errors.New("board SVG has no viewBox")
				}
				start += len("viewBox=\"")
				end := bytes.IndexByte(fragment[start:], '"') + start
				fragment = append(append(append([]byte{}, fragment[:start]...), []byte(fmt.Sprintf("%g %g %g %g", originX, originY, float64(width), float64(height)))...), fragment[end:]...)
				layerSVG, err := ui.ParseSVG(fragment)
				if err != nil {
					return nil, err
				}
				draw.Draw(output, output.Bounds(), layerSVG.Image(w, h, color.Black), image.Point{}, draw.Over)
			}
		}
	}
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, output); err != nil {
		return nil, err
	}
	return board.EncodePNG(encoded.Bytes(), scene)
}

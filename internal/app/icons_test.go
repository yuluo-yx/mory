package app

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLucideIcons(t *testing.T) {
	icons := []struct {
		name string
		data []byte
		load func() *ui.SVG
	}{
		{"keyboard", keyboardSVG, iconKeyboard},
		{"info", infoSVG, iconInfo},
		{"panel-right", sidebarRightSVG, iconSidebarRight},
		{"chevron-right", chevronRightSVG, iconChevronRight},
		{"chevron-down", chevronDownSVG, iconChevronDown},
		{"folder-plus", folderPlusSVG, iconFolderPlus},
		{"house", homeSVG, iconHome},
		{"search", searchSVG, iconSearch},
		{"settings", settingsSVG, iconSettings},
		{"plus", plusSVG, iconPlus},
		{"folder", folderSVG, iconFolder},
		{"file-text", fileTextSVG, iconFileText},
		{"panel-left", sidebarSVG, iconSidebar},
		{"chevron-left", chevronLeftSVG, iconChevronLeft},
		{"download", downloadSVG, iconDownload},
		{"star", starSVG, iconStar},
		{"layout-grid", gridSVG, iconGrid},
		{"list", listSVG, iconList},
		{"sliders-vertical", slidersSVG, iconSliders},
		{"ellipsis", moreSVG, iconMore},
		{"share", shareSVG, iconShare},
		{"square-check-big", checkSquareSVG, iconCheckSquare},
		{"clock", clockSVG, iconClock},
		{"trash", trashSVG, iconTrash},
		{"pin", pinSVG, iconPin},
		{"letter-b", boldSVG, iconBold},
		{"italic", italicSVG, iconItalic},
		{"underline", underlineSVG, iconUnderline},
		{"strikethrough", strikethroughSVG, iconStrikethrough},
		{"code", codeSVG, iconCode},
		{"list-ordered", listOrderedSVG, iconListOrdered},
		{"quote", quoteSVG, iconQuote},
		{"link", linkSVG, iconLink},
		{"text-align-start", outlineSVG, iconOutline},
		{"face-slightly-smiling", smileSVG, iconSmile},
		{"image", imageSVG, iconImage},
		{"heading-2", headingSVG, iconHeading},
		{"table-2", tableSVG, iconTable},
		{"sigma", sigmaSVG, iconSigma},
		{"minus", minusSVG, iconMinus},
		{"pencil-ruler", drawingSVG, iconDrawing},
		{"columns-2", columnsSVG, iconColumns},
		{"timer", timerSVG, iconTimer},
		{"alarm-clock", alarmSVG, iconAlarm},
		{"mouse-pointer-2", pointerSVG, iconPointer},
		{"files", filesSVG, iconFiles},
	}
	files, err := filepath.Glob("resources/icons/lucide/*.svg")
	if err != nil || len(files) != len(icons) {
		t.Fatalf("vendored icons = %d, want %d: %v", len(files), len(icons), err)
	}
	for _, icon := range icons {
		t.Run(icon.name, func(t *testing.T) {
			data, err := os.ReadFile("resources/icons/lucide/" + icon.name + ".svg")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(icon.data, data) {
				t.Fatal("embedded icon does not match the mapped upstream asset")
			}
			var root struct {
				XMLName xml.Name `xml:"svg"`
				Width   string   `xml:"width,attr"`
				Height  string   `xml:"height,attr"`
				ViewBox string   `xml:"viewBox,attr"`
				Stroke  string   `xml:"stroke,attr"`
				Fill    string   `xml:"fill,attr"`
			}
			if err := xml.Unmarshal(data, &root); err != nil {
				t.Fatal(err)
			}
			if root.Width != "24" || root.Height != "24" || root.ViewBox != "0 0 24 24" || root.Stroke != "currentColor" || root.Fill != "none" {
				t.Fatalf("unexpected SVG dimensions or colors: %+v", root)
			}
			svg := icon.load()
			if svg == nil || svg != icon.load() {
				t.Fatal("icon must reuse its parsed SVG")
			}
			if w, h := svg.Size(); w != 24 || h != 24 {
				t.Fatalf("parsed size = %v x %v, want 24 x 24", w, h)
			}
			if unsupported := svg.Unsupported(); len(unsupported) != 0 {
				t.Fatalf("unsupported SVG features: %v", unsupported)
			}
			// Check real raster output at toolbar size and high display scale.
			// Recoloring must preserve geometry while changing every visible pixel.
			for _, size := range []int{16, 24, 48} {
				t.Run(fmt.Sprint(size), func(t *testing.T) {
					red := svg.Image(size, size, color.NRGBA{R: 255, A: 255})
					green := svg.Image(size, size, color.NRGBA{G: 255, A: 255})
					visible := 0
					for y := 0; y < size; y++ {
						for x := 0; x < size; x++ {
							r, g := red.RGBAAt(x, y), green.RGBAAt(x, y)
							if r.A != g.A || r.G != 0 || r.B != 0 || g.R != 0 || g.B != 0 {
								t.Fatalf("currentColor changed geometry or leaked colors at (%d,%d): %v / %v", x, y, r, g)
							}
							if r.A != 0 {
								visible++
								if r.R == 0 || g.G == 0 {
									t.Fatalf("currentColor did not reach visible pixel at (%d,%d)", x, y)
								}
							}
						}
					}
					if visible == 0 || visible == size*size {
						t.Fatalf("unexpected visible pixel count: %d", visible)
					}
				})
			}
		})
	}
}

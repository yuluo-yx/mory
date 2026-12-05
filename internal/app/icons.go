package app

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Lucide SVGs are vendored unchanged; provenance and the ISC/MIT notices are
// recorded in THIRD_PARTY.md and resources/licenses/lucide-LICENSE.
// Individual embeds make missing assets a compile-time error.
var (
	//go:embed resources/icons/lucide/keyboard.svg
	keyboardSVG []byte
	//go:embed resources/icons/lucide/info.svg
	infoSVG []byte
	//go:embed resources/icons/lucide/panel-right.svg
	sidebarRightSVG []byte
	//go:embed resources/icons/lucide/chevron-right.svg
	chevronRightSVG []byte
	//go:embed resources/icons/lucide/chevron-down.svg
	chevronDownSVG []byte
	//go:embed resources/icons/lucide/folder-plus.svg
	folderPlusSVG []byte
	//go:embed resources/icons/lucide/house.svg
	homeSVG []byte
	//go:embed resources/icons/lucide/search.svg
	searchSVG []byte
	//go:embed resources/icons/lucide/settings.svg
	settingsSVG []byte
	//go:embed resources/icons/lucide/plus.svg
	plusSVG []byte
	//go:embed resources/icons/lucide/folder.svg
	folderSVG []byte
	//go:embed resources/icons/lucide/file-text.svg
	fileTextSVG []byte
	//go:embed resources/icons/lucide/panel-left.svg
	sidebarSVG []byte
	//go:embed resources/icons/lucide/chevron-left.svg
	chevronLeftSVG []byte
	//go:embed resources/icons/lucide/download.svg
	downloadSVG []byte
	//go:embed resources/icons/lucide/star.svg
	starSVG []byte
	//go:embed resources/icons/lucide/layout-grid.svg
	gridSVG []byte
	//go:embed resources/icons/lucide/list.svg
	listSVG []byte
	//go:embed resources/icons/lucide/sliders-vertical.svg
	slidersSVG []byte
	//go:embed resources/icons/lucide/ellipsis.svg
	moreSVG []byte
	//go:embed resources/icons/lucide/share.svg
	shareSVG []byte
	//go:embed resources/icons/lucide/square-check-big.svg
	checkSquareSVG []byte
	//go:embed resources/icons/lucide/clock.svg
	clockSVG []byte
	//go:embed resources/icons/lucide/trash.svg
	trashSVG []byte
	//go:embed resources/icons/lucide/pin.svg
	pinSVG []byte
	//go:embed resources/icons/lucide/letter-b.svg
	boldSVG []byte
	//go:embed resources/icons/lucide/italic.svg
	italicSVG []byte
	//go:embed resources/icons/lucide/underline.svg
	underlineSVG []byte
	//go:embed resources/icons/lucide/strikethrough.svg
	strikethroughSVG []byte
	//go:embed resources/icons/lucide/code.svg
	codeSVG []byte
	//go:embed resources/icons/lucide/list-ordered.svg
	listOrderedSVG []byte
	//go:embed resources/icons/lucide/quote.svg
	quoteSVG []byte
	//go:embed resources/icons/lucide/link.svg
	linkSVG []byte
	//go:embed resources/icons/lucide/text-align-start.svg
	outlineSVG []byte
	//go:embed resources/icons/lucide/face-slightly-smiling.svg
	smileSVG []byte
	//go:embed resources/icons/lucide/image.svg
	imageSVG []byte
	//go:embed resources/icons/lucide/heading-2.svg
	headingSVG []byte
	//go:embed resources/icons/lucide/table-2.svg
	tableSVG []byte
	//go:embed resources/icons/lucide/sigma.svg
	sigmaSVG []byte
	//go:embed resources/icons/lucide/minus.svg
	minusSVG []byte
	//go:embed resources/icons/lucide/pencil-ruler.svg
	drawingSVG []byte
	//go:embed resources/icons/lucide/columns-2.svg
	columnsSVG []byte
	//go:embed resources/icons/lucide/timer.svg
	timerSVG []byte
	//go:embed resources/icons/lucide/alarm-clock.svg
	alarmSVG []byte
	//go:embed resources/icons/lucide/mouse-pointer-2.svg
	pointerSVG []byte
	//go:embed resources/icons/lucide/files.svg
	filesSVG []byte
)

var (
	iconKeyboard      = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(keyboardSVG) })
	iconInfo          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(infoSVG) })
	iconSidebarRight  = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(sidebarRightSVG) })
	iconChevronRight  = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(chevronRightSVG) })
	iconChevronDown   = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(chevronDownSVG) })
	iconFolderPlus    = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(folderPlusSVG) })
	iconHome          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(homeSVG) })
	iconSearch        = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(searchSVG) })
	iconSettings      = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(settingsSVG) })
	iconPlus          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(plusSVG) })
	iconFolder        = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(folderSVG) })
	iconFileText      = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(fileTextSVG) })
	iconSidebar       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(sidebarSVG) })
	iconChevronLeft   = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(chevronLeftSVG) })
	iconDownload      = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(downloadSVG) })
	iconStar          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(starSVG) })
	iconGrid          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(gridSVG) })
	iconList          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(listSVG) })
	iconSliders       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(slidersSVG) })
	iconMore          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(moreSVG) })
	iconShare         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(shareSVG) })
	iconCheckSquare   = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(checkSquareSVG) })
	iconClock         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(clockSVG) })
	iconTrash         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(trashSVG) })
	iconPin           = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(pinSVG) })
	iconBold          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(boldSVG) })
	iconItalic        = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(italicSVG) })
	iconUnderline     = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(underlineSVG) })
	iconStrikethrough = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(strikethroughSVG) })
	iconCode          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(codeSVG) })
	iconListOrdered   = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(listOrderedSVG) })
	iconQuote         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(quoteSVG) })
	iconLink          = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(linkSVG) })
	iconOutline       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(outlineSVG) })
	iconSmile         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(smileSVG) })
	iconImage         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(imageSVG) })
	iconHeading       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(headingSVG) })
	iconTable         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(tableSVG) })
	iconSigma         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(sigmaSVG) })
	iconMinus         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(minusSVG) })
	iconDrawing       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(drawingSVG) })
	iconColumns       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(columnsSVG) })
	iconTimer         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(timerSVG) })
	iconAlarm         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(alarmSVG) })
	iconPointer       = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(pointerSVG) })
	iconFiles         = sync.OnceValue(func() *ui.SVG { return ui.MustParseSVG(filesSVG) })
)

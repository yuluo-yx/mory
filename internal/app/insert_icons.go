package app

import "github.com/egoist/mygo/ui"

// Keep icon choice independent of translated labels and search filtering.
func insertOptionIcon(name string, dark bool, neutral ui.Color) (*ui.SVG, ui.Color) {
	colored := func(icon *ui.SVG, light, night string) (*ui.SVG, ui.Color) {
		if dark {
			return icon, ui.Hex(night)
		}
		return icon, ui.Hex(light)
	}
	switch name {
	case "Heading":
		return iconHeading(), neutral
	case "Bullet list":
		return iconList(), neutral
	case "To-do list":
		return colored(iconCheckSquare(), "#635bdb", "#aaa2ff")
	case "Quote":
		return iconQuote(), neutral
	case "Code block":
		return iconCode(), neutral
	case "Callout":
		return colored(iconInfo(), "#c25d20", "#ffa56b")
	case "Table":
		return colored(iconTable(), "#008779", "#52d4c2")
	case "Math", "Inline equation":
		return iconSigma(), neutral
	case "Divider":
		return iconMinus(), neutral
	case "Drawing":
		return colored(iconDrawing(), "#268743", "#71d98c")
	case "Image or attachment…":
		return colored(iconImage(), "#ad7900", "#efc35d")
	case "Columns":
		return colored(iconColumns(), "#7857d6", "#b59aff")
	case "Countdown":
		return colored(iconTimer(), "#c25d20", "#ffa56b")
	case "Reminder":
		return colored(iconAlarm(), "#c25d20", "#ffa56b")
	case "Button":
		return colored(iconPointer(), "#426cdb", "#8baeff")
	case "Document link":
		return colored(iconLink(), "#426cdb", "#8baeff")
	default:
		return iconFiles(), neutral
	}
}

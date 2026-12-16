package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/assets"
)

// Bootstrap Icons glyphs in the private-use area. These runes only render
// while the icon font is registered under assets.IconFontFamily.
const (
	iconCollection  = '\uF2CC' // collection
	iconShop        = '\uF543' // shop
	iconGear        = '\uF3E5' // gear
	iconArrowClock  = '\uF116' // arrow-clockwise
	iconPlus        = '\uF64D' // plus-lg
	iconPencil      = '\uF4CB' // pencil
	iconTrash       = '\uF78B' // trash3
	iconSearch      = '\uF52A' // search
	iconSort        = '\uF127' // arrow-down-up
	iconEye         = '\uF341' // eye
	iconExternal    = '\uF1C5' // box-arrow-up-right
	iconCheckCircle = '\uF26B' // check-circle
	iconRss         = '\uF522' // rss
	iconGithub      = '\uF3ED' // github
)

// iconText renders one icon-font glyph at the given size and color.
func iconText(r rune, size float32, color s.Color) ui.Element {
	return ui.Text(string(r)).Style(s.Of(
		s.Font(assets.IconFontFamily), s.FontSize(size), s.TextColor(color),
	))
}

// iconTextColor renders one icon-font glyph at the given size in a color
// resolved at paint time, so it can follow theme and selection changes.
func iconTextColor(r rune, size float32, color func() s.Color) ui.Element {
	return ui.Text(string(r)).Style(s.Of(
		s.Font(assets.IconFontFamily), s.FontSize(size),
		s.Dynamic(func() s.Attr { return s.TextColor(color()) }),
	))
}

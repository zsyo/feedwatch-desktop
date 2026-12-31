package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appThemes returns the light and dark themes with a blue accent matching the
// application icon. InactiveAccent is cleared so the content keeps its color
// when the window loses focus, and Inverse stays on a surface tone so toasts
// read normally.
func appThemes() (light, dark *ui.Theme) {
	light = ui.LightTheme().WithAccent(s.Hex("#2563eb"))
	light.AccentHover, light.AccentPressed = s.Hex("#3b82f6"), s.Hex("#1d4ed8")
	light.Selection = s.RGBA(37, 99, 235, 0.12)
	light.InactiveAccent = s.Color{}
	light.Inverse, light.InverseText = light.Surface, light.Text
	light.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 10, ThumbWidth: 5, Radius: 2.5,
		Thumb:  s.RGBA(100, 116, 139, 0.28),
		Hover:  s.RGBA(100, 116, 139, 0.52),
		Active: s.RGBA(37, 99, 235, 0.65),
	}

	dark = ui.DarkTheme().WithAccent(s.Hex("#8ab6ff"))
	dark.AccentHover, dark.AccentPressed = s.Hex("#a3c8ff"), s.Hex("#5c9aff")
	dark.Selection = s.RGBA(96, 165, 250, 0.16)
	dark.InactiveAccent = s.Color{}
	dark.Inverse, dark.InverseText = dark.Surface, dark.Text
	dark.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 10, ThumbWidth: 5, Radius: 2.5,
		Thumb:  s.RGBA(148, 163, 184, 0.28),
		Hover:  s.RGBA(148, 163, 184, 0.52),
		Active: s.RGBA(96, 165, 250, 0.70),
	}
	return light, dark
}

// Shared style bundles give the whole app a consistent, modern look. Palette
// tokens make both themes work without per-widget branching.
var (
	rootStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	)

	titleBarStyle = s.Of(
		s.Width(s.Fill), s.Height(36), s.NoShrink(true), s.Align(s.Center),
		s.Background(s.LightDark(s.RGBA(246, 247, 249, 0.86), s.RGBA(28, 30, 35, 0.88))),
	)

	brandTitleStyle = s.Of(
		s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text),
	)

	dividerStyle = s.Of(
		s.Width(s.Fill), s.Height(1), s.NoShrink(true),
		s.Background(s.Palette.Border),
	)

	winBtnStyle = s.Of(
		s.Width(38), s.Height(28), s.Radius(7),
		s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	winBtnCloseStyle = s.Of(
		winBtnStyle,
		s.Hover(s.Background(s.Palette.Danger)),
		s.Hover(s.TextColor(s.Hex("#ffffff"))),
	)

	pageStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Palette.Background),
	)

	contentStyle = s.Of(
		s.Width(s.Fill), s.Grow(1),
		s.Padding(24, 28), s.Gap(20),
	)

	sidebarStyle = s.Of(
		s.Width(208), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(12, 12), s.Gap(4),
		s.Background(s.LightDark(s.RGBA(246, 247, 249, 0.76), s.RGBA(28, 30, 35, 0.82))),
	)

	sidebarBrandStyle = s.Of(
		s.Width(s.Fill), s.Gap(10), s.Align(s.Center),
		s.Padding(8, 10, 14), s.NoShrink(true),
	)

	navItemStyle = s.Of(
		s.Width(s.Fill), s.Height(40), s.Radius(10),
		s.Padding(0, 12), s.Gap(10), s.Align(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	navLabelStyle = s.Of(
		s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
	)

	navSectionStyle = s.Of(
		s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted),
		s.Padding(12, 10, 6), s.NoWrap(true),
	)

	cardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(18, 20),
		s.Gap(14),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.04)}),
	)

	headlineStyle = s.Of(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	subStyle      = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	sectionStyle  = s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))

	badgeStyle = s.Of(
		s.Padding(3, 9), s.Radius(999),
		s.FontSize(11), s.FontWeight(s.Medium),
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
	)

	unreadBtnStyle = s.Of(
		s.Padding(2, 8), s.Radius(6), s.FontSize(11), s.BorderWidth(0),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Hover(s.TextColor(s.Palette.Accent)),
	)

	newBadgeStyle = s.Of(
		s.Padding(3, 8), s.Radius(999),
		s.FontSize(11), s.FontWeight(s.Semibold),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.Background),
	)

	errorBadgeStyle = s.Of(
		s.Padding(3, 8), s.Radius(999),
		s.FontSize(11), s.FontWeight(s.Semibold),
		s.Background(s.LightDark(s.RGBA(220, 38, 38, 0.12), s.RGBA(239, 68, 68, 0.18))),
		s.TextColor(s.Palette.Danger),
	)

	subsListStyle = s.Of(
		s.Width(264), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(14), s.Gap(12),
		s.Background(s.LightDark(s.RGBA(248, 249, 251, 0.72), s.RGBA(33, 35, 40, 0.72))),
	)

	repoItemStyle = s.Of(
		s.Width(s.Fill), s.Padding(11, 12), s.Gap(5), s.Radius(12),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	iconBtnStyle = s.Of(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	releaseRowStyle = s.Of(
		s.Width(s.Fill), s.Gap(12), s.Align(s.Center),
		s.Padding(14, 16), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	sortOptionStyle = s.Of(
		s.Width(s.Fill), s.Padding(7, 9), s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	primaryBtn = s.Of(s.Radius(9))

	settingsSelectStyle   = s.Of(s.Width(200))
	settingsInputRowStyle = s.Of(s.Width(380), s.NoShrink(true), s.Gap(8), s.Align(s.Center))
)

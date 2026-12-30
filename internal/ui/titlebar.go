package ui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// customTitleBar draws the window caption and its controls in the view so the
// chrome matches the rest of the interface. The drag region stays separate
// from the buttons so pressing a button never starts a window drag.
func customTitleBar(win *mygo.Window, pageTitle func() string) {
	maximized := ui.NewSignal(win != nil && win.IsMaximized())
	if win != nil {
		offMax := win.OnMaximize(func() { maximized.Set(true) })
		offUnmax := win.OnUnmaximize(func() { maximized.Set(false) })
		ui.OnCleanup(func() {
			offMax()
			offUnmax()
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Row().Style(titleBarStyle).Children(func() {
			ui.Row().Style(s.Of(
				s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Gap(9),
				s.Padding(0, 0, 0, 16),
			)).DragWindow().Children(func() {
				ui.Icon(svgBrand).Style(s.Size(18, 18), s.TextColor(s.Palette.Accent))
				ui.Text("FeedWatch").Style(brandTitleStyle)
				ui.Text("/").Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
				ui.Text(pageTitle).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted)))
			})
			ui.Row().Style(s.Of(s.Height(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Padding(0, 8, 0, 0))).Children(func() {
				titleBarButton(func() *ui.SVG { return svgWinMinimize }, "最小化", winBtnStyle, false, func() {
					if win != nil {
						win.Minimize()
					}
				})
				titleBarButton(func() *ui.SVG {
					if maximized.Get() {
						return svgWinRestore
					}
					return svgWinMaximize
				}, "最大化或还原", winBtnStyle, true, func() {
					if win == nil {
						return
					}
					if maximized.Get() {
						win.Unmaximize()
					} else {
						win.Maximize()
					}
				})
				titleBarButton(func() *ui.SVG { return svgWinClose }, "关闭", winBtnCloseStyle, false, func() {
					if win != nil {
						win.Close()
					}
				})
			})
		})
		ui.Row().Style(dividerStyle)
	})
}

func titleBarButton(icon func() *ui.SVG, tip string, style s.Attr, maximizeTarget bool, onClick func()) {
	btn := ui.Row().Style(style).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Size(15, 15), s.TextColor(s.Palette.TextMuted))
	})
	if maximizeTarget {
		// Enables Windows 11 snap layouts over the custom maximize control.
		btn.MaximizeButton()
	}
}

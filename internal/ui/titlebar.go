package ui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/resources/data/locales"
)

// customTitleBar draws the window caption and its controls in the view so the
// chrome matches the rest of the interface. The drag region stays separate
// from the buttons so pressing a button never starts a window drag. win is a
// getter because the view is built while NewWindow is still creating the
// window; by the time the view runs, it returns the live window.
func customTitleBar(win func() *mygo.Window, pageTitle func() string, appIcon *ui.Bitmap) {
	currentWindow := func() *mygo.Window {
		if win == nil {
			return nil
		}
		return win()
	}
	w := currentWindow()
	maximized := ui.NewSignal(w != nil && w.IsMaximized())
	if w != nil {
		offMax := w.OnMaximize(func() { maximized.Set(true) })
		offUnmax := w.OnUnmaximize(func() { maximized.Set(false) })
		ui.OnCleanup(func() {
			offMax()
			offUnmax()
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Row().Style(titleBarStyle).Children(func() {
			ui.Row().Style(s.Of(
				s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(0, 0, 0, 14),
			)).DragWindow().Children(func() {
				ui.Image(appIcon).Style(s.Size(18, 18))
				ui.Text("FeedWatch").Style(brandTitleStyle)
				ui.Text("/").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
				ui.Text(pageTitle).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted)))
			})
			ui.Row().Style(s.Of(s.Height(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Padding(0, 6, 0, 0))).Children(func() {
				titleBarButton(func() *ui.SVG { return svgWinMinimize }, locales.TitleMinimize(), winBtnStyle, false, func() {
					if w := currentWindow(); w != nil {
						w.Minimize()
					}
				})
				titleBarButton(func() *ui.SVG {
					if maximized.Get() {
						return svgWinRestore
					}
					return svgWinMaximize
				}, locales.TitleMaximizeRestore(), winBtnStyle, true, func() {
					w := currentWindow()
					if w == nil {
						return
					}
					if maximized.Get() {
						w.Unmaximize()
					} else {
						w.Maximize()
					}
				})
				titleBarButton(func() *ui.SVG { return svgWinClose }, locales.CommonClose(), winBtnCloseStyle, false, func() {
					if w := currentWindow(); w != nil {
						w.Close()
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
		ui.Icon(icon).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted))
	})
	if maximizeTarget {
		// Enables Windows 11 snap layouts over the custom maximize control.
		btn.MaximizeButton()
	}
}

package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/resources/locales"
)

const (
	trayMenuWidth           = 212
	trayMenuItemHeight      = 32
	trayMenuSeparatorHeight = 9
	trayMenuEdge            = 4
	trayMenuGap             = 8
	trayMenuReopenGuard     = 500 * time.Millisecond
)

var (
	trayMenuRootStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.Padding(trayMenuEdge), s.Gap(0),
	)
	trayMenuRowStyle = s.Of(
		s.Width(s.Fill), s.Height(trayMenuItemHeight), s.Align(s.Center),
		s.Gap(8), s.Padding(0, 10), s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	trayMenuCheckRowStyle = s.Of(
		trayMenuRowStyle, s.Padding(0, 10, 0, 24),
	)
	trayMenuTextStyle = s.Of(
		s.FontSize(13), s.TextColor(s.Palette.Text), s.NoWrap(true),
	)
	trayMenuMarkStyle = s.Of(
		s.Width(16), s.NoShrink(true), s.FontSize(13),
		s.TextColor(s.Palette.Accent), s.NoWrap(true),
	)
	trayMenuChevronStyle = s.Of(
		s.Width(14), s.NoShrink(true), s.FontSize(13),
		s.TextColor(s.Palette.TextMuted), s.NoWrap(true),
	)
	trayMenuSeparatorStyle = s.Of(
		s.Width(s.Fill), s.Height(trayMenuSeparatorHeight),
		s.Align(s.Center), s.Padding(4, 0),
	)
	trayMenuSeparatorLine = s.Of(
		s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border),
	)
)

// TrayMenuActions are the actions the tray menu invokes.
type TrayMenuActions struct {
	Show         func()
	CheckNow     func()
	OpenLog      func()
	ShowSettings func()
	Quit         func()
}

// TrayMenuOptions wires the tray menu to the app state and actions.
type TrayMenuOptions struct {
	NotifyCardEnabled  func() bool
	NotifySoundEnabled func() bool
	SetNotifyCard      func(bool) error
	SetNotifySound     func(bool) error
	OnError            func(error)
	Actions            TrayMenuActions
}

// TrayMenu is a frameless popup window shown next to the tray icon. Unlike a
// native tray menu it stays open while its checkboxes are toggled and keeps
// the position captured when it was opened from the tray icon.
type TrayMenu struct {
	window *mygo.Window
	opts   TrayMenuOptions

	card       *ui.Signal[bool]
	sound      *ui.Signal[bool]
	notifyOpen *ui.Signal[bool]
	locale     *ui.Signal[int]

	mu         sync.Mutex
	anchor     mygo.Rectangle
	lastHidden time.Time
}

// NewTrayMenu creates the hidden tray menu window.
func NewTrayMenu(opts TrayMenuOptions) *TrayMenu {
	m := &TrayMenu{
		opts:       opts,
		card:       ui.NewSignal(false),
		sound:      ui.NewSignal(false),
		notifyOpen: ui.NewSignal(false),
		locale:     ui.NewSignal(0),
	}
	m.window = mygo.NewWindow(mygo.WindowOptions{
		Title:         "FeedWatch",
		Width:         trayMenuWidth,
		Height:        m.height(),
		Hidden:        true,
		Frameless:     true,
		CornerRadius:  8,
		DisableResize: true,
		// DisableMove must stay false: mygo adds SWP_NOMOVE to every
		// WM_WINDOWPOSCHANGING, which also blocks SetBounds and leaves the
		// window at the origin. A frameless window has no title bar to drag.
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		Content:           ui.View(m.view()),
	})
	m.window.OnBlur(func() { m.hide() })
	m.window.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		e.PreventDefault()
		m.hide()
	})
	return m
}

// ReloadLocale refreshes the menu labels after a language change.
func (m *TrayMenu) ReloadLocale() {
	if m == nil {
		return
	}
	mygo.RunOnMain(func() { m.locale.Set(m.locale.Peek() + 1) })
}

// Toggle shows the menu at anchor, or hides it when it is already open or was
// just dismissed by the same tray click. clickedAt is when the click happened,
// before any single-click delay.
func (m *TrayMenu) Toggle(anchor mygo.Rectangle, clickedAt time.Time) {
	if m == nil || m.window == nil {
		return
	}
	mygo.RunOnMain(func() { m.toggle(anchor, clickedAt) })
}

func (m *TrayMenu) toggle(anchor mygo.Rectangle, clickedAt time.Time) {
	m.mu.Lock()
	lastHidden := m.lastHidden
	m.mu.Unlock()
	if m.window.IsVisible() {
		m.hide()
		return
	}
	if !lastHidden.IsZero() && !lastHidden.Before(clickedAt.Add(-trayMenuReopenGuard)) {
		return
	}
	m.refresh()
	m.mu.Lock()
	m.anchor = anchor
	m.mu.Unlock()
	m.notifyOpen.Set(false)
	m.layout()
	m.window.Show()
	m.window.Focus()
}

func (m *TrayMenu) refresh() {
	if m.opts.NotifyCardEnabled != nil {
		m.card.Set(m.opts.NotifyCardEnabled())
	}
	if m.opts.NotifySoundEnabled != nil {
		m.sound.Set(m.opts.NotifySoundEnabled())
	}
}

func (m *TrayMenu) hide() {
	m.mu.Lock()
	m.lastHidden = time.Now()
	m.mu.Unlock()
	if m.window != nil {
		m.window.Hide()
	}
}

func (m *TrayMenu) invoke(fn func()) {
	m.hide()
	if fn != nil {
		fn()
	}
}

func (m *TrayMenu) height() int {
	items := 6
	if m.notifyOpen.Peek() {
		items += 2
	}
	return items*trayMenuItemHeight + 3*trayMenuSeparatorHeight + 2*trayMenuEdge
}

func (m *TrayMenu) layout() {
	m.mu.Lock()
	anchor := m.anchor
	m.mu.Unlock()
	h := m.height()
	x, y := trayMenuPosition(anchor, trayMenuWidth, h)
	m.window.SetBounds(mygo.Rectangle{X: x, Y: y, Width: trayMenuWidth, Height: h})
}

// trayMenuPosition places the menu next to anchor in the work area of the
// display nearest to it, flipping above the anchor when there is no room
// below, as Windows places menus near the bottom taskbar.
func trayMenuPosition(anchor mygo.Rectangle, width, height int) (int, int) {
	center := mygo.Point{
		X: anchor.X + anchor.Width/2,
		Y: anchor.Y + anchor.Height/2,
	}
	area := mygo.Screen.DisplayNearestPoint(center).WorkArea
	return trayMenuPositionIn(anchor, area, width, height)
}

func trayMenuPositionIn(anchor, area mygo.Rectangle, width, height int) (int, int) {
	centerX := anchor.X + anchor.Width/2
	x := centerX - width/2
	if x+width > area.X+area.Width {
		x = area.X + area.Width - width
	}
	if x < area.X {
		x = area.X
	}
	bottom := area.Y + area.Height
	below := anchor.Y + anchor.Height + trayMenuGap
	if below+height <= bottom {
		return x, max(below, area.Y)
	}
	edge := min(anchor.Y, bottom)
	y := edge - trayMenuGap - height
	if y+height > bottom {
		y = bottom - height
	}
	if y < area.Y {
		y = area.Y
	}
	return x, y
}

func (m *TrayMenu) view() func() {
	label := func(fn func() string) func() string {
		return func() string {
			_ = m.locale.Get()
			return fn()
		}
	}
	row := func(text func() string, trailing func() string, onClick func()) {
		ui.Row().Style(trayMenuRowStyle).OnClick(onClick).Children(func() {
			ui.Text(text).Style(s.Of(trayMenuTextStyle, s.Grow(1)))
			if trailing != nil {
				ui.Text(trailing).Style(trayMenuChevronStyle)
			}
		})
	}
	separator := func() {
		ui.Row().Style(trayMenuSeparatorStyle).Children(func() {
			ui.Box().Style(trayMenuSeparatorLine)
		})
	}
	checkRow := func(sig *ui.Signal[bool], text func() string, set func(bool) error) {
		ui.Row().Style(trayMenuCheckRowStyle).OnClick(func() {
			next := !sig.Peek()
			sig.Set(next)
			if set == nil {
				return
			}
			if err := set(next); err != nil {
				sig.Set(!next)
				if m.opts.OnError != nil {
					m.opts.OnError(err)
				}
			}
		}).Children(func() {
			ui.Text(func() string {
				if sig.Get() {
					return "✓"
				}
				return ""
			}).Style(trayMenuMarkStyle)
			ui.Text(text).Style(trayMenuTextStyle)
		})
	}
	return func() {
		ctx := ui.Current()
		ctx.SetThemes(appThemes())
		ctx.Root().Style(s.Background(s.Palette.Surface))
		ui.Shortcut(0, ui.KeyEscape, func() { m.hide() })
		ui.Column().Style(trayMenuRootStyle).Children(func() {
			row(label(func() string { return locales.TrayShow() }), nil, func() {
				m.invoke(m.opts.Actions.Show)
			})
			separator()
			row(label(func() string { return locales.TrayCheckNow() }), nil, func() {
				m.invoke(m.opts.Actions.CheckNow)
			})
			row(
				label(func() string { return locales.TrayNotify() }),
				func() string {
					if m.notifyOpen.Get() {
						return "▾"
					}
					return "›"
				},
				func() {
					m.notifyOpen.Set(!m.notifyOpen.Peek())
					m.layout()
				},
			)
			ui.Show(func() bool { return m.notifyOpen.Get() }, func() {
				checkRow(m.card, label(func() string { return locales.SettingsNotifyCardTitle() }), m.opts.SetNotifyCard)
				checkRow(m.sound, label(func() string { return locales.SettingsNotifySoundTitle() }), m.opts.SetNotifySound)
			})
			separator()
			row(label(func() string { return locales.TrayLog() }), nil, func() {
				m.invoke(m.opts.Actions.OpenLog)
			})
			row(label(func() string { return locales.TraySettings() }), nil, func() {
				m.invoke(m.opts.Actions.ShowSettings)
			})
			separator()
			row(label(func() string { return locales.TrayQuit() }), nil, func() {
				m.invoke(m.opts.Actions.Quit)
			})
		})
	}
}

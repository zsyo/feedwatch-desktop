package app

import (
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"feedwatch/internal/assets"
	desktopui "feedwatch/internal/ui"
	"feedwatch/resources/locales"
)

// trayDoubleClickInterval is the window in which two primary clicks count as
// a double click on the tray icon.
const trayDoubleClickInterval = 500 * time.Millisecond

// Tray is the app's system tray icon and its unread presentation state.
type Tray struct {
	native *mygo.Tray
	log    *slog.Logger
	mu     sync.Mutex
	unread bool
}

// SetUnread switches between the normal icon and the icon with an unread dot.
func (t *Tray) SetUnread(unread bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.unread == unread {
		return
	}
	icon := assets.TrayIcon()
	if unread {
		generated, err := assets.TrayUnreadIcon()
		if err != nil {
			t.log.Error("generate unread tray icon", "err", err)
			return
		}
		icon = generated
	}
	if err := t.native.SetIcon(icon, false); err != nil {
		t.log.Error("set tray unread state", "unread", unread, "err", err)
		return
	}
	t.unread = unread
}

// TrayActions are the callbacks the tray menu invokes.
type TrayActions struct {
	Show         func()
	OpenLog      func()
	ShowSettings func()
	Quit         func()
}

// SetupTray creates the system tray icon and menu. The menu is rebuilt on
// every popup so its labels and check marks follow the current language and
// notification settings.
func SetupTray(a *App, log *slog.Logger, actions TrayActions) *Tray {
	if log == nil {
		log = slog.Default()
	}

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:   "feedwatch",
		Icon: assets.TrayIcon(),
		// The icon is full color, not a monochrome template for macOS to tint.
		IconIsTemplate: false,
		ToolTip:        locales.TrayTooltip(),
		// No menu here: a tray menu consumes the primary click on some
		// platforms, which would hide double clicks from OnClick. The
		// handlers below open the menu on single and right clicks.
	})
	if err != nil {
		log.Error("create tray icon failed", "err", err)
		return nil
	}

	var mu sync.Mutex
	var lastClick time.Time
	var timer *time.Timer
	var generation uint64
	var pending bool

	captureAnchor := func() mygo.Rectangle {
		// Anchor to the pointer: Shell_NotifyIconGetRect reports the icon's
		// position inconsistently when it lives in the notification overflow
		// drawer, while the pointer is exactly where the user clicked.
		p := mygo.Screen.CursorScreenPoint()
		return mygo.Rectangle{X: p.X, Y: p.Y}
	}
	trayMenu := desktopui.NewTrayMenu(desktopui.TrayMenuOptions{
		NotifyCardEnabled:  func() bool { return a.Config().Notify.CardEnabled },
		NotifySoundEnabled: func() bool { return a.Config().Notify.SoundEnabled },
		SetNotifyCard: func(enabled bool) error {
			err := a.SetNotifyCardEnabled(enabled)
			if err != nil {
				log.Error("toggle notify card from tray failed", "err", err)
			}
			return err
		},
		SetNotifySound: func(enabled bool) error {
			err := a.SetNotifySoundEnabled(enabled)
			if err != nil {
				log.Error("toggle notify sound from tray failed", "err", err)
			}
			return err
		},
		Actions: desktopui.TrayMenuActions{
			Show:         actions.Show,
			CheckNow:     a.CheckNow,
			OpenLog:      actions.OpenLog,
			ShowSettings: actions.ShowSettings,
			Quit:         actions.Quit,
		},
	})
	mygo.App.OnLocaleChanged(func(string) {
		tray.SetToolTip(locales.TrayTooltip())
		trayMenu.ReloadLocale()
	})
	cancelSingleClick := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
		pending = false
		generation++
	}

	tray.OnClick(func() {
		clickedAt := time.Now()
		anchor := captureAnchor()
		now := clickedAt
		mu.Lock()
		double := pending && now.Sub(lastClick) <= trayDoubleClickInterval
		if double {
			cancelSingleClick()
			mu.Unlock()
			actions.Show()
			return
		}
		cancelSingleClick()
		clickGeneration := generation
		pending = true
		lastClick = now
		timer = time.AfterFunc(trayDoubleClickInterval, func() {
			mu.Lock()
			if !pending || generation != clickGeneration {
				mu.Unlock()
				return
			}
			pending = false
			mu.Unlock()
			trayMenu.Toggle(anchor, clickedAt)
		})
		mu.Unlock()
	})
	tray.OnRightClick(func() {
		clickedAt := time.Now()
		anchor := captureAnchor()
		mu.Lock()
		cancelSingleClick()
		mu.Unlock()
		trayMenu.Toggle(anchor, clickedAt)
	})
	return &Tray{native: tray, log: log}
}

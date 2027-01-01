package app

import (
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"feedwatch/internal/assets"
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
	var popMenu func()

	menu := func() *mygo.Menu {
		cfg := a.Config()
		// Native tray menus close on every choice. Checkbox items reopen the
		// menu after toggling, keeping it at the taskbar icon so both
		// notification switches can be adjusted in one session, as NetOwl
		// does with its silent-mode submenu.
		toggleCard := func(*mygo.MenuItem, *mygo.Window) {
			if err := a.SetNotifyCardEnabled(!a.Config().Notify.CardEnabled); err != nil {
				log.Error("toggle notify card from tray failed", "err", err)
			}
			popMenu()
		}
		toggleSound := func(*mygo.MenuItem, *mygo.Window) {
			if err := a.SetNotifySoundEnabled(!a.Config().Notify.SoundEnabled); err != nil {
				log.Error("toggle notify sound from tray failed", "err", err)
			}
			popMenu()
		}
		return mygo.NewMenu([]*mygo.MenuItem{
			{Label: locales.TrayShow(), Click: func(*mygo.MenuItem, *mygo.Window) { actions.Show() }},
			mygo.Separator(),
			{Label: locales.TrayCheckNow(), Click: func(*mygo.MenuItem, *mygo.Window) { a.CheckNow() }},
			{Label: locales.TrayNotify(), Submenu: []*mygo.MenuItem{
				{ID: "notify-card", Label: locales.SettingsNotifyCardTitle(), Type: mygo.MenuItemCheckbox, Checked: cfg.Notify.CardEnabled, Click: toggleCard},
				{ID: "notify-sound", Label: locales.SettingsNotifySoundTitle(), Type: mygo.MenuItemCheckbox, Checked: cfg.Notify.SoundEnabled, Click: toggleSound},
			}},
			mygo.Separator(),
			{Label: locales.TrayLog(), Click: func(*mygo.MenuItem, *mygo.Window) { actions.OpenLog() }},
			{Label: locales.TraySettings(), Click: func(*mygo.MenuItem, *mygo.Window) { actions.ShowSettings() }},
			mygo.Separator(),
			{Label: locales.TrayQuit(), Click: func(*mygo.MenuItem, *mygo.Window) { actions.Quit() }},
		})
	}
	popMenu = func() {
		// mygo's menubar-native example installs the menu only for the
		// popup, so primary clicks keep reaching OnClick afterwards.
		tray.SetMenu(menu())
		tray.PopUpMenu()
		tray.SetMenu(nil)
	}
	mygo.App.OnLocaleChanged(func(string) {
		tray.SetToolTip(locales.TrayTooltip())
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
		now := time.Now()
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
			popMenu()
		})
		mu.Unlock()
	})
	tray.OnRightClick(func() {
		mu.Lock()
		cancelSingleClick()
		mu.Unlock()
		popMenu()
	})
	return &Tray{native: tray, log: log}
}

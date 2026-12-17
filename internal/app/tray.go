package app

import (
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"feedwatch/internal/assets"
)

// trayDoubleClickInterval is the window in which two primary clicks count as
// a double click on the tray icon.
const trayDoubleClickInterval = 500 * time.Millisecond

// SetupTray creates the system tray icon and menu. show brings the main
// window forward, check triggers a one-off poll, quit exits the app.
func SetupTray(log *slog.Logger, show, check func(), quit func()) {
	if log == nil {
		log = slog.Default()
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
		{Label: "立即检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { check() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:   "feedwatch",
		Icon: assets.TrayIcon(),
		// The icon is full color, not a monochrome template for macOS to tint.
		IconIsTemplate: false,
		ToolTip:        "FeedWatch - 监听 GitHub Releases",
		// No menu here: a tray menu consumes the primary click on some
		// platforms, which would hide double clicks from OnClick. The
		// handlers below open the menu on single and right clicks.
	})
	if err != nil {
		log.Error("create tray icon failed", "err", err)
		return
	}

	var mu sync.Mutex
	var lastClick time.Time
	var timer *time.Timer
	var generation uint64
	var pending bool

	popMenu := func() {
		// mygo's menubar-native example installs the menu only for the
		// popup, so primary clicks keep reaching OnClick afterwards.
		tray.SetMenu(menu)
		tray.PopUpMenu()
		tray.SetMenu(nil)
	}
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
			show()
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
}

package app

import (
	"log"

	"github.com/egoist/mygo"

	"feedwatch/internal/assets"
)

// SetupTray creates the system tray icon and menu. show brings the main
// window forward, check triggers a one-off poll, quit exits the app.
func SetupTray(show, check func(), quit func()) {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:   "feedwatch",
		Icon: assets.TrayIcon(),
		// The icon is full color, not a monochrome template for macOS to tint.
		IconIsTemplate: false,
		ToolTip:        "FeedWatch - 监听 GitHub Releases",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
			{Label: "立即检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { check() }},
			mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quit() }},
		}),
	})
	if err != nil {
		log.Println("tray:", err)
		return
	}
	_ = tray
}

package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"

	"github.com/egoist/mygo"
)

// SetupTray creates the system tray icon and menu. show brings the main
// window forward, check triggers a one-off poll, quit exits the app.
func SetupTray(show, check func(), quit func()) {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "feedwatch",
		Icon:           trayIcon(),
		IconIsTemplate: true,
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

// trayIcon draws a 32x32 template image: a filled ring with a dot, which the
// system tints for the current appearance. Kept in code so no binary asset is
// needed.
func trayIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	for y := range 32 {
		for x := range 32 {
			dx, dy := x-16, y-16
			d2 := dx*dx + dy*dy
			// A 12px ring with a 5px hole reads as a "watch" at tray size.
			if d2 <= 13*13 && d2 >= 8*8 {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	// Center dot.
	for y := range 32 {
		for x := range 32 {
			dx, dy := x-16, y-16
			if dx*dx+dy*dy <= 4*4 {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// FeedWatch is a desktop app that watches GitHub repository releases and
// shows a self-drawn notification bubble in the bottom-right corner when a new
// version appears. It uses mygo's native UI, with no webview.
package main

import (
	"log"

	"github.com/egoist/mygo"

	"feedwatch/internal/app"
	"feedwatch/internal/storage"
	desktopui "feedwatch/internal/ui"
)

// quitting is set when the app is really exiting, so closing the main window
// hides it to the tray during normal use but lets App.Quit shut down cleanly.
var quitting bool

func main() {
	st, err := storage.Open()
	if err != nil {
		log.Fatalf("feedwatch: open storage: %v", err)
	}
	defer st.Close()
	log.Printf("feedwatch: data file: %s", st.Path())

	a, err := app.New(st, nil, nil)
	if err != nil {
		log.Fatalf("feedwatch: init app: %v", err)
	}

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })

	mygo.App.WhenReady(func() {
		var win *mygo.Window

		showWindow := func() {
			if win == nil || win.IsDestroyed() {
				win = desktopui.NewMainWindow(a, a.Config())
				win.OnClose(func(e *mygo.CloseEvent) {
					if !quitting {
						e.PreventDefault()
						win.Hide()
					}
				})
			}
			win.Show()
			win.Focus()
		}

		// The bubble manager calls showWindow when a bubble is clicked. Its
		// Show method becomes the notifier's presentation callback.
		bubbles := desktopui.NewBubbleManager(showWindow)
		a.SetShow(bubbles.Show)

		app.SetupTray(showWindow, a.CheckNow, func() { mygo.App.Quit() })

		showWindow()
		a.Start()
	})

	// Keep the process alive in the tray when the main window is closed.
	mygo.App.OnWindowAllClosed(func() {})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	a.Stop()
}

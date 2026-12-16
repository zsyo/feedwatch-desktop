// FeedWatch is a desktop app that watches GitHub repository releases and
// shows a self-drawn notification deck when a new version appears, anchored
// according to the platform and desktop environment. It uses mygo's native UI,
// with no webview.
package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"feedwatch/internal/app"
	"feedwatch/internal/assets"
	"feedwatch/internal/storage"
	desktopui "feedwatch/internal/ui"
)

// quitting is set when the app is really exiting, so closing the main window
// hides it to the tray during normal use but lets App.Quit shut down cleanly.
var quitting bool

// showWindow is installed in WhenReady and shows the main window from
// tray actions, notification cards and later launches.
var showWindow func()

func main() {
	// Take the single instance lock before touching storage or logs: a later
	// launch forwards its command line to this instance and exits right away.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// OnSecondInstance runs on the main thread once the app is ready, but a
	// launch arriving during startup can be queued before showWindow is
	// installed in WhenReady. Schedule the reveal once more so it always runs
	// after the first window setup.
	mygo.App.OnSecondInstance(func([]string, string) {
		mygo.App.WhenReady(func() { showWindow() })
	})

	exeDir, err := storage.ExeDir()
	if err != nil {
		log.Fatalf("feedwatch: locate app directory: %v", err)
	}
	// mygo writes crash.log to PathLogs at the very start of App.Run, so the
	// override must be set before Run. Keep every app-owned file under the
	// installation directory instead of %APPDATA%. An overridden path is not
	// created by mygo, so create it here.
	logsDir := filepath.Join(exeDir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		log.Fatalf("feedwatch: create logs dir: %v", err)
	}
	mygo.App.SetPath(mygo.PathLogs, logsDir)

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
		// The icon font must be registered before any view renders glyphs.
		if err := assets.RegisterIconFont(); err != nil {
			log.Printf("feedwatch: register icon font: %v", err)
		}

		var win *desktopui.MainWindow

		showWindow = func() {
			if win == nil || win.IsDestroyed() {
				win = desktopui.NewMainWindow(a, a.Config())
				win.OnClose(func(e *mygo.CloseEvent) {
					if !quitting {
						e.PreventDefault()
						win.Hide()
					}
				})
			}
			win.Restore()
			win.Show()
			win.Focus()
		}

		// The bubble manager calls openFeed when a card is viewed. Its Show
		// method becomes the notifier's presentation callback.
		openFeed := func(feed string) {
			showWindow()
			win.SelectFeed(feed)
		}
		bubbles := desktopui.NewBubbleManager(openFeed, func() time.Duration {
			return a.Config().Notify.Duration.D()
		})
		a.SetShow(bubbles.Show)

		app.SetupTray(showWindow, a.CheckNow, func() { mygo.App.Quit() })

		// A launch caused by the login item starts in the tray without showing
		// the main window; manual launches still open it.
		if !mygo.App.WasOpenedAtLogin() {
			showWindow()
		}
		a.Start()
	})

	// Keep the process alive in the tray when the main window is closed.
	mygo.App.OnWindowAllClosed(func() {})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	a.Stop()
}

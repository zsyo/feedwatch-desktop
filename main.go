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
	"feedwatch/internal/localepack"
	"feedwatch/internal/logging"
	"feedwatch/internal/storage"
	desktopui "feedwatch/internal/ui"
	_ "feedwatch/resources/locales"
)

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
	// Keep mygo-managed per-user files, such as the chosen language, under
	// the installation directory as well.
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(exeDir, "data"))

	st, err := storage.Open()
	if err != nil {
		log.Fatalf("feedwatch: open storage: %v", err)
	}
	defer st.Close()

	// Load the persisted switch and level before creating the file log, so a
	// disabled logger never writes a startup line before it is reconfigured.
	cfg, err := st.LoadConfig()
	if err != nil {
		log.Fatalf("feedwatch: load config: %v", err)
	}
	logger, err := logging.New(logsDir, cfg.Log.Enabled, cfg.Log.Level)
	if err != nil {
		log.Fatalf("feedwatch: init file log: %v", err)
	}
	defer func() {
		if err := logger.Close(); err != nil {
			log.Printf("feedwatch: close file log: %v", err)
		}
	}()
	logf := logger.Slog()
	logf.Info("app starting", "data_file", st.Path(), "logs_dir", logsDir)

	a, err := app.New(st, nil, logf)
	if err != nil {
		logf.Error("init app failed", "err", err)
		log.Fatalf("feedwatch: init app: %v", err)
	}
	a.SetLogManager(logger)
	mygo.App.SetWindowStateStore(st)

	mygo.App.WhenReady(func() {
		// External language files live beside the executable in locales,
		// never in the source tree. Under go run the executable directory is
		// a temporary build directory, so its files do not pollute the
		// repository.
		pack := localepack.New(filepath.Join(exeDir, "locales"))
		a.SetLocalePack(pack)
		resDir, err := mygo.App.Path(mygo.PathResources)
		if err != nil {
			logf.Error("locate resources directory failed", "err", err)
		} else if err := pack.EnsureTemplate(filepath.Join(resDir, "locales")); err != nil {
			logf.Error("prepare language template failed", "err", err)
		}
		if _, err := a.ReloadLocales(); err != nil {
			logf.Error("load external language files failed", "err", err)
		}

		var win *desktopui.MainWindow
		showWindow = func() {
			if win == nil || win.IsDestroyed() {
				win = desktopui.NewMainWindow(a, a.Config())
				win.OnClose(func(e *mygo.CloseEvent) {
					// mygo beta.20's installer sends WM_ENDSESSION with
					// ENDSESSION_CLOSEAPP to the app window even when all
					// windows are hidden to the tray, with e.Quitting set and
					// PreventDefault ignored. A normal close hides instead.
					if e.Quitting {
						return
					}
					e.PreventDefault()
					win.Hide()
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
		bubbles.SetLogger(logf)
		bubbles.SetRead(func(feed, url string) {
			if err := a.MarkNotificationRead(feed, url); err != nil {
				logf.Error("mark notification release read failed", "feed", feed, "url", url, "err", err)
			}
		})
		native := desktopui.NewNativeNotifier(openFeed)
		native.SetLogger(logf)
		a.SetShow(bubbles.Show)
		a.SetNativeShow(native.Show)

		openLogWindow := func() { desktopui.OpenLogWindow(a.LogFilePath()) }
		showSettingsWindow := func() {
			showWindow()
			win.ShowSettings()
		}
		tray := app.SetupTray(a, logf, app.TrayActions{
			Show:         showWindow,
			OpenLog:      openLogWindow,
			ShowSettings: showSettingsWindow,
			Quit:         func() { mygo.App.Quit() },
		})
		if tray != nil {
			tray.SetUnread(a.HasUnread())
			a.OnUnreadChange(func() { tray.SetUnread(a.HasUnread()) })
		}

		// A launch caused by the login item starts in the tray without showing
		// the main window; manual launches still open it.
		if !mygo.App.WasOpenedAtLogin() {
			showWindow()
		}
		a.Start()
	})

	// Keep the process alive in the tray when the main window is closed.
	mygo.App.OnWindowAllClosed(func() {})

	runErr := mygo.App.Run()
	a.Stop()
	if runErr != nil {
		logf.Error("app run failed", "err", runErr)
		_ = logger.Close()
		_ = st.Close()
		log.Fatal(runErr)
	}
	logf.Info("app stopped")
}

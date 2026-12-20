// Package assets holds the app's embedded files so no external files are
// needed at runtime.
package assets

import _ "embed"

//go:embed feedwatch.png
var windowPNG []byte

//go:embed tray.png
var trayPNG []byte

//go:embed notification.wav
var notificationWAV []byte

// WindowIcon is the PNG for the window title bar and taskbar button.
func WindowIcon() []byte { return windowPNG }

// TrayIcon is the PNG for the system tray.
func TrayIcon() []byte { return trayPNG }

// NotificationWAV is the sound played for new releases.
func NotificationWAV() []byte { return notificationWAV }

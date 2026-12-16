// Package assets holds the app icons embedded in the binary so no external
// files are needed at runtime.
package assets

import _ "embed"

//go:embed feedwatch.png
var windowPNG []byte

//go:embed tray.png
var trayPNG []byte

// WindowIcon is the PNG for the window title bar and taskbar button.
func WindowIcon() []byte { return windowPNG }

// TrayIcon is the PNG for the system tray.
func TrayIcon() []byte { return trayPNG }

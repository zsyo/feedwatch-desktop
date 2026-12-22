// Package assets holds the app's embedded files so no external files are
// needed at runtime.
package assets

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"
)

//go:embed feedwatch.png
var windowPNG []byte

//go:embed tray.png
var trayPNG []byte

//go:embed notification.wav
var notificationWAV []byte

var (
	trayUnreadOnce sync.Once
	trayUnreadPNG  []byte
	trayUnreadErr  error
)

// WindowIcon is the PNG for the window title bar and taskbar button.
func WindowIcon() []byte { return windowPNG }

// TrayIcon is the PNG for the system tray.
func TrayIcon() []byte { return trayPNG }

// NotificationWAV is the sound played for new releases.
func NotificationWAV() []byte { return notificationWAV }

// TrayUnreadIcon returns the tray icon with an unread dot in its lower-right
// corner. It is generated once from the embedded tray icon.
func TrayUnreadIcon() ([]byte, error) {
	trayUnreadOnce.Do(func() {
		trayUnreadPNG, trayUnreadErr = makeTrayUnreadIcon()
	})
	return trayUnreadPNG, trayUnreadErr
}

func makeTrayUnreadIcon() ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(trayPNG))
	if err != nil {
		return nil, fmt.Errorf("assets: decode tray icon: %w", err)
	}
	bounds := src.Bounds()
	canvas, ok := src.(draw.Image)
	if !ok {
		canvas = image.NewRGBA(bounds)
		draw.Draw(canvas, bounds, src, bounds.Min, draw.Src)
	}
	cx := float64(bounds.Max.X) - 7
	cy := float64(bounds.Max.Y) - 7
	drawCircle(canvas, bounds, cx, cy, 6.5, color.RGBA{R: 10, G: 32, B: 18, A: 255})
	drawCircle(canvas, bounds, cx, cy, 5, color.RGBA{R: 48, G: 210, B: 96, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return nil, fmt.Errorf("assets: encode unread tray icon: %w", err)
	}
	return buf.Bytes(), nil
}

func drawCircle(dst draw.Image, bounds image.Rectangle, cx, cy, radius float64, c color.Color) {
	mask := image.NewAlpha(bounds)
	minX := max(bounds.Min.X, int(math.Floor(cx-radius-1)))
	maxX := min(bounds.Max.X-1, int(math.Ceil(cx+radius+1)))
	minY := max(bounds.Min.Y, int(math.Floor(cy-radius-1)))
	maxY := min(bounds.Max.Y-1, int(math.Ceil(cy+radius+1)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			coverage := (radius + 0.5 - d) * 255
			if coverage <= 0 {
				continue
			}
			if coverage > 255 {
				coverage = 255
			}
			mask.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(coverage))})
		}
	}
	draw.DrawMask(dst, bounds, image.NewUniform(c), image.Point{}, mask, bounds.Min, draw.Over)
}

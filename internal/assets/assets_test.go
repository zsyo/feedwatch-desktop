package assets

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTrayUnreadIcon(t *testing.T) {
	unread, err := TrayUnreadIcon()
	if err != nil {
		t.Fatalf("TrayUnreadIcon: %v", err)
	}
	if bytes.Equal(unread, TrayIcon()) {
		t.Fatal("unread icon is identical to the normal tray icon")
	}

	base, err := png.Decode(bytes.NewReader(TrayIcon()))
	if err != nil {
		t.Fatalf("decode base icon: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(unread))
	if err != nil {
		t.Fatalf("decode unread icon: %v", err)
	}
	if img.Bounds() != base.Bounds() {
		t.Fatalf("bounds = %v, want %v", img.Bounds(), base.Bounds())
	}

	x := img.Bounds().Max.X - 7
	y := img.Bounds().Max.Y - 7
	r, g, b, a := img.At(x, y).RGBA()
	if a != 0xffff || g <= r || g <= b {
		t.Fatalf("dot center = (%d, %d, %d, %d), want opaque green", r, g, b, a)
	}
}

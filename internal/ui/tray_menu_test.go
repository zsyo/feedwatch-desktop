package ui

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestTrayMenuPosition(t *testing.T) {
	area := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	const w, h = trayMenuWidth, 227
	tests := []struct {
		name   string
		anchor mygo.Rectangle
		wantX  int
		wantY  int
	}{
		{
			name:   "opens above from the icon's left edge",
			anchor: mygo.Rectangle{X: 500, Y: 500, Width: 32, Height: 32},
			wantX:  500,
			wantY:  500 - trayMenuGap - h,
		},
		{
			name:   "clamps at the right edge of the work area",
			anchor: mygo.Rectangle{X: 1850, Y: 950, Width: 24, Height: 24},
			wantX:  1920 - w,
			wantY:  950 - trayMenuGap - h,
		},
		{
			name:   "cursor point near the corner",
			anchor: mygo.Rectangle{X: 1900, Y: 1020},
			wantX:  1920 - w,
			wantY:  1020 - trayMenuGap - h,
		},
		{
			name:   "taskbar icon below the work area",
			anchor: mygo.Rectangle{X: 1800, Y: 1055, Width: 32, Height: 32},
			wantX:  1920 - w,
			wantY:  1040 - trayMenuGap - h,
		},
		{
			name:   "flips below when there is no room above",
			anchor: mygo.Rectangle{X: 500, Y: 50, Width: 32, Height: 32},
			wantX:  500,
			wantY:  50 + 32 + trayMenuGap,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := trayMenuPositionIn(tt.anchor, area, w, h)
			if x != tt.wantX || y != tt.wantY {
				t.Errorf("got (%d, %d), want (%d, %d)", x, y, tt.wantX, tt.wantY)
			}
		})
	}
}

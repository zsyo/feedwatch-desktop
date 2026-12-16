package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/notifier"
)

const (
	bubbleWidth  = 360
	bubbleHeight = 104
	bubbleMargin = 16
	bubbleGap    = 12
	bubbleLife   = 6 * time.Second
)

// BubbleManager creates and stacks self-drawn notification windows in the
// bottom-right of the primary display. It is safe to call Show from the
// watcher's background goroutine: mygo forwards window calls to the main
// thread.
type BubbleManager struct {
	mu      sync.Mutex
	windows []*mygo.Window
	onOpen  func()
}

// NewBubbleManager builds a manager. onOpen is called when the user clicks a
// bubble; it should bring the main window forward.
func NewBubbleManager(onOpen func()) *BubbleManager {
	return &BubbleManager{onOpen: onOpen}
}

// Show presents one notification bubble.
func (b *BubbleManager) Show(msg notifier.Message) {
	b.mu.Lock()
	slot := len(b.windows)
	b.mu.Unlock()

	// Position above the previously created bubble, anchored bottom-right of
	// the work area (which excludes the taskbar).
	d := mygo.Screen.PrimaryDisplay()
	wa := d.WorkArea
	x := wa.X + wa.Width - bubbleWidth - bubbleMargin
	y := wa.Y + wa.Height - bubbleMargin - bubbleHeight - slot*(bubbleHeight+bubbleGap)
	if x < wa.X {
		x = wa.X
	}
	if y < wa.Y {
		y = wa.Y
	}

	var win *mygo.Window
	view := NewBubbleView(msg, func() {
		if b.onOpen != nil {
			b.onOpen()
		}
		b.dismiss(win)
	})

	win = mygo.NewWindow(mygo.WindowOptions{
		Width:           bubbleWidth,
		Height:          bubbleHeight,
		Position:        &mygo.Point{X: x, Y: y},
		Frameless:       true,
		Transparent:     true,
		CornerRadius:    14,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableFocus:    true,
		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		Hidden:          true,
		Content:         ui.View(view),
	})

	b.mu.Lock()
	b.windows = append(b.windows, win)
	b.mu.Unlock()

	win.OnReadyToShow(win.ShowInactive)
	time.AfterFunc(bubbleLife, func() { b.dismiss(win) })
}

// dismiss closes a bubble and removes it from the stack.
func (b *BubbleManager) dismiss(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Close()
	b.mu.Lock()
	for i, w := range b.windows {
		if w == win {
			b.windows = append(b.windows[:i], b.windows[i+1:]...)
			break
		}
	}
	b.mu.Unlock()
}

var (
	bubbleCard = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(14, 16), s.Gap(4), s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(
			s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.12)},
			s.BoxShadow{Y: 12, Blur: 30, Color: s.RGBA(0, 0, 0, 0.10)},
		),
	)
	bubbleTitle = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	bubbleBody  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.LineHeight(1.3))
	accentDot   = s.Of(s.Width(8), s.Height(8), s.Radius(999), s.Background(s.Palette.Accent))
)

// NewBubbleView builds the content of a single bubble. It references win via
// closure so the manager can dismiss it after construction.
func NewBubbleView(msg notifier.Message, onClick func()) func() {
	return func() {
		// Keep the window's transparent pixels transparent outside the card.
		ui.Current().Root().Style(s.Background(s.Transparent))

		ui.Column().Style(s.Of(bubbleCard, s.Cursor(s.CursorPointer))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Box().Style(accentDot)
				ui.Text(msg.Title).Style(s.Of(bubbleTitle, s.Grow(1), s.NoWrap(true)))
			})
			ui.Text(msg.Body).Style(s.Of(bubbleBody, s.Width(s.Fill)))
		}).OnClick(onClick)
	}
}

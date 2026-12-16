package ui

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/notifier"
)

const (
	bubbleWidth       = 360
	bubbleMargin      = 16
	bubbleGap         = 12
	cardHeight        = 100
	cardGap           = 8
	deckPeek          = 6
	deckMaxPeek       = 2
	maxExpandedCards  = 5
	defaultBubbleLife = 5 * time.Second
)

// sourceCard is one notification card in the deck, grouping all new releases
// of a single feed from one notification batch.
type sourceCard struct {
	feed     string
	versions []string
}

// groupSourceCards folds notification items into one card per feed, keeping
// the order in which feeds first appear.
func groupSourceCards(msg notifier.Message) []sourceCard {
	cards := make([]sourceCard, 0)
	index := make(map[string]int)
	for _, it := range msg.Items {
		feed := it.Feed
		if feed == "" {
			feed = "release"
		}
		i, ok := index[feed]
		if !ok {
			i = len(cards)
			index[feed] = i
			cards = append(cards, sourceCard{feed: feed})
		}
		if v := strings.TrimSpace(it.Version); v != "" {
			cards[i].versions = append(cards[i].versions, v)
		}
	}
	if len(cards) == 0 {
		title := strings.TrimSpace(msg.Title)
		if title == "" {
			title = "发现新版本"
		}
		cards = append(cards, sourceCard{feed: title, versions: []string{strings.TrimSpace(msg.Body)}})
	}
	return cards
}

// bubbleTimer counts down the bubble's display time and can be paused while
// the pointer rests on the deck.
type bubbleTimer struct {
	mu        sync.Mutex
	timer     *time.Timer
	remaining time.Duration
	deadline  time.Time
	paused    bool
	stopped   bool
	onExpire  func()
}

func newBubbleTimer(d time.Duration, onExpire func()) *bubbleTimer {
	t := &bubbleTimer{remaining: d, onExpire: onExpire}
	t.mu.Lock()
	t.scheduleLocked(d)
	t.mu.Unlock()
	return t
}

func (t *bubbleTimer) scheduleLocked(d time.Duration) {
	t.deadline = time.Now().Add(d)
	t.timer = time.AfterFunc(d, t.expire)
}

func (t *bubbleTimer) expire() {
	t.mu.Lock()
	if t.paused || t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	t.mu.Unlock()
	if t.onExpire != nil {
		t.onExpire()
	}
}

func (t *bubbleTimer) Pause() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped || t.paused {
		return
	}
	t.paused = true
	if t.timer != nil {
		t.timer.Stop()
	}
	if left := time.Until(t.deadline); left > 0 {
		t.remaining = left
	} else {
		t.remaining = 0
	}
}

func (t *bubbleTimer) Resume() {
	t.mu.Lock()
	if t.stopped || !t.paused {
		t.mu.Unlock()
		return
	}
	t.paused = false
	if t.remaining <= 0 {
		t.stopped = true
		t.mu.Unlock()
		if t.onExpire != nil {
			t.onExpire()
		}
		return
	}
	t.scheduleLocked(t.remaining)
	t.mu.Unlock()
}

func (t *bubbleTimer) Stop() {
	t.mu.Lock()
	t.stopped = true
	if t.timer != nil {
		t.timer.Stop()
	}
	t.mu.Unlock()
}

type bubbleWindow struct {
	win    *mygo.Window
	height int
}

// bubbleExpandDown reports whether notification decks anchor to the top-right
// and expand downward. Windows notifications sit bottom-right above the
// taskbar and expand upward; macOS and Linux use a top-right deck.
func bubbleExpandDown() bool {
	return runtime.GOOS != "windows"
}

// BubbleManager creates and stacks self-drawn notification decks at the
// screen corner matching the platform: bottom-right expanding upward on
// Windows, top-right expanding downward on macOS and Linux. It is safe to
// call Show from the watcher's background goroutine: mygo forwards window
// calls to the main thread.
type BubbleManager struct {
	mu       sync.Mutex
	windows  []*bubbleWindow
	onOpen   func()
	duration func() time.Duration
}

// NewBubbleManager builds a manager. onOpen is called when the user clicks a
// bubble; it should bring the main window forward. duration supplies the
// current display duration each time a bubble is shown.
func NewBubbleManager(onOpen func(), duration func() time.Duration) *BubbleManager {
	return &BubbleManager{onOpen: onOpen, duration: duration}
}

func (b *BubbleManager) showDuration() time.Duration {
	if b.duration == nil {
		return defaultBubbleLife
	}
	if d := b.duration(); d > 0 {
		return d
	}
	return defaultBubbleLife
}

// Show presents one notification deck with one card per source.
func (b *BubbleManager) Show(msg notifier.Message) {
	cards := groupSourceCards(msg)
	if len(cards) == 0 {
		return
	}
	peek := min(len(cards)-1, deckMaxPeek)
	collapsedHeight := cardHeight + peek*deckPeek
	visible := min(len(cards), maxExpandedCards)
	expandedHeight := visible*cardHeight + (visible-1)*cardGap

	// Anchor to the platform corner and stack new decks away from that edge:
	// bottom-right upward on Windows, top-right downward on macOS/Linux.
	// WorkArea excludes the taskbar.
	d := mygo.Screen.PrimaryDisplay()
	wa := d.WorkArea
	waBottom := wa.Y + wa.Height
	x := max(wa.X+wa.Width-bubbleWidth-bubbleMargin, wa.X)
	b.mu.Lock()
	offset := 0
	for _, existing := range b.windows {
		offset += existing.height + bubbleGap
	}
	b.mu.Unlock()
	expandDown := bubbleExpandDown()
	var y, bottom int
	if expandDown {
		y = wa.Y + bubbleMargin + offset
		if y+collapsedHeight > waBottom {
			y = max(waBottom-collapsedHeight, wa.Y)
		}
	} else {
		bottom = waBottom - bubbleMargin - offset
		y = bottom - collapsedHeight
		if y < wa.Y {
			y = wa.Y
			bottom = y + collapsedHeight
		}
	}

	var win *mygo.Window
	timer := newBubbleTimer(b.showDuration(), func() { b.dismiss(win) })
	onClick := func() {
		timer.Stop()
		if b.onOpen != nil {
			b.onOpen()
		}
		b.dismiss(win)
	}
	onHover := func(in bool) {
		if win == nil {
			return
		}
		if in {
			timer.Pause()
			ey := y
			if expandDown {
				if ey+expandedHeight > waBottom {
					ey = max(waBottom-expandedHeight, wa.Y)
				}
			} else {
				ey = max(bottom-expandedHeight, wa.Y)
			}
			win.SetSize(bubbleWidth, expandedHeight)
			win.SetPosition(x, ey)
			return
		}
		win.SetSize(bubbleWidth, collapsedHeight)
		win.SetPosition(x, y)
		timer.Resume()
	}

	win = mygo.NewWindow(mygo.WindowOptions{
		Width:           bubbleWidth,
		Height:          collapsedHeight,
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
		Content:         ui.View(NewBubbleView(cards, onClick, onHover)),
	})
	record := &bubbleWindow{win: win, height: collapsedHeight}
	b.mu.Lock()
	b.windows = append(b.windows, record)
	b.mu.Unlock()

	win.OnReadyToShow(win.ShowInactive)
}

// dismiss closes a bubble and removes it from the stack.
func (b *BubbleManager) dismiss(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Close()
	b.mu.Lock()
	for i, w := range b.windows {
		if w.win == win {
			b.windows = append(b.windows[:i], b.windows[i+1:]...)
			break
		}
	}
	b.mu.Unlock()
}

var (
	accentDot = s.Of(s.Width(8), s.Height(8), s.Radius(999), s.Background(s.Palette.Accent))
	deckCard  = s.Of(
		s.Radius(14), s.Padding(12, 16), s.Gap(4),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(
			s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.12)},
			s.BoxShadow{Y: 12, Blur: 30, Color: s.RGBA(0, 0, 0, 0.10)},
		),
	)
	deckFlowCard = s.Of(deckCard, s.Width(s.Fill), s.Height(cardHeight))
	deckBackCard = s.Of(
		s.Position(s.Absolute), s.Height(cardHeight), s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	deckFrontCard = s.Of(deckCard, s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(cardHeight))
	deckTitle     = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	deckBody      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.LineHeight(1.3))
	deckHint      = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
)

func sourceCardElement(card sourceCard, style s.Attr, hint string) ui.Element {
	body := strings.Join(card.versions, " · ")
	if body == "" {
		body = "发现新版本"
	}
	return ui.Column().Style(style).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Box().Style(accentDot)
			ui.Text(card.feed).Style(s.Of(deckTitle, s.Grow(1), s.NoWrap(true)))
		})
		ui.Text(body).Style(s.Of(deckBody, s.Width(s.Fill)))
		if hint != "" {
			ui.Text(hint).Style(deckHint)
		}
	})
}

// NewBubbleView builds the content of a notification deck. It shows a
// collapsed stack of cards by default and expands into a scrollable card list
// on hover; hovering also pauses the dismiss timer through onHover.
func NewBubbleView(cards []sourceCard, onClick func(), onHover func(bool)) func() {
	return func() {
		// Keep the window's transparent pixels transparent outside the cards.
		ui.Current().Root().Style(s.Background(s.Transparent))
		expanded := ui.NewSignal(false)

		collapsedView := func() {
			peek := min(len(cards)-1, deckMaxPeek)
			expandDown := bubbleExpandDown()
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative),
			)).Children(func() {
				for i := peek; i >= 1; i-- {
					top := (peek - i) * deckPeek
					if expandDown {
						top = i * deckPeek
					}
					ui.Box().Style(s.Of(
						deckBackCard,
						s.Left(i*4), s.Right(i*4), s.Top(top),
					))
				}
				hint := ""
				if len(cards) > 1 {
					hint = fmt.Sprintf("还有 %d 个来源 · 悬停展开", len(cards)-1)
				}
				frontTop := peek * deckPeek
				if expandDown {
					frontTop = 0
				}
				sourceCardElement(cards[0], s.Of(
					deckFrontCard, s.Top(frontTop),
				), hint)
			})
		}
		expandedView := func() {
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(cardGap))).Children(func() {
					for _, card := range cards {
						sourceCardElement(card, deckFlowCard, "")
					}
				})
			})
		}

		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative),
			s.Cursor(s.CursorPointer),
		)).OnHover(func(in bool) {
			if expanded.Get() == in {
				return
			}
			expanded.Set(in)
			if onHover != nil {
				onHover(in)
			}
		}).OnClick(onClick).Children(func() {
			ui.Show(func() bool { return expanded.Get() }, expandedView, collapsedView)
		})
	}
}

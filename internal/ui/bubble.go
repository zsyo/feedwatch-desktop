package ui

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/notifier"
	"feedwatch/resources/locales"
)

const (
	bubbleWidth       = 360
	bubbleMargin      = 16
	bubbleGap         = 12
	scrollbarReserve  = 12
	cardWidth         = bubbleWidth - scrollbarReserve
	cardHeight        = 100
	cardGap           = 8
	deckPeek          = 6
	deckMaxPeek       = 2
	maxExpandedCards  = 5
	defaultBubbleLife = 5 * time.Second
	// bubbleRevealFallback guards against a lost or delayed first-frame
	// readiness event (notably on login autostart with no main window).
	bubbleRevealFallback = time.Second
)

// sourceCard is one notification card in the deck, grouping all new releases
// of a single feed from one notification batch.
type sourceCard struct {
	feed     string
	versions []string
	url      string
}

func collapsedDeckHeight(cardCount int) int {
	if cardCount <= 0 {
		return 0
	}
	peek := min(cardCount-1, deckMaxPeek)
	return cardHeight + peek*deckPeek
}

func expandedDeckHeight(cardCount int) int {
	visible := min(cardCount, maxExpandedCards)
	if visible <= 0 {
		return 0
	}
	return visible*cardHeight + (visible-1)*cardGap
}

func sameSourceCards(a, b []sourceCard) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].feed != b[i].feed || a[i].url != b[i].url || !slices.Equal(a[i].versions, b[i].versions) {
			return false
		}
	}
	return true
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
		if cards[i].url == "" {
			cards[i].url = strings.TrimSpace(it.URL)
		}
	}
	if len(cards) == 0 {
		title := strings.TrimSpace(msg.Title)
		if title == "" {
			title = locales.NotifyTitleNew()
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
	started   bool
	stopped   bool
	onExpire  func()
}

// newBubbleTimer prepares a countdown that starts only once the bubble is
// actually visible; Start is called by BubbleManager's reveal path.
func newBubbleTimer(d time.Duration, onExpire func()) *bubbleTimer {
	return &bubbleTimer{remaining: d, onExpire: onExpire}
}

func (t *bubbleTimer) Start() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.started || t.stopped {
		return
	}
	t.started = true
	if !t.paused {
		t.scheduleLocked(t.remaining)
	}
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
	if !t.started {
		return
	}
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
	if !t.started {
		t.mu.Unlock()
		return
	}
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

// bubbleAnchorLayout turns a fixed screen edge and current deck height into
// its top-left window position, keeping the deck inside the work area.
type bubbleAnchorLayout struct {
	x          int
	edgeY      int
	workTop    int
	workBottom int
	expandDown bool
}

func (l bubbleAnchorLayout) yFor(height int) int {
	if l.expandDown {
		return max(min(l.edgeY, l.workBottom-height), l.workTop)
	}
	return max(l.edgeY-height, l.workTop)
}

// BubbleManager creates and stacks self-drawn notification decks at the
// screen anchor matching the platform and desktop environment: bottom-right
// expanding upward on Windows and KDE, top-center expanding downward on
// GNOME, top-right expanding downward on macOS and other Linux desktops. It
// is safe to call Show from the watcher's background goroutine: mygo forwards
// window calls to the main thread.
type BubbleManager struct {
	mu       sync.Mutex
	windows  []*bubbleWindow
	onOpen   func(feed string)
	onRead   func(feed, url string)
	duration func() time.Duration
	log      *slog.Logger
}

// NewBubbleManager builds a manager. onOpen is called when the user views a
// card; it receives the card's feed and should bring the main window forward
// with that subscription selected. duration supplies the current display
// duration each time a bubble is shown.
func NewBubbleManager(onOpen func(feed string), duration func() time.Duration) *BubbleManager {
	return &BubbleManager{onOpen: onOpen, duration: duration}
}

// SetLogger installs the logger used to report bubble creation, reveal and
// dismissal. Call it before starting the watcher.
func (b *BubbleManager) SetLogger(log *slog.Logger) {
	b.mu.Lock()
	b.log = log
	b.mu.Unlock()
}

// SetRead installs a callback called when a card's open action opens a
// release page, so the app can mark that release as read.
func (b *BubbleManager) SetRead(onRead func(feed, url string)) {
	b.mu.Lock()
	b.onRead = onRead
	b.mu.Unlock()
}

func (b *BubbleManager) readCallback() func(feed, url string) {
	b.mu.Lock()
	onRead := b.onRead
	b.mu.Unlock()
	return onRead
}

func (b *BubbleManager) logger() *slog.Logger {
	b.mu.Lock()
	log := b.log
	b.mu.Unlock()
	if log == nil {
		return slog.Default()
	}
	return log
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
	cardCount := len(cards)
	collapsedHeight := collapsedDeckHeight(cardCount)
	// The window keeps its fully expanded height so hover never has to move
	// or resize it; an upward-anchored deck stays inside the work area.
	windowHeight := expandedDeckHeight(cardCount)

	// Anchor to the platform corner and stack new decks away from that edge.
	// WorkArea excludes the taskbar.
	d := mygo.Screen.PrimaryDisplay()
	wa := d.WorkArea
	workBottom := wa.Y + wa.Height
	anchor := bubbleAnchorForPlatform()
	expandDown := anchor.expandsDown()
	x := max(wa.X+wa.Width-bubbleWidth-bubbleMargin, wa.X)
	if anchor == bubbleTopCenter {
		x = max(wa.X+(wa.Width-bubbleWidth)/2, wa.X)
	}
	b.mu.Lock()
	offset := 0
	for _, existing := range b.windows {
		offset += existing.height + bubbleGap
	}
	b.mu.Unlock()
	edgeY := workBottom - bubbleMargin - offset
	if expandDown {
		edgeY = wa.Y + bubbleMargin + offset
	}
	layout := bubbleAnchorLayout{
		x:          x,
		edgeY:      edgeY,
		workTop:    wa.Y,
		workBottom: workBottom,
		expandDown: expandDown,
	}
	y := layout.yFor(windowHeight)

	var win *mygo.Window
	life := b.showDuration()
	timer := newBubbleTimer(life, func() { b.dismiss(win, "timeout") })
	setInputRegion := func(expanded bool) {
		visible := collapsedDeckHeight(cardCount)
		if expanded {
			visible = expandedDeckHeight(cardCount)
		}
		regionY := 0
		if !expandDown {
			regionY = max(windowHeight-visible, 0)
		}
		win.SetInputRegion([]mygo.Rectangle{{X: 0, Y: regionY, Width: bubbleWidth, Height: visible}})
	}
	var revealOnce sync.Once
	var fallbackMu sync.Mutex
	var fallback *time.Timer
	stopFallback := func() {
		fallbackMu.Lock()
		if fallback != nil {
			fallback.Stop()
			fallback = nil
		}
		fallbackMu.Unlock()
	}
	reveal := func(cause string) {
		revealOnce.Do(func() {
			stopFallback()
			if win == nil || win.IsDestroyed() {
				return
			}
			win.ShowInactive()
			setInputRegion(false)
			timer.Start()
			b.logger().Info("bubble shown", "cause", cause, "cards", len(cards),
				"x", x, "y", y, "width", bubbleWidth, "height", windowHeight,
				"duration", life)
		})
	}
	onHover := func(in bool) {
		if win == nil {
			return
		}
		if in {
			timer.Pause()
		} else {
			timer.Resume()
		}
		setInputRegion(in)
	}
	onRemove := func(remaining int, expanded bool) {
		if win == nil {
			return
		}
		cardCount = remaining
		if remaining <= 0 {
			timer.Stop()
			b.dismiss(win, "removed")
			return
		}
		collapsed := collapsedDeckHeight(remaining)
		b.mu.Lock()
		for _, w := range b.windows {
			if w.win == win {
				w.height = collapsed
				break
			}
		}
		b.mu.Unlock()
		setInputRegion(expanded)
	}
	onView := func(feed string) {
		if b.onOpen != nil {
			b.onOpen(feed)
		}
	}
	openURL := func(feed, url string) {
		if url == "" {
			return
		}
		ui.Current().OpenURL(url)
		if onRead := b.readCallback(); onRead != nil {
			onRead(feed, url)
		}
	}

	win = mygo.NewWindow(mygo.WindowOptions{
		Width:       bubbleWidth,
		Height:      windowHeight,
		Position:    &mygo.Point{X: x, Y: y},
		Frameless:   true,
		Transparent: true,
		// The cards draw their own radius and shadow. A window-level radius
		// would make DWM outline the whole fixed-height window on Windows.
		DisableShadow:   true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableFocus:    true,
		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		Hidden:          true,
		Content: ui.View(NewBubbleView(cards, bubbleViewActions{
			onView:     onView,
			onOpenURL:  openURL,
			onRemove:   onRemove,
			onHover:    onHover,
			expandDown: expandDown,
		})),
	})
	record := &bubbleWindow{win: win, height: collapsedHeight}
	b.mu.Lock()
	b.windows = append(b.windows, record)
	b.mu.Unlock()

	b.logger().Info("bubble created", "cards", len(cards),
		"x", x, "y", y, "width", bubbleWidth, "height", windowHeight)
	// Register readiness before any other cross-thread window call: mygo fires
	// OnReadyToShow once and does not replay it to late listeners.
	win.OnReadyToShow(func() { reveal("ready") })
	setInputRegion(false)
	fallbackMu.Lock()
	fallback = time.AfterFunc(bubbleRevealFallback, func() {
		if win.IsDestroyed() || win.IsVisible() {
			return
		}
		b.logger().Warn("bubble first frame not ready in time; revealing directly")
		reveal("fallback")
	})
	fallbackMu.Unlock()
}

// dismiss closes a bubble and removes it from the stack.
func (b *BubbleManager) dismiss(win *mygo.Window, reason string) {
	if win == nil || win.IsDestroyed() {
		return
	}
	b.logger().Info("bubble dismissed", "reason", reason)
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
	)
	deckFlowCard = s.Of(deckCard, s.Width(s.Fill), s.Height(cardHeight), s.Cursor(s.CursorPointer))
	deckBackCard = s.Of(
		s.Position(s.Absolute), s.Height(cardHeight), s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	deckFrontCard = s.Of(deckCard, s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(cardHeight), s.Cursor(s.CursorPointer))
	deckTitle     = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	deckBody      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.LineHeight(1.3))
	deckHint      = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	deckViewBtn   = s.Of(
		s.Padding(2, 8), s.Radius(6), s.FontSize(11), s.BorderWidth(0),
		s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	deckCloseBtn = s.Of(
		deckViewBtn,
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
	)
)

func sourceCardElement(card sourceCard, style s.Attr, hint string, onView, onOpen, onClose func()) ui.Element {
	body := strings.Join(card.versions, " · ")
	if body == "" {
		body = locales.NotifyTitleNew()
	}
	el := ui.Column().Style(style).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6))).Children(func() {
			ui.Box().Style(accentDot)
			ui.Text(card.feed).Style(s.Of(deckTitle, s.Grow(1), s.NoWrap(true)))
			if onView != nil {
				ui.Button(locales.BubbleView()).Style(deckViewBtn).OnClick(onView)
			}
			if onOpen != nil {
				ui.Button(locales.BubbleOpen()).Style(deckViewBtn).OnClick(onOpen)
			}
			if onClose != nil {
				ui.Button(locales.CommonClose()).Style(deckCloseBtn).OnClick(onClose)
			}
		})
		ui.Text(body).Style(s.Of(deckBody, s.Width(s.Fill)))
		if hint != "" {
			ui.Text(hint).Style(deckHint)
		}
	})
	if onView != nil {
		el.OnClick(onView)
	}
	return el
}

// bubbleViewActions carries the deck's view, open, close, removal and hover hooks.
type bubbleViewActions struct {
	onView     func(feed string)
	onOpenURL  func(feed, url string)
	onRemove   func(remaining int, expanded bool)
	onHover    func(bool)
	expandDown bool
}

// NewBubbleView builds the content of a notification deck. It shows a
// collapsed stack of cards by default and expands into a scrollable card list
// on hover; hovering also pauses the dismiss timer through onHover. Each card
// has view and close actions that remove only that card from the deck, and an
// open action that opens the release page and closes the card when the source
// found a single new release.
func NewBubbleView(cards []sourceCard, actions bubbleViewActions) func() {
	return func() {
		ctx := ui.Current()
		ctx.SetThemes(appThemes())
		// Keep the window's transparent pixels transparent outside the cards.
		ctx.Root().Style(s.Background(s.Transparent))
		expanded := ui.NewSignal(false)
		remaining := ui.NewSignalFunc(append([]sourceCard(nil), cards...), sameSourceCards)

		removeCard := func(feed string, openMain bool) {
			list := remaining.Peek()
			next := make([]sourceCard, 0, len(list))
			for _, c := range list {
				if c.feed != feed {
					next = append(next, c)
				}
			}
			if len(next) == len(list) {
				return
			}
			remaining.Set(next)
			if actions.onRemove != nil {
				actions.onRemove(len(next), expanded.Peek())
			}
			if openMain && actions.onView != nil {
				actions.onView(feed)
			}
		}
		openCard := func(c sourceCard) func() {
			if c.url == "" || actions.onOpenURL == nil {
				return nil
			}
			feed, url := c.feed, c.url
			// A single new release means the source is done once opened, so
			// its card closes; with several releases the card stays so the
			// others can still be looked at.
			single := len(c.versions) <= 1
			return func() {
				actions.onOpenURL(feed, url)
				if single {
					removeCard(feed, false)
				}
			}
		}

		collapsedView := func() {
			list := remaining.Get()
			if len(list) == 0 {
				return
			}
			peek := min(len(list)-1, deckMaxPeek)
			collapsedHeight := collapsedDeckHeight(len(list))
			ui.Column().Style(s.Of(
				s.Width(cardWidth), s.Height(collapsedHeight), s.Position(s.Relative),
			)).Children(func() {
				for i := peek; i >= 1; i-- {
					top := (peek - i) * deckPeek
					if actions.expandDown {
						top = i * deckPeek
					}
					ui.Box().Style(s.Of(
						deckBackCard,
						s.Left(i*4), s.Right(i*4), s.Top(top),
					))
				}
				hint := ""
				if len(list) > 1 {
					hint = locales.BubbleMoreHint(len(list) - 1)
				}
				frontTop := peek * deckPeek
				if actions.expandDown {
					frontTop = 0
				}
				first := list[0]
				sourceCardElement(first, s.Of(deckFrontCard, s.Top(frontTop)), hint,
					func() { removeCard(first.feed, true) },
					openCard(first),
					func() { removeCard(first.feed, false) },
				)
			})
		}
		expandedView := func() {
			// The window keeps its initial full height, but the expanded area
			// shrinks with the remaining cards and stays on the anchor side.
			expandedHeight := func() s.Length {
				return s.Px(float32(expandedDeckHeight(len(remaining.Get()))))
			}
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(expandedHeight))).
				ScrollbarInsets(s.Pad(4, 2, 4, 0)).Children(func() {
				ui.Column().Style(s.Of(
					s.Width(cardWidth), s.Gap(cardGap), s.Reverse(!actions.expandDown),
				)).Children(func() {
					ui.For(remaining, func(c sourceCard) string { return c.feed }, func(c sourceCard) {
						card := c
						sourceCardElement(card, deckFlowCard, "",
							func() { removeCard(card.feed, true) },
							openCard(card),
							func() { removeCard(card.feed, false) },
						)
					})
				})
			})
		}

		rootStyle := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative))
		if !actions.expandDown {
			rootStyle = s.Of(rootStyle, s.Justify(s.End))
		}
		ui.Column().Style(rootStyle).OnHover(func(in bool) {
			if expanded.Get() == in {
				return
			}
			expanded.Set(in)
			if actions.onHover != nil {
				actions.onHover(in)
			}
		}).Children(func() {
			ui.Show(func() bool { return expanded.Get() }, expandedView, collapsedView)
		})
	}
}

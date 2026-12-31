// Package notifier's desktop channel turns a watcher notification into a
// message for the on-screen bubble. It deliberately stays free of any mygo
// import: the app layer injects a ShowFunc that presents the message.
package notifier

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"feedwatch/internal/domain"
)

// Message is the channel-neutral description of one bubble.
type Message struct {
	Title string
	Body  string
	Items []domain.ReleaseItem
}

// ShowFunc presents a bubble. It is supplied by the app layer, which owns the
// mygo UI. It may be called from the watcher's background goroutine.
type ShowFunc func(Message)

// PlayFunc presents the notification sound. It is supplied by the app layer
// so this package stays free of mygo audio.
type PlayFunc func()

// DeliveryMode customizes how a notification is presented.
type DeliveryMode string

const (
	// DeliveryNormal shows the card and plays the sound.
	DeliveryNormal DeliveryMode = "normal"
	// DeliverySoundOnly plays the sound without showing a card.
	DeliverySoundOnly DeliveryMode = "sound"
	// DeliverySilent suppresses both the card and the sound.
	DeliverySilent DeliveryMode = "silent"
)

// ModeFunc reports the delivery mode for the items of one feed.
type ModeFunc func(feed string) DeliveryMode

// Desktop implements notifier.Notifier by forwarding rendered messages to a
// ShowFunc. The first poll's baseline is intentionally silent: the watcher
// still commits its state, but no bubble is shown, so starting the app never
// floods the user with the current versions of every repo.
type Desktop struct {
	show ShowFunc
	play PlayFunc
	mode ModeFunc
	log  *slog.Logger

	mu           sync.Mutex
	lastPlayedAt time.Time
}

// NewDesktop builds a desktop notifier. A nil show function turns it into a
// no-op (useful in tests); a nil logger uses slog.Default.
func NewDesktop(show ShowFunc, log *slog.Logger) *Desktop {
	if log == nil {
		log = slog.Default()
	}
	return &Desktop{show: show, log: log}
}

// SetPlay installs the sound callback. Notifications carrying the same
// generated time belong to one watcher round and play at most once.
func (d *Desktop) SetPlay(play PlayFunc) {
	d.mu.Lock()
	d.play = play
	d.lastPlayedAt = time.Time{}
	d.mu.Unlock()
}

// SetMode installs the delivery mode lookup. A nil lookup delivers every
// notification normally.
func (d *Desktop) SetMode(mode ModeFunc) {
	d.mu.Lock()
	d.mode = mode
	d.mu.Unlock()
}

func (d *Desktop) Type() string { return "desktop" }

// Send implements the Notifier interface.
func (d *Desktop) Send(ctx context.Context, n domain.Notification) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.Kind == domain.KindBaseline {
		// Silent baseline: returning nil lets the watcher commit state.
		d.log.Info("baseline established silently", "items", len(n.Items))
		return nil
	}
	if len(n.Items) == 0 {
		return nil
	}

	d.mu.Lock()
	mode := d.mode
	d.mu.Unlock()

	shown := n.Items
	soundOnly := false
	if mode != nil {
		shown = make([]domain.ReleaseItem, 0, len(n.Items))
		for _, it := range n.Items {
			switch mode(it.Feed) {
			case DeliverySilent:
				continue
			case DeliverySoundOnly:
				soundOnly = true
			default:
				shown = append(shown, it)
			}
		}
	}
	if len(shown) == 0 && !soundOnly {
		d.log.Info("notification suppressed by delivery mode", "items", len(n.Items))
		return nil
	}
	if d.show == nil && !soundOnly {
		return nil
	}
	if len(shown) > 0 && d.show != nil {
		filtered := n
		filtered.Items = shown
		d.show(Render(filtered))
	}
	// Digest mode sends one batch per round. The timestamp guard also keeps
	// per-feed fan-out to one sound when several batches share a round.
	d.playOnce(n.GeneratedAt)
	return nil
}

func (d *Desktop) playOnce(generatedAt time.Time) {
	d.mu.Lock()
	if d.play == nil {
		d.mu.Unlock()
		return
	}
	if !generatedAt.IsZero() && generatedAt.Equal(d.lastPlayedAt) {
		d.mu.Unlock()
		return
	}
	d.lastPlayedAt = generatedAt
	play := d.play
	d.mu.Unlock()
	play()
}

// Render turns a notification into the bubble's title and body.
func Render(n domain.Notification) Message {
	lines := make([]string, 0, len(n.Items))
	for _, it := range n.Items {
		name := it.Feed
		if name == "" {
			name = "release"
		}
		if it.Version != "" {
			lines = append(lines, fmt.Sprintf("%s  %s", name, it.Version))
		} else {
			lines = append(lines, name)
		}
	}

	title := "发现新版本"
	if n.Scope != "" {
		title = n.Scope + " 有新版本"
	} else if len(n.Items) > 1 {
		title = fmt.Sprintf("发现 %d 个新版本", len(n.Items))
	}

	return Message{
		Title: title,
		Body:  strings.Join(lines, "\n"),
		Items: n.Items,
	}
}

package ui

import (
	"log/slog"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"feedwatch/internal/notifier"
	"feedwatch/resources/locales"
)

// NativeNotifier presents new releases through the system's notification
// center instead of the app's self-drawn bubble deck.
type NativeNotifier struct {
	mu     sync.Mutex
	onOpen func(feed string)
	log    *slog.Logger
}

// NewNativeNotifier builds a notifier that opens the feed from a clicked
// system notification. onOpen is called on the main thread.
func NewNativeNotifier(onOpen func(feed string)) *NativeNotifier {
	return &NativeNotifier{onOpen: onOpen}
}

// SetLogger installs the logger used to report failed system notifications.
func (n *NativeNotifier) SetLogger(log *slog.Logger) {
	n.mu.Lock()
	n.log = log
	n.mu.Unlock()
}

func (n *NativeNotifier) logger() *slog.Logger {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.log != nil {
		return n.log
	}
	return slog.Default()
}

func (n *NativeNotifier) openCallback() func(feed string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.onOpen
}

// Show posts one system notification per feed, replacing the previous
// notification of the same feed. It may be called from the watcher's
// background goroutine.
func (n *NativeNotifier) Show(msg notifier.Message) {
	if len(msg.Items) == 0 {
		return
	}
	for _, card := range groupSourceCards(msg) {
		feed := card.feed
		body := strings.Join(card.versions, " · ")
		if body == "" {
			body = locales.NotifyTitleNew()
		}
		// Silent keeps the sound under the app's own SoundEnabled switch and
		// per-subscription delivery modes instead of layering the system cue.
		note := mygo.NewNotification(mygo.NotificationOptions{
			ID:     "feedwatch:" + feed,
			Title:  locales.NotifyTitleScope(feed),
			Body:   body,
			Silent: true,
		})
		note.OnClick(func() {
			note.Close()
			if open := n.openCallback(); open != nil {
				open(feed)
			}
		})
		go func() {
			if err := note.Show(); err != nil {
				n.logger().Warn("system notification failed", "feed", feed, "err", err)
			}
		}()
	}
}

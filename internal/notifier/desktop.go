// Package notifier's desktop channel turns a watcher notification into a
// message for the on-screen bubble. It deliberately stays free of any mygo
// import: the app layer injects a ShowFunc that presents the message.
package notifier

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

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

// Desktop implements notifier.Notifier by forwarding rendered messages to a
// ShowFunc. The first poll's baseline is intentionally silent: the watcher
// still commits its state, but no bubble is shown, so starting the app never
// floods the user with the current versions of every repo.
type Desktop struct {
	show ShowFunc
	log  *slog.Logger
}

// NewDesktop builds a desktop notifier. A nil show function turns it into a
// no-op (useful in tests); a nil logger uses slog.Default.
func NewDesktop(show ShowFunc, log *slog.Logger) *Desktop {
	if log == nil {
		log = slog.Default()
	}
	return &Desktop{show: show, log: log}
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
	if d.show == nil {
		return nil
	}
	d.show(Render(n))
	return nil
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

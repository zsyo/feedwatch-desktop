// Package notifier defines the delivery contract for watcher notifications.
// Concrete channels render the neutral domain.Notification themselves.
package notifier

import (
	"context"

	"feedwatch/internal/domain"
)

// Notifier delivers one watcher notification to a channel.
type Notifier interface {
	Type() string
	Send(ctx context.Context, n domain.Notification) error
}

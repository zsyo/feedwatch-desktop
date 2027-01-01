// Package store defines the persistence contract for "which releases have
// already been seen". Implementations live in subpackages; this parent package
// never imports them, which keeps the dependency graph acyclic.
package store

import (
	"context"
	"errors"

	"feedwatch/internal/domain"
)

// ErrNotFound means "no state exists yet" (a first run). A corrupted state
// file must return an ordinary error instead, so the watcher can refuse to
// silently re-send the baseline mail.
var ErrNotFound = errors.New("state not found")

type StateStore interface {
	Load(ctx context.Context) (domain.SeenState, error)
	Save(ctx context.Context, s domain.SeenState) error
}

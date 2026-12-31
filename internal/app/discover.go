package app

import (
	"context"
	"net/http"

	"feedwatch/internal/discover"
	"feedwatch/internal/domain"
)

// DiscoverFeed implements ui.Controller. It probes a pasted URL with the
// configured proxy, timeout and user agent, and returns subscription
// candidates the add/edit form can fill in.
func (a *App) DiscoverFeed(raw string) ([]domain.FeedCandidate, error) {
	cfg := a.Config()
	client, err := buildHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: cfg.HTTP.Timeout.D()}
	} else {
		clone := *client
		clone.Timeout = cfg.HTTP.Timeout.D()
		client = &clone
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.Timeout.D())
	defer cancel()
	candidates, err := discover.Discover(ctx, client, cfg.HTTP.UserAgent, raw)
	if err != nil {
		a.log.Warn("feed discovery failed", "err", err)
		return nil, err
	}
	a.log.Info("feed discovery finished", "candidates", len(candidates))
	return candidates, nil
}

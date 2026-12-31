package app

import (
	"sync"
	"time"

	"feedwatch/internal/domain"
)

// checkState tracks the running or most recent check cycle for the UI.
type checkState struct {
	mu       sync.Mutex
	progress domain.CheckProgress
}

// checkStart records the feeds of a cycle that is about to fetch.
func (a *App) checkStart(feeds []string) {
	results := make([]domain.FeedCheckResult, len(feeds))
	for i, feed := range feeds {
		results[i] = domain.FeedCheckResult{Feed: feed, Status: domain.FeedCheckPending}
	}
	a.check.mu.Lock()
	a.check.progress = domain.CheckProgress{
		Running:   true,
		StartedAt: time.Now(),
		Total:     len(feeds),
		Results:   results,
	}
	a.check.mu.Unlock()
	a.notifyUpdate()
}

// checkFeed records the fetch result of one feed within the current cycle.
func (a *App) checkFeed(feed string, status domain.FeedCheckStatus, errText string) {
	a.check.mu.Lock()
	p := &a.check.progress
	found := false
	for i := range p.Results {
		if p.Results[i].Feed == feed {
			p.Results[i].Status = status
			p.Results[i].Error = errText
			found = true
			break
		}
	}
	if !found {
		p.Results = append(p.Results, domain.FeedCheckResult{Feed: feed, Status: status, Error: errText})
		p.Total = len(p.Results)
	}
	p.Done++
	if p.Done > p.Total {
		p.Done = p.Total
	}
	a.check.mu.Unlock()
	a.notifyUpdate()
}

// checkFinish marks the current cycle as finished so the summary can be
// shown in the UI.
func (a *App) checkFinish() {
	a.check.mu.Lock()
	p := &a.check.progress
	p.Running = false
	p.FinishedAt = time.Now()
	a.check.mu.Unlock()
	a.notifyUpdate()
}

// CheckProgress implements ui.Controller. It returns a copy of the current
// or most recent check cycle state.
func (a *App) CheckProgress() domain.CheckProgress {
	a.check.mu.Lock()
	p := a.check.progress
	p.Results = append([]domain.FeedCheckResult(nil), p.Results...)
	a.check.mu.Unlock()
	return p
}

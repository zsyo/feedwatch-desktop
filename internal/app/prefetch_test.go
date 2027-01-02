package app

import (
	"context"
	"testing"
	"time"

	"feedwatch/internal/domain"
	"feedwatch/internal/source"
	"feedwatch/internal/source/github"
	"feedwatch/internal/watcher"
)

type fakeBatchSource struct {
	repo  string
	scope github.ReleaseScope
	limit int
}

func (f fakeBatchSource) Type() string { return "github" }

func (f fakeBatchSource) Fetch(context.Context, source.Cursor) (source.Result, error) {
	return source.Result{}, nil
}

func (f fakeBatchSource) RepoKey() string            { return f.repo }
func (f fakeBatchSource) Token() string              { return "token" }
func (f fakeBatchSource) Scope() github.ReleaseScope { return f.scope }
func (f fakeBatchSource) Limit() int                 { return f.limit }

func satisfyNode(id int64, tag string, prerelease bool) github.ReleaseNode {
	return github.ReleaseNode{DatabaseID: &id, TagName: tag, IsPrerelease: prerelease}
}

func TestAllMetadataKnown(t *testing.T) {
	nodes := []github.ReleaseNode{
		satisfyNode(1, "v1.0.0", false),
		satisfyNode(2, "v2.0.0-rc1", true),
	}
	newState := func(seen ...string) domain.SeenState {
		state := domain.NewSeenState()
		fs := state.EnsureFeed("feed")
		for _, id := range seen {
			fs.SeenIDs[id] = time.Time{}
		}
		return state
	}
	all := []watcher.FeedTask{{Name: "feed", Source: fakeBatchSource{repo: "acme/app", scope: github.ScopeAll}}}

	if !allMetadataKnown(nodes, all, newState("github:1", "github:2")) {
		t.Error("all seen releases must be reported as known")
	}
	if allMetadataKnown(nodes, all, newState("github:1")) {
		t.Error("an unseen release must require a full fetch")
	}
	if allMetadataKnown(nodes, all, domain.NewSeenState()) {
		t.Error("a feed without stored state must require a full fetch")
	}

	stable := []watcher.FeedTask{{Name: "feed", Source: fakeBatchSource{repo: "acme/app", scope: github.ScopeStable}}}
	if !allMetadataKnown(nodes, stable, newState("github:1")) {
		t.Error("prerelease outside a stable scope must not require a full fetch")
	}

	refresh := newState("github:1", "github:2")
	refresh.Feeds["feed"].Releases = []domain.Release{{ID: "github:1", Summary: "notes"}}
	if allMetadataKnown(nodes, all, refresh) {
		t.Error("history needing its message refilled must require a full fetch")
	}

	two := []watcher.FeedTask{
		{Name: "feed", Source: fakeBatchSource{repo: "acme/app", scope: github.ScopeAll}},
		{Name: "feed2", Source: fakeBatchSource{repo: "acme/app", scope: github.ScopeAll}},
	}
	state := newState("github:1", "github:2")
	state.EnsureFeed("feed2").SeenIDs["github:1"] = time.Time{}
	if allMetadataKnown(nodes, two, state) {
		t.Error("every subscription watching the repo must be fully seen")
	}
}

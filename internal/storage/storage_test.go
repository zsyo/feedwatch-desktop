package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/internal/store"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenAt(filepath.Join(t.TempDir(), "data", "feedwatch.db"))
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestConfigRoundTrip(t *testing.T) {
	s := newTestStore(t)

	// Fresh store returns defaults.
	c, err := s.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig (fresh): %v", err)
	}
	if c.Theme != config.ThemeLight {
		t.Fatalf("default theme = %q, want light", c.Theme)
	}
	if c.Poll.Interval.D() != 30*time.Minute {
		t.Fatalf("default interval = %v", c.Poll.Interval.D())
	}

	c.Theme = config.ThemeDark
	c.Repos = []config.RepoConfig{{Name: "golang/go", Type: "github", URL: "golang/go", Enabled: true}}
	if err := s.SaveConfig(c); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, err := s.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.Theme != config.ThemeDark || len(got.Repos) != 1 || got.Repos[0].Name != "golang/go" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestStateFirstRunAndRoundTrip(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.Load(ctx); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Load (fresh) err = %v, want ErrNotFound", err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	state := domain.NewSeenState()
	state.UpdatedAt = now
	fs := state.EnsureFeed("golang/go")
	fs.ETag = "etag-1"
	fs.LastModified = "Mon, 02 Jan 2006 15:04:05 GMT"
	fs.LastChecked = now
	fs.LastVersion = "go1.27.3"
	fs.SeenIDs["github:123"] = now
	fs.Releases = []domain.Release{{
		ID: "github:123", Feed: "golang/go", Title: "go1.27.3", Version: "go1.27.3",
		URL: "https://example.com/releases/1", PublishedAt: now,
	}}

	if err := s.Save(ctx, state); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.SchemaVersion != domain.SchemaVersion {
		t.Fatalf("schema = %d", got.SchemaVersion)
	}
	gfs := got.Feeds["golang/go"]
	if gfs == nil || gfs.ETag != "etag-1" || gfs.LastVersion != "go1.27.3" {
		t.Fatalf("feed state mismatch: %+v", gfs)
	}
	seenAt, ok := gfs.SeenIDs["github:123"]
	if !ok || !seenAt.Equal(now) {
		t.Fatalf("seen id mismatch: %v (ok=%v)", seenAt, ok)
	}
	if !gfs.LastChecked.Equal(now) {
		t.Fatalf("last_checked mismatch: %v", gfs.LastChecked)
	}
	if len(gfs.Releases) != 1 || gfs.Releases[0].Title != "go1.27.3" || !gfs.Releases[0].PublishedAt.Equal(now) {
		t.Fatalf("releases mismatch: %+v", gfs.Releases)
	}
}

func TestStateSaveReplacesSnapshot(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	first := domain.NewSeenState()
	first.EnsureFeed("a/b").SeenIDs["x"] = time.Now().UTC()
	if err := s.Save(ctx, first); err != nil {
		t.Fatalf("Save first: %v", err)
	}

	second := domain.NewSeenState()
	second.EnsureFeed("c/d").SeenIDs["y"] = time.Now().UTC()
	if err := s.Save(ctx, second); err != nil {
		t.Fatalf("Save second: %v", err)
	}

	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := got.Feeds["a/b"]; ok {
		t.Fatal("stale feed was not removed")
	}
	if _, ok := got.Feeds["c/d"]; !ok {
		t.Fatal("new feed missing")
	}
}

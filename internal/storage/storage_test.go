package storage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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

func TestNotifySoundEnabledCompatibility(t *testing.T) {
	legacyNotify := func(raw map[string]any) {
		delete(raw["notify"].(map[string]any), "sound_enabled")
	}
	explicitOff := func(raw map[string]any) {
		raw["notify"].(map[string]any)["sound_enabled"] = false
	}
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   bool
	}{
		{"fresh", nil, true},
		{"legacy config keeps default", legacyNotify, true},
		{"explicit off is preserved", explicitOff, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			if tc.mutate != nil {
				storeRawConfig(t, s, tc.mutate)
			}
			got, err := s.LoadConfig()
			if err != nil {
				t.Fatalf("LoadConfig: %v", err)
			}
			if got.Notify.SoundEnabled != tc.want {
				t.Fatalf("SoundEnabled = %v, want %v", got.Notify.SoundEnabled, tc.want)
			}
		})
	}
}

func storeRawConfig(t *testing.T, s *Store, mutate func(map[string]any)) {
	t.Helper()
	b, err := json.Marshal(config.Default())
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("unmarshal default config: %v", err)
	}
	mutate(raw)
	b, err = json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal raw config: %v", err)
	}
	if _, err := s.db.Exec(`INSERT INTO kv(key, value) VALUES(?, ?)`, keyConfig, string(b)); err != nil {
		t.Fatalf("store raw config: %v", err)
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

func TestReadStateSurvivesWatcherSave(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	state := domain.NewSeenState()
	fs := state.EnsureFeed("a/b")
	fs.Releases = []domain.Release{
		{ID: "release-1", Title: "v1"},
		{ID: "release-2", Title: "v2"},
	}
	if err := s.Save(ctx, state); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.MarkReleaseRead(ctx, "a/b", "release-1"); err != nil {
		t.Fatalf("MarkReleaseRead: %v", err)
	}

	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load after single mark: %v", err)
	}
	if _, ok := got.Feeds["a/b"].ReadIDs["release-1"]; !ok {
		t.Fatal("single release was not marked read")
	}
	if _, ok := got.Feeds["a/b"].ReadIDs["release-2"]; ok {
		t.Fatal("unmarked release became read")
	}

	if err := s.MarkAllReleasesRead(ctx, "a/b"); err != nil {
		t.Fatalf("MarkAllReleasesRead: %v", err)
	}
	got, err = s.Load(ctx)
	if err != nil {
		t.Fatalf("Load after mark all: %v", err)
	}
	for _, id := range []string{"release-1", "release-2"} {
		if _, ok := got.Feeds["a/b"].ReadIDs[id]; !ok {
			t.Fatalf("%s was not marked read", id)
		}
	}

	// A watcher snapshot has no read state; saving it must not clear the
	// independent read table.
	got.Feeds["a/b"].ReadIDs = nil
	if err := s.Save(ctx, got); err != nil {
		t.Fatalf("Save watcher state: %v", err)
	}
	got, err = s.Load(ctx)
	if err != nil {
		t.Fatalf("Load after watcher save: %v", err)
	}
	if len(got.Feeds["a/b"].ReadIDs) != 2 {
		t.Fatalf("read ids lost after watcher save: %v", got.Feeds["a/b"].ReadIDs)
	}
}

func TestReadStateBackfillsExistingReleases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feedwatch.db")
	s, err := OpenAt(path)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, `DROP TABLE read_id`); err != nil {
		t.Fatalf("drop read_id: %v", err)
	}
	state := domain.NewSeenState()
	state.EnsureFeed("a/b").Releases = []domain.Release{
		{ID: "old-1", Title: "v1"},
		{ID: "old-2", Title: "v2"},
	}
	if err := s.Save(ctx, state); err != nil {
		t.Fatalf("Save legacy state: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close legacy store: %v", err)
	}

	s, err = OpenAt(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, id := range []string{"old-1", "old-2"} {
		if _, ok := got.Feeds["a/b"].ReadIDs[id]; !ok {
			t.Fatalf("legacy release %s was not marked read", id)
		}
	}
}

func TestUnavailableCodeRoundTripAndInvalidate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	state := domain.NewSeenState()
	now := time.Now().UTC().Truncate(time.Millisecond)
	fs := state.EnsureFeed("a/b")
	fs.UnavailableCode = http.StatusUnavailableForLegalReasons
	fs.ErrorKind = domain.FeedErrorDMCA
	fs.ErrorAt = now
	if err := s.Save(ctx, state); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if code := got.Feeds["a/b"].UnavailableCode; code != http.StatusUnavailableForLegalReasons {
		t.Fatalf("UnavailableCode = %d, want 451", code)
	}
	if got.Feeds["a/b"].ErrorKind != domain.FeedErrorDMCA || !got.Feeds["a/b"].ErrorAt.Equal(now) {
		t.Fatalf("error state mismatch: %+v", got.Feeds["a/b"])
	}
	if err := s.InvalidateFeed(ctx, "a/b"); err != nil {
		t.Fatalf("InvalidateFeed: %v", err)
	}
	got, err = s.Load(ctx)
	if err != nil {
		t.Fatalf("Load after invalidate: %v", err)
	}
	if code := got.Feeds["a/b"].UnavailableCode; code != 0 {
		t.Fatalf("UnavailableCode after invalidate = %d, want 0", code)
	}
	if got.Feeds["a/b"].ErrorKind != "" || !got.Feeds["a/b"].ErrorAt.IsZero() {
		t.Fatalf("error state was not cleared by invalidate: %+v", got.Feeds["a/b"])
	}
}

func TestSaveAddsInheritedReadIDs(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	base := domain.NewSeenState()
	base.EnsureFeed("a/b").Releases = []domain.Release{{ID: "old-1", Title: "v1"}}
	if err := s.Save(ctx, base); err != nil {
		t.Fatalf("Save base: %v", err)
	}
	if err := s.MarkReleaseRead(ctx, "a/b", "old-1"); err != nil {
		t.Fatalf("MarkReleaseRead: %v", err)
	}

	now := time.Now().UTC()
	next := domain.NewSeenState()
	fs := next.EnsureFeed("a/b")
	fs.Releases = []domain.Release{{ID: "new-1", Title: "v1"}}
	fs.SeenIDs["new-1"] = now
	fs.ReadIDs["new-1"] = now
	if err := s.Save(ctx, next); err != nil {
		t.Fatalf("Save inherited read state: %v", err)
	}
	got, err := s.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, id := range []string{"old-1", "new-1"} {
		if _, ok := got.Feeds["a/b"].ReadIDs[id]; !ok {
			t.Errorf("read id %s was not preserved", id)
		}
	}
}

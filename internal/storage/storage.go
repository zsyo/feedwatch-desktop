// Package storage persists the application's configuration and seen-release
// state in a single SQLite database located in a data/ directory next to the
// executable. Removing the app directory removes all of its data.
package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/internal/store"
)

const (
	dataDirName = "data"
	dbFileName  = "feedwatch.db"

	keyConfig  = "config"
	keyInit    = "state_initialized"
	keySchema  = "state_schema_version"
	keyCreated = "state_created_at"
	keyUpdated = "state_updated_at"
)

// Store owns the SQLite database and implements store.StateStore.
type Store struct {
	db   *sql.DB
	path string
}

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// ExeDir returns the directory containing the executable, with symlinks
// resolved. All app-owned files live under this directory.
func ExeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("storage: executable path: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("storage: resolve executable path: %w", err)
	}
	return filepath.Dir(exe), nil
}

// Open opens the database at <exe dir>/data/feedwatch.db, creating the
// directory and schema as needed.
func Open() (*Store, error) {
	dir, err := ExeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, dataDirName, dbFileName)
	return OpenAt(path)
}

// OpenAt opens a database at an explicit path. It is used by Open and by tests
// that want a temporary location.
func OpenAt(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("storage: create data dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("storage: open database: %w", err)
	}
	// A single connection keeps writes serialized and avoids SQLITE_BUSY on
	// concurrent access from the watcher and the UI.
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: path}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS kv (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS feed_state (
    name             TEXT PRIMARY KEY,
    etag             TEXT NOT NULL DEFAULT '',
    last_modified    TEXT NOT NULL DEFAULT '',
    last_checked     TEXT NOT NULL DEFAULT '',
    last_version     TEXT NOT NULL DEFAULT '',
    releases         TEXT NOT NULL DEFAULT '',
    unavailable_code INTEGER NOT NULL DEFAULT 0,
    error_kind       TEXT NOT NULL DEFAULT '',
    error_at         TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS seen_id (
    feed    TEXT NOT NULL,
    id      TEXT NOT NULL,
    seen_at TEXT NOT NULL,
    PRIMARY KEY (feed, id)
);
CREATE INDEX IF NOT EXISTS seen_id_feed ON seen_id(feed);
CREATE TABLE IF NOT EXISTS read_id (
    feed    TEXT NOT NULL,
    id      TEXT NOT NULL,
    read_at TEXT NOT NULL,
    PRIMARY KEY (feed, id)
);
`
	hadReadIDs, err := s.hasTable(ctx, "read_id")
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("storage: migrate: %w", err)
	}
	// On upgrade from a database without read tracking, existing releases
	// are already known to the user. Mark them read once so only genuinely
	// new fetches receive the "new" badge.
	if !hadReadIDs {
		if err := s.backfillReadIDs(ctx); err != nil {
			return err
		}
	}
	// Older databases lack newer feed_state columns; add them in place
	// instead of recreating the table.
	for _, col := range []struct{ name, ddl string }{
		{"releases", "releases TEXT NOT NULL DEFAULT ''"},
		{"unavailable_code", "unavailable_code INTEGER NOT NULL DEFAULT 0"},
		{"error_kind", "error_kind TEXT NOT NULL DEFAULT ''"},
		{"error_at", "error_at TEXT NOT NULL DEFAULT ''"},
	} {
		if err := s.ensureColumn(ctx, "feed_state", col.name, col.ddl); err != nil {
			return err
		}
	}
	return nil
}

// ensureColumn adds column to table when an existing database lacks it.
func (s *Store) ensureColumn(ctx context.Context, table, column, ddl string) error {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return fmt.Errorf("storage: inspect %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return fmt.Errorf("storage: inspect %s: %w", table, err)
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("storage: inspect %s: %w", table, err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+ddl); err != nil {
		return fmt.Errorf("storage: add %s.%s: %w", table, column, err)
	}
	return nil
}

func (s *Store) hasTable(ctx context.Context, name string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name,
	).Scan(&count); err != nil {
		return false, fmt.Errorf("storage: check table %s: %w", name, err)
	}
	return count > 0, nil
}

// backfillReadIDs marks releases already persisted before read tracking was
// introduced as read. It runs only when the read_id table is first created.
func (s *Store) backfillReadIDs(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT name, releases FROM feed_state`)
	if err != nil {
		return fmt.Errorf("storage: backfill read ids: %w", err)
	}
	type pendingRead struct{ feed, key string }
	var pending []pendingRead
	for rows.Next() {
		var feed, raw string
		if err := rows.Scan(&feed, &raw); err != nil {
			_ = rows.Close()
			return fmt.Errorf("storage: scan feed for read ids: %w", err)
		}
		if raw == "" {
			continue
		}
		var releases []domain.Release
		if err := json.Unmarshal([]byte(raw), &releases); err != nil {
			_ = rows.Close()
			return fmt.Errorf("storage: decode releases for %s: %w", feed, err)
		}
		for _, r := range releases {
			if key := r.Key(); key != "" {
				pending = append(pending, pendingRead{feed: feed, key: key})
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("storage: iterate feeds for read ids: %w", err)
	}
	// Close the cursor before writing: this store allows only one connection.
	if err := rows.Close(); err != nil {
		return fmt.Errorf("storage: close read id scan: %w", err)
	}

	now := formatTime(time.Now().UTC())
	for _, p := range pending {
		if _, err := s.db.ExecContext(ctx, `
INSERT INTO read_id(feed, id, read_at) VALUES(?, ?, ?)
ON CONFLICT(feed, id) DO NOTHING`, p.feed, p.key, now); err != nil {
			return fmt.Errorf("storage: backfill read id %s/%s: %w", p.feed, p.key, err)
		}
	}
	return nil
}

// LoadConfig returns the stored configuration, or defaults when none exists.
func (s *Store) LoadConfig() (config.Config, error) {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM kv WHERE key = ?`, keyConfig).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		c := config.Default()
		return c, c.Validate()
	}
	if err != nil {
		return config.Config{}, fmt.Errorf("storage: load config: %w", err)
	}
	c := config.Default()
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return config.Config{}, fmt.Errorf("storage: decode config: %w", err)
	}
	config.ApplyDefaults(&c)
	if err := c.Validate(); err != nil {
		return config.Config{}, err
	}
	return c, nil
}

// SaveConfig persists the configuration as a single JSON value.
func (s *Store) SaveConfig(c config.Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("storage: encode config: %w", err)
	}
	_, err = s.db.Exec(`
INSERT INTO kv(key, value) VALUES(?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyConfig, string(b))
	if err != nil {
		return fmt.Errorf("storage: save config: %w", err)
	}
	return nil
}

// RenameFeed moves the persisted state of a feed from oldName to newName in a
// single transaction. Any existing state under newName is discarded so the
// renamed feed keeps the history of oldName.
func (s *Store) RenameFeed(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("storage: begin rename feed: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM seen_id WHERE feed = ?`, newName); err != nil {
		return fmt.Errorf("storage: clear target seen ids: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM feed_state WHERE name = ?`, newName); err != nil {
		return fmt.Errorf("storage: clear target feed state: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM read_id WHERE feed = ?`, newName); err != nil {
		return fmt.Errorf("storage: clear target read ids: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE feed_state SET name = ? WHERE name = ?`, newName, oldName); err != nil {
		return fmt.Errorf("storage: rename feed state: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE seen_id SET feed = ? WHERE feed = ?`, newName, oldName); err != nil {
		return fmt.Errorf("storage: rename seen ids: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE read_id SET feed = ? WHERE feed = ?`, newName, oldName); err != nil {
		return fmt.Errorf("storage: rename read ids: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: commit rename feed: %w", err)
	}
	return nil
}

// InvalidateFeed clears cached HTTP validators and any recorded error for a
// feed so the next poll performs a full fetch. Seen IDs and cached releases
// stay until that poll replaces them.
func (s *Store) InvalidateFeed(ctx context.Context, name string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE feed_state SET etag = '', last_modified = '', unavailable_code = 0, error_kind = '', error_at = '' WHERE name = ?`, name); err != nil {
		return fmt.Errorf("storage: invalidate feed %q: %w", name, err)
	}
	return nil
}

// Load implements store.StateStore. A database with no state row yet returns
// store.ErrNotFound, which the watcher treats as a first run.
func (s *Store) Load(ctx context.Context) (domain.SeenState, error) {
	var init string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, keyInit).Scan(&init)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SeenState{}, store.ErrNotFound
	}
	if err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: load state marker: %w", err)
	}

	state := domain.SeenState{Feeds: make(map[string]*domain.FeedState)}
	for _, item := range []struct {
		key string
		set func(string) error
	}{
		{keySchema, func(v string) error { state.SchemaVersion, err = strconv.Atoi(v); return err }},
		{keyCreated, func(v string) error { state.CreatedAt, err = parseTime(v); return err }},
		{keyUpdated, func(v string) error { state.UpdatedAt, err = parseTime(v); return err }},
	} {
		var v string
		if err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, item.key).Scan(&v); err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: load %s: %w", item.key, err)
		}
		if err := item.set(v); err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: decode %s: %w", item.key, err)
		}
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT name, etag, last_modified, last_checked, last_version, releases, unavailable_code, error_kind, error_at FROM feed_state`)
	if err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: list feeds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, etag, modified, checked, version, releases, errorKind, errorAt string
		var unavailableCode int
		if err := rows.Scan(&name, &etag, &modified, &checked, &version, &releases,
			&unavailableCode, &errorKind, &errorAt); err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: scan feed: %w", err)
		}
		lastChecked, err := parseTime(checked)
		if err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: decode last_checked: %w", err)
		}
		errorTime, err := parseTime(errorAt)
		if err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: decode error_at: %w", err)
		}
		var rs []domain.Release
		if releases != "" {
			if err := json.Unmarshal([]byte(releases), &rs); err != nil {
				return domain.SeenState{}, fmt.Errorf("storage: decode releases for %s: %w", name, err)
			}
		}
		state.Feeds[name] = &domain.FeedState{
			SeenIDs:         make(map[string]time.Time),
			ReadIDs:         make(map[string]time.Time),
			ETag:            etag,
			LastModified:    modified,
			LastChecked:     lastChecked,
			LastVersion:     version,
			Releases:        rs,
			UnavailableCode: unavailableCode,
			ErrorKind:       errorKind,
			ErrorAt:         errorTime,
		}
	}
	if err := rows.Err(); err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: iterate feeds: %w", err)
	}

	seenRows, err := s.db.QueryContext(ctx, `SELECT feed, id, seen_at FROM seen_id`)
	if err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: list seen ids: %w", err)
	}
	defer seenRows.Close()
	for seenRows.Next() {
		var feed, id, seenAt string
		if err := seenRows.Scan(&feed, &id, &seenAt); err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: scan seen id: %w", err)
		}
		t, err := parseTime(seenAt)
		if err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: decode seen_at: %w", err)
		}
		fs := state.Feeds[feed]
		if fs == nil {
			fs = &domain.FeedState{SeenIDs: make(map[string]time.Time)}
			state.Feeds[feed] = fs
		}
		fs.SeenIDs[id] = t
	}
	if err := seenRows.Err(); err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: iterate seen ids: %w", err)
	}

	readRows, err := s.db.QueryContext(ctx, `SELECT feed, id, read_at FROM read_id`)
	if err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: list read ids: %w", err)
	}
	defer readRows.Close()
	for readRows.Next() {
		var feed, id, readAt string
		if err := readRows.Scan(&feed, &id, &readAt); err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: scan read id: %w", err)
		}
		t, err := parseTime(readAt)
		if err != nil {
			return domain.SeenState{}, fmt.Errorf("storage: decode read_at: %w", err)
		}
		fs := state.Feeds[feed]
		if fs == nil {
			fs = &domain.FeedState{SeenIDs: make(map[string]time.Time), ReadIDs: make(map[string]time.Time)}
			state.Feeds[feed] = fs
		}
		if fs.ReadIDs == nil {
			fs.ReadIDs = make(map[string]time.Time)
		}
		fs.ReadIDs[id] = t
	}
	if err := readRows.Err(); err != nil {
		return domain.SeenState{}, fmt.Errorf("storage: iterate read ids: %w", err)
	}
	return state, nil
}

// MarkReleaseRead records one release as read. It writes only the read_id
// table so a polling cycle saving its own state cannot overwrite the change.
func (s *Store) MarkReleaseRead(ctx context.Context, feed, id string) error {
	if feed == "" || id == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO read_id(feed, id, read_at) VALUES(?, ?, ?)
ON CONFLICT(feed, id) DO UPDATE SET read_at = excluded.read_at`, feed, id, formatTime(time.Now().UTC()))
	if err != nil {
		return fmt.Errorf("storage: mark release %s/%s read: %w", feed, id, err)
	}
	return nil
}

// UnmarkReleaseRead clears the read mark of one release so it shows as
// unread again.
func (s *Store) UnmarkReleaseRead(ctx context.Context, feed, id string) error {
	if feed == "" || id == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM read_id WHERE feed = ? AND id = ?`, feed, id)
	if err != nil {
		return fmt.Errorf("storage: unmark release %s/%s read: %w", feed, id, err)
	}
	return nil
}

// MarkAllReleasesRead records every release currently shown for a feed as
// read. New releases fetched later are still unread.
func (s *Store) MarkAllReleasesRead(ctx context.Context, feed string) error {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT releases FROM feed_state WHERE name = ?`, feed).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || raw == "" {
		return nil
	}
	if err != nil {
		return fmt.Errorf("storage: load releases for %s: %w", feed, err)
	}
	var releases []domain.Release
	if err := json.Unmarshal([]byte(raw), &releases); err != nil {
		return fmt.Errorf("storage: decode releases for %s: %w", feed, err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("storage: begin mark all read: %w", err)
	}
	defer tx.Rollback()
	now := formatTime(time.Now().UTC())
	for _, r := range releases {
		key := r.Key()
		if key == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO read_id(feed, id, read_at) VALUES(?, ?, ?)
ON CONFLICT(feed, id) DO UPDATE SET read_at = excluded.read_at`, feed, key, now); err != nil {
			return fmt.Errorf("storage: mark release %s/%s read: %w", feed, key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: commit mark all read: %w", err)
	}
	return nil
}

// Save implements store.StateStore. It replaces the whole state in one
// transaction so a crash never leaves a half-written snapshot.
func (s *Store) Save(ctx context.Context, state domain.SeenState) error {
	return s.saveState(ctx, state, false)
}

// ReplaceState replaces the whole persisted state in one transaction,
// including the read marks: read_id rows absent from the new state are
// removed. Importing a backup uses it so the restored read state matches the
// backup exactly.
func (s *Store) ReplaceState(ctx context.Context, state domain.SeenState) error {
	return s.saveState(ctx, state, true)
}

func (s *Store) saveState(ctx context.Context, state domain.SeenState, replaceReadIDs bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("storage: begin save: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM seen_id`); err != nil {
		return fmt.Errorf("storage: clear seen ids: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM feed_state`); err != nil {
		return fmt.Errorf("storage: clear feed state: %w", err)
	}
	if replaceReadIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM read_id`); err != nil {
			return fmt.Errorf("storage: clear read ids: %w", err)
		}
	}

	meta := []struct{ key, value string }{
		{keyInit, "1"},
		{keySchema, strconv.Itoa(state.SchemaVersion)},
		{keyCreated, formatTime(state.CreatedAt)},
		{keyUpdated, formatTime(state.UpdatedAt)},
	}
	for _, m := range meta {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO kv(key, value) VALUES(?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value`, m.key, m.value); err != nil {
			return fmt.Errorf("storage: write %s: %w", m.key, err)
		}
	}

	for name, fs := range state.Feeds {
		releases := ""
		if len(fs.Releases) > 0 {
			b, err := json.Marshal(fs.Releases)
			if err != nil {
				return fmt.Errorf("storage: encode releases for %s: %w", name, err)
			}
			releases = string(b)
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO feed_state(name, etag, last_modified, last_checked, last_version, releases, unavailable_code, error_kind, error_at)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, name, fs.ETag, fs.LastModified, formatTime(fs.LastChecked),
			fs.LastVersion, releases, fs.UnavailableCode, fs.ErrorKind, formatTime(fs.ErrorAt)); err != nil {
			return fmt.Errorf("storage: write feed %s: %w", name, err)
		}
		for id, seenAt := range fs.SeenIDs {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO seen_id(feed, id, seen_at) VALUES(?, ?, ?)`, name, id, formatTime(seenAt)); err != nil {
				return fmt.Errorf("storage: write seen id: %w", err)
			}
		}
		// Inherited read markers (e.g. after a feed URL change) are added
		// without deleting rows written concurrently by MarkReleaseRead.
		for id, readAt := range fs.ReadIDs {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO read_id(feed, id, read_at) VALUES(?, ?, ?)
ON CONFLICT(feed, id) DO NOTHING`, name, id, formatTime(readAt)); err != nil {
				return fmt.Errorf("storage: write read id: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: commit save: %w", err)
	}
	return nil
}

var _ store.StateStore = (*Store)(nil)

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/internal/store"
	"feedwatch/resources/data/locales"
)

// backupAppName and backupVersion identify the exported backup format.
const (
	backupAppName = "feedwatch-desktop"
	backupVersion = 1
)

// backupDocument is the JSON payload written by ExportBackup.
type backupDocument struct {
	App        string           `json:"app"`
	Version    int              `json:"version"`
	ExportedAt time.Time        `json:"exported_at"`
	Config     config.Config    `json:"config"`
	State      domain.SeenState `json:"state"`
}

// backupHeader decodes a backup document while keeping config and state as
// raw JSON, so each can be decoded on top of its defaults. Files exported by
// older versions may omit fields such as the notification switches.
type backupHeader struct {
	App        string          `json:"app"`
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exported_at"`
	Config     json.RawMessage `json:"config"`
	State      json.RawMessage `json:"state"`
}

// ExportBackup encodes the current configuration and persisted state into a
// JSON backup document. The payload includes secrets such as GitHub tokens.
func (a *App) ExportBackup() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if errors.Is(err, store.ErrNotFound) {
		state = domain.NewSeenState()
	} else if err != nil {
		return nil, errors.New(locales.AppErrLoadStateExport(err.Error()))
	}
	doc := backupDocument{
		App:        backupAppName,
		Version:    backupVersion,
		ExportedAt: time.Now().UTC(),
		Config:     a.Config(),
		State:      state,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, errors.New(locales.AppErrEncodeBackup(err.Error()))
	}
	return data, nil
}

// ImportBackup replaces the configuration and persisted state with the
// contents of a backup document, then restarts the watcher so the new
// subscriptions and settings take effect. The current data is overwritten
// once the document has been validated.
func (a *App) ImportBackup(data []byte) error {
	var header backupHeader
	if err := json.Unmarshal(data, &header); err != nil {
		return errors.New(locales.AppErrBackupDecode(err.Error()))
	}
	if header.App != backupAppName {
		return errors.New(locales.AppErrBackupNotFeedWatch())
	}
	if header.Version != backupVersion {
		return errors.New(locales.AppErrBackupVersion(header.Version))
	}

	cfg := config.Default()
	if len(header.Config) > 0 && string(header.Config) != "null" {
		if err := json.Unmarshal(header.Config, &cfg); err != nil {
			return errors.New(locales.AppErrBackupConfigDecode(err.Error()))
		}
	}
	config.ApplyDefaults(&cfg)
	if cfg.Repos == nil {
		cfg.Repos = []config.RepoConfig{}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	state := domain.NewSeenState()
	if len(header.State) > 0 && string(header.State) != "null" {
		if err := json.Unmarshal(header.State, &state); err != nil {
			return errors.New(locales.AppErrBackupStateDecode(err.Error()))
		}
	}
	state = normalizeImportedState(state)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.st.SaveConfig(cfg); err != nil {
		return err
	}
	if err := a.st.ReplaceState(ctx, state); err != nil {
		return err
	}

	a.mu.Lock()
	a.cfg = cfg
	logger := a.logFile
	a.mu.Unlock()
	if logger != nil {
		logger.Reconfigure(cfg.Log.Enabled, cfg.Log.Level)
	}
	ApplyTheme(cfg.Theme)
	a.log.Info("backup imported",
		"repos", len(cfg.Repos),
		"feeds", len(state.Feeds),
		"exported_at", header.ExportedAt,
	)
	a.restartWatcher()
	a.notifyUpdate()
	return nil
}

// normalizeImportedState fills fields a hand-edited or older backup may omit
// so the stored snapshot stays consistent.
func normalizeImportedState(state domain.SeenState) domain.SeenState {
	now := time.Now().UTC()
	if state.SchemaVersion <= 0 {
		state.SchemaVersion = domain.SchemaVersion
	}
	if state.CreatedAt.IsZero() {
		state.CreatedAt = now
	}
	state.UpdatedAt = now
	if state.Feeds == nil {
		state.Feeds = make(map[string]*domain.FeedState)
	}
	for name, fs := range state.Feeds {
		if fs == nil {
			delete(state.Feeds, name)
			continue
		}
		if fs.SeenIDs == nil {
			fs.SeenIDs = make(map[string]time.Time)
		}
	}
	return state
}

package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/egoist/mygo"
)

const keyWindowStates = "window_states"

var _ mygo.WindowStateStore = (*Store)(nil)

// LoadWindowStates returns the persisted window states, or nil when none exist.
func (s *Store) LoadWindowStates() (map[string]mygo.WindowState, error) {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM kv WHERE key = ?`, keyWindowStates).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage: load window states: %w", err)
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal([]byte(raw), &states); err != nil {
		return nil, fmt.Errorf("storage: decode window states: %w", err)
	}
	return states, nil
}

// SaveWindowStates replaces the persisted window states as a single JSON value.
func (s *Store) SaveWindowStates(states map[string]mygo.WindowState) error {
	b, err := json.Marshal(states)
	if err != nil {
		return fmt.Errorf("storage: encode window states: %w", err)
	}
	_, err = s.db.Exec(`
INSERT INTO kv(key, value) VALUES(?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyWindowStates, string(b))
	if err != nil {
		return fmt.Errorf("storage: save window states: %w", err)
	}
	return nil
}

// Package config loads, defaults and validates the desktop application's
// settings. It stores JSON under the OS user config directory and has no
// dependency on any other internal package.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AppDir is the name of the folder, under the OS user config directory, that
// holds the desktop app's config and state.
const AppDir = "feedwatch-desktop"

// Theme selects the application appearance. "auto" follows the system.
type Theme string

const (
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
	ThemeAuto  Theme = "auto"
)

// Duration is a time.Duration that reads and writes as a string such as
// "30m" or "100ms" in JSON, so the file stays readable and editable.
type Duration time.Duration

func (d Duration) D() time.Duration { return time.Duration(d) }

func (d Duration) String() string { return time.Duration(d).String() }

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("duration must be a string like \"30m\": %w", err)
	}
	v, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// FilterConfig controls which releases of a repo are considered updates.
type FilterConfig struct {
	StableOnly     bool     `json:"stable_only"`
	Include        []string `json:"include,omitempty"`
	Exclude        []string `json:"exclude,omitempty"`
	VersionPattern string   `json:"version_pattern,omitempty"`
}

// RepoConfig describes one watched GitHub repository.
type RepoConfig struct {
	Name string `json:"name"`
	// Type is "github" (REST, URL is owner/repo) or "atom" (URL is a full
	// releases.atom feed URL).
	Type         string       `json:"type"`
	URL          string       `json:"url"`
	Enabled      bool         `json:"enabled"`
	Token        string       `json:"token,omitempty"`
	ReleaseScope string       `json:"release_scope,omitempty"`
	Filter       FilterConfig `json:"filter"`
}

// PollConfig controls the polling loop.
type PollConfig struct {
	Interval       Duration `json:"interval"`
	RunOnStart     bool     `json:"run_on_start"`
	Concurrency    int      `json:"concurrency"`
	RequestSpacing Duration `json:"request_spacing"`
}

// HTTPConfig holds network defaults shared by all sources.
type HTTPConfig struct {
	Timeout        Duration `json:"timeout"`
	RetryMax       int      `json:"retry_max"`
	RetryBaseDelay Duration `json:"retry_base_delay"`
	Conditional    bool     `json:"conditional"`
	UserAgent      string   `json:"user_agent"`
}

// Config is the whole persisted application configuration.
type Config struct {
	SchemaVersion int         `json:"schema_version"`
	Theme         Theme       `json:"theme"`
	Poll          PollConfig  `json:"poll"`
	HTTP          HTTPConfig  `json:"http"`
	Repos         []RepoConfig `json:"repos"`
}

// Default returns sensible defaults. The theme defaults to light, and the
// repo list is empty until the user adds one in the settings window.
func Default() Config {
	return Config{
		SchemaVersion: 1,
		Theme:         ThemeLight,
		Poll: PollConfig{
			Interval:       Duration(30 * time.Minute),
			RunOnStart:     true,
			Concurrency:    4,
			RequestSpacing: Duration(100 * time.Millisecond),
		},
		HTTP: HTTPConfig{
			Timeout:        Duration(15 * time.Second),
			RetryMax:       3,
			RetryBaseDelay: Duration(500 * time.Millisecond),
			Conditional:    true,
			UserAgent:      "feedwatch-desktop/1.0",
		},
		Repos: []RepoConfig{},
	}
}

// DataDir returns the folder used for config and state, creating it.
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: user config dir: %w", err)
	}
	dir := filepath.Join(base, AppDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("config: create data dir: %w", err)
	}
	return dir, nil
}

// ConfigPath returns the path of config.json.
func ConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// StatePath returns the path of state.json (the seen-release store).
func StatePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

// Load reads config.json. A missing file returns defaults without an error,
// so a fresh install opens with a usable configuration.
func Load() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return Config{}, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		return c, c.Validate()
	}
	if err != nil {
		return Config{}, fmt.Errorf("config: read %s: %w", path, err)
	}
	c := Default()
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("config: decode %s: %w", path, err)
	}
	applyDefaults(&c)
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// applyDefaults fills zero values that a hand-edited or older file omitted.
func applyDefaults(c *Config) {
	d := Default()
	if c.Theme == "" {
		c.Theme = d.Theme
	}
	if c.SchemaVersion == 0 {
		c.SchemaVersion = d.SchemaVersion
	}
	if c.Poll.Interval.D() <= 0 {
		c.Poll.Interval = d.Poll.Interval
	}
	if c.Poll.Concurrency <= 0 {
		c.Poll.Concurrency = d.Poll.Concurrency
	}
	if c.Poll.RequestSpacing.D() < 0 {
		c.Poll.RequestSpacing = d.Poll.RequestSpacing
	}
	if c.HTTP.Timeout.D() <= 0 {
		c.HTTP.Timeout = d.HTTP.Timeout
	}
	if c.HTTP.RetryMax < 0 {
		c.HTTP.RetryMax = d.HTTP.RetryMax
	}
	if c.HTTP.RetryBaseDelay.D() < 0 {
		c.HTTP.RetryBaseDelay = d.HTTP.RetryBaseDelay
	}
	if c.HTTP.UserAgent == "" {
		c.HTTP.UserAgent = d.HTTP.UserAgent
	}
	for i := range c.Repos {
		if c.Repos[i].Type == "" {
			c.Repos[i].Type = "github"
		}
	}
}

// Save writes config.json atomically (temp file + rename).
func (c Config) Save() error {
	if err := c.Validate(); err != nil {
		return err
	}
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), "config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("config: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: close: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("config: rename: %w", err)
	}
	return nil
}

// Validate checks the configuration for contradictions.
func (c Config) Validate() error {
	switch c.Theme {
	case ThemeLight, ThemeDark, ThemeAuto:
	default:
		return fmt.Errorf("config: unknown theme %q (want light, dark or auto)", c.Theme)
	}
	if c.Poll.Interval.D() <= 0 {
		return errors.New("config: poll.interval must be positive")
	}
	if c.Poll.Concurrency < 1 {
		return errors.New("config: poll.concurrency must be at least 1")
	}
	seen := make(map[string]struct{}, len(c.Repos))
	for i, r := range c.Repos {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			return fmt.Errorf("config: repos[%d].name is required", i)
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("config: duplicate repo name %q", name)
		}
		seen[name] = struct{}{}
		switch strings.ToLower(strings.TrimSpace(r.Type)) {
		case "github", "atom":
		default:
			return fmt.Errorf("config: repos[%d] (%s): unknown type %q", i, name, r.Type)
		}
		if strings.TrimSpace(r.URL) == "" {
			return fmt.Errorf("config: repos[%d] (%s): url is required", i, name)
		}
	}
	return nil
}

// RepoNames returns the configured repo names in a stable order.
func (c Config) RepoNames() []string {
	names := make([]string, 0, len(c.Repos))
	for _, r := range c.Repos {
		names = append(names, r.Name)
	}
	sort.Strings(names)
	return names
}

// UpsertRepo adds or replaces a repo by name and persists the result.
func (c *Config) UpsertRepo(r RepoConfig) error {
	name := strings.TrimSpace(r.Name)
	r.Name = name
	found := false
	for i := range c.Repos {
		if c.Repos[i].Name == name {
			c.Repos[i] = r
			found = true
			break
		}
	}
	if !found {
		c.Repos = append(c.Repos, r)
	}
	return c.Save()
}

// RemoveRepo deletes a repo by name and persists the result.
func (c *Config) RemoveRepo(name string) error {
	out := c.Repos[:0]
	for _, r := range c.Repos {
		if r.Name != name {
			out = append(out, r)
		}
	}
	c.Repos = out
	return c.Save()
}

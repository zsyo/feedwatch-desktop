// Package config defines the desktop application's settings data model,
// defaults and validation. Persistence lives in internal/storage; this
// package has no dependency on any other internal package.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Theme selects the application appearance. "auto" follows the system.
type Theme string

const (
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
	ThemeAuto  Theme = "auto"
)

// Duration is a time.Duration that reads and writes as a string such as
// "30m" or "100ms" in JSON.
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
	// UpdatedAt is when the subscription was last added or edited.
	UpdatedAt time.Time `json:"updated_at,omitzero"`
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

// NotifyConfig controls the on-screen notification bubbles.
type NotifyConfig struct {
	// Duration is how long a bubble stays visible without hover.
	Duration Duration `json:"duration"`
}

// Config is the whole persisted application configuration.
type Config struct {
	SchemaVersion int          `json:"schema_version"`
	Theme         Theme        `json:"theme"`
	GitHubToken   string       `json:"github_token,omitempty"`
	Poll          PollConfig   `json:"poll"`
	HTTP          HTTPConfig   `json:"http"`
	Notify        NotifyConfig `json:"notify"`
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
		Notify: NotifyConfig{
			Duration: Duration(5 * time.Second),
		},
		Repos: []RepoConfig{},
	}
}

// ApplyDefaults fills zero values that a legacy or hand-edited record omitted.
func ApplyDefaults(c *Config) {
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
	if c.Notify.Duration.D() <= 0 {
		c.Notify.Duration = d.Notify.Duration
	}
	for i := range c.Repos {
		if c.Repos[i].Type == "" {
			c.Repos[i].Type = "github"
		}
	}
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
	if c.Notify.Duration.D() <= 0 {
		return errors.New("config: notify.duration must be positive")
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

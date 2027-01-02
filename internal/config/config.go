// Package config defines the desktop application's settings data model,
// defaults and validation. Persistence lives in internal/storage; this
// package has no dependency on other internal packages except the shared
// locales messages.
package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"feedwatch/resources/locales"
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
		return errors.New(locales.ConfigErrDurationType(err.Error()))
	}
	v, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil {
		return errors.New(locales.ConfigErrDurationInvalid(s, err.Error()))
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

// Validate checks that every custom pattern compiles under Go's regexp
// dialect (RE2). An empty version pattern selects the built-in default.
func (f FilterConfig) Validate() error {
	for _, p := range f.Include {
		if _, err := regexp.Compile(p); err != nil {
			return errors.New(locales.ConfigErrFilterInclude(p, err.Error()))
		}
	}
	for _, p := range f.Exclude {
		if _, err := regexp.Compile(p); err != nil {
			return errors.New(locales.ConfigErrFilterExclude(p, err.Error()))
		}
	}
	if strings.TrimSpace(f.VersionPattern) != "" {
		if _, err := regexp.Compile(f.VersionPattern); err != nil {
			return errors.New(locales.ConfigErrFilterVersion(f.VersionPattern, err.Error()))
		}
	}
	return nil
}

// Release scope values shared by GitHub and Atom subscriptions.
const (
	ReleaseScopeStable     = "stable"
	ReleaseScopePrerelease = "prerelease"
	ReleaseScopeAll        = "all"
)

// NormalizeReleaseScope validates a release scope value. The empty value is
// allowed for legacy configs and means the caller should derive the default.
func NormalizeReleaseScope(raw string) (string, error) {
	scope := strings.ToLower(strings.TrimSpace(raw))
	switch scope {
	case "", ReleaseScopeStable, ReleaseScopePrerelease, ReleaseScopeAll:
		return scope, nil
	default:
		return "", errors.New(locales.ConfigErrReleaseScope(raw))
	}
}

// RepoConfig describes one watched repository or feed.
type RepoConfig struct {
	Name string `json:"name"`
	// Type is "github", "gitee", "gitcode" or "cnb.cool" (structured release
	// sources, URL is owner/repo or a repository URL on the platform host),
	// or "atom" (URL is a full releases.atom feed URL).
	Type         string       `json:"type"`
	URL          string       `json:"url"`
	Enabled      bool         `json:"enabled"`
	Token        string       `json:"token,omitempty"`
	ReleaseScope string       `json:"release_scope,omitempty"`
	Filter       FilterConfig `json:"filter"`
	// Interval overrides Poll.Interval for this subscription. Zero follows
	// the global interval.
	Interval Duration `json:"interval,omitempty"`
	// NotifyMode overrides the global notification switches for this
	// subscription. Empty follows the global setting; normal, sound or silent
	// override it.
	NotifyMode string `json:"notify_mode,omitempty"`
	// Group is an optional user-defined group name used to filter the
	// subscription list. Empty means ungrouped.
	Group string `json:"group,omitempty"`
	// UpdatedAt is when the subscription was last added or edited.
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// MaxGroupLength limits the subscription group name length.
const MaxGroupLength = 40

// IsReleasesSource reports whether a subscription type is a structured
// release source whose entries carry an authoritative prerelease flag and
// therefore support release scope and rule filtering.
func IsReleasesSource(typ string) bool {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "github", "gitee", "gitcode", "cnb.cool":
		return true
	default:
		return false
	}
}

// EffectiveReleaseScope returns the release scope for the subscription.
// Structured release sources default to stable; Atom subscriptions without an
// explicit scope use their legacy stable_only flag (true -> stable, false ->
// all).
func (r RepoConfig) EffectiveReleaseScope() string {
	if scope, err := NormalizeReleaseScope(r.ReleaseScope); err == nil && scope != "" {
		return scope
	}
	if IsReleasesSource(r.Type) || r.Filter.StableOnly {
		return ReleaseScopeStable
	}
	return ReleaseScopeAll
}

// Poll limits for the stored release history.
const (
	MinHistoryLimit     = 10
	MaxHistoryLimit     = 1000
	DefaultHistoryLimit = 100
)

// PollConfig controls the polling loop.
type PollConfig struct {
	Interval       Duration `json:"interval"`
	RunOnStart     bool     `json:"run_on_start"`
	Concurrency    int      `json:"concurrency"`
	RequestSpacing Duration `json:"request_spacing"`
	// HistoryLimit caps how many releases are kept per feed for browsing and
	// search. Zero uses the default.
	HistoryLimit int `json:"history_limit,omitempty"`
}

// HTTPConfig holds network defaults shared by all sources.
type HTTPConfig struct {
	Timeout        Duration `json:"timeout"`
	RetryMax       int      `json:"retry_max"`
	RetryBaseDelay Duration `json:"retry_base_delay"`
	Conditional    bool     `json:"conditional"`
	UserAgent      string   `json:"user_agent"`
	// Proxy is an optional proxy URL such as http://host:port or
	// socks5h://host:port. Empty means direct/default transport behavior.
	Proxy string `json:"proxy,omitempty"`
}

// Notification delivery modes shared by the global setting, the fullscreen
// and process rules, and per-subscription overrides. "off" disables a rule.
const (
	NotifyModeNormal = "normal"
	NotifyModeSound  = "sound"
	NotifyModeSilent = "silent"
	NotifyModeOff    = "off"
)

// NormalizeNotifyMode validates and normalises a notification delivery mode.
// An empty value and "off" both return "" so callers treat them as disabled.
func NormalizeNotifyMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", NotifyModeOff:
		return "", nil
	case NotifyModeNormal, NotifyModeSound, NotifyModeSilent:
		return mode, nil
	default:
		return "", errors.New(locales.ConfigErrNotifyMode(raw))
	}
}

// Notification channels select how new releases are presented.
const (
	// NotifyChannelBubble draws the app's own on-screen bubble deck.
	NotifyChannelBubble = "bubble"
	// NotifyChannelNative posts notifications through the system's
	// notification center.
	NotifyChannelNative = "native"
)

// NormalizeNotifyChannel validates and normalises a notification channel.
// The empty value returns NotifyChannelBubble.
func NormalizeNotifyChannel(raw string) (string, error) {
	channel := strings.ToLower(strings.TrimSpace(raw))
	switch channel {
	case "", NotifyChannelBubble:
		return NotifyChannelBubble, nil
	case NotifyChannelNative:
		return NotifyChannelNative, nil
	default:
		return "", errors.New(locales.ConfigErrNotifyChannel(raw))
	}
}

// NotifyConfig controls the on-screen notification bubbles.
type NotifyConfig struct {
	// Duration is how long a bubble stays visible without hover.
	Duration Duration `json:"duration"`
	// Channel selects the notification presentation: NotifyChannelBubble
	// draws the app's own bubble deck, NotifyChannelNative uses the system
	// notification center. Empty is migrated to NotifyChannelBubble by
	// ApplyDefaults.
	Channel string `json:"channel,omitempty"`
	// CardEnabled shows a notification card when new releases are found.
	// Turning off both CardEnabled and SoundEnabled pauses notifications.
	CardEnabled bool `json:"card_enabled"`
	// SoundEnabled plays a short cue when new releases are announced.
	SoundEnabled bool `json:"sound_enabled"`
	// Mode is the legacy single-choice delivery mode. It is migrated into
	// CardEnabled and SoundEnabled by ApplyDefaults and no longer written.
	Mode string `json:"mode,omitempty"`
	// FullscreenMode replaces the delivery mode while a fullscreen or
	// borderless fullscreen window is in the foreground. Empty or "off"
	// disables the rule.
	FullscreenMode string `json:"fullscreen_mode,omitempty"`
	// ProcessMode replaces the delivery mode while any process in Processes
	// is running. Empty or "off" disables the rule.
	ProcessMode string `json:"process_mode,omitempty"`
	// Processes lists process names or full paths watched by ProcessMode.
	Processes []string `json:"processes,omitempty"`
}

// Log level values persisted in the configuration.
const (
	LogLevelDebug = "debug"
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"
)

// LogConfig controls the file log under <exe dir>/logs.
type LogConfig struct {
	Enabled bool   `json:"enabled"`
	Level   string `json:"level"`
}

// NormalizeLogLevel validates and normalises a persisted log level. "warning"
// is accepted as an alias for "warn".
func NormalizeLogLevel(raw string) (string, error) {
	level := strings.ToLower(strings.TrimSpace(raw))
	switch level {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
		return level, nil
	case "warning":
		return LogLevelWarn, nil
	default:
		return "", errors.New(locales.ConfigErrLogLevel(raw))
	}
}

// Update channel values.
const (
	UpdateChannelStable     = "stable"
	UpdateChannelPrerelease = "prerelease"
)

// UpdateConfig selects which release channel the update checker follows.
type UpdateConfig struct {
	Channel string `json:"channel"`
}

// NormalizeUpdateChannel validates and normalises an update channel value.
func NormalizeUpdateChannel(raw string) (string, error) {
	channel := strings.ToLower(strings.TrimSpace(raw))
	switch channel {
	case UpdateChannelStable, UpdateChannelPrerelease:
		return channel, nil
	default:
		return "", errors.New(locales.ConfigErrUpdateChannel(raw))
	}
}

// Config is the whole persisted application configuration.
type Config struct {
	SchemaVersion int          `json:"schema_version"`
	Theme         Theme        `json:"theme"`
	GitHubToken   string       `json:"github_token,omitempty"`
	Poll          PollConfig   `json:"poll"`
	HTTP          HTTPConfig   `json:"http"`
	Notify        NotifyConfig `json:"notify"`
	Log           LogConfig    `json:"log"`
	Update        UpdateConfig `json:"update"`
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
			HistoryLimit:   DefaultHistoryLimit,
		},
		HTTP: HTTPConfig{
			Timeout:        Duration(15 * time.Second),
			RetryMax:       3,
			RetryBaseDelay: Duration(500 * time.Millisecond),
			Conditional:    true,
			UserAgent:      "feedwatch-desktop/1.0",
		},
		Notify: NotifyConfig{
			Duration:     Duration(5 * time.Second),
			Channel:      NotifyChannelBubble,
			CardEnabled:  true,
			SoundEnabled: true,
		},
		Log: LogConfig{
			Enabled: true,
			Level:   LogLevelInfo,
		},
		Update: UpdateConfig{
			Channel: UpdateChannelStable,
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
	if c.Poll.HistoryLimit <= 0 {
		c.Poll.HistoryLimit = d.Poll.HistoryLimit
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
	if strings.TrimSpace(c.Notify.Channel) == "" {
		c.Notify.Channel = d.Notify.Channel
	}
	if mode, err := NormalizeNotifyMode(c.Notify.Mode); err == nil && mode != "" {
		switch mode {
		case NotifyModeSound:
			c.Notify.CardEnabled = false
		case NotifyModeSilent:
			c.Notify.CardEnabled = false
			c.Notify.SoundEnabled = false
		}
	}
	c.Notify.Mode = ""
	if strings.TrimSpace(c.Log.Level) == "" {
		c.Log.Level = d.Log.Level
	} else if normalized, err := NormalizeLogLevel(c.Log.Level); err == nil {
		c.Log.Level = normalized
	}
	if strings.TrimSpace(c.Update.Channel) == "" {
		c.Update.Channel = d.Update.Channel
	}
	for i := range c.Repos {
		if c.Repos[i].Type == "" {
			c.Repos[i].Type = "github"
		}
	}
}

// ParseProxy validates an optional proxy address. It returns nil for an
// empty value and otherwise a URL with a normalised lowercase scheme. The
// supported schemes are http, https, socks5 and socks5h.
func ParseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New(locales.ConfigErrProxyInvalid(raw, err.Error()))
	}
	u.Scheme = strings.ToLower(u.Scheme)
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, errors.New(locales.ConfigErrProxyScheme(u.Scheme))
	}
	if u.Host == "" {
		return nil, errors.New(locales.ConfigErrProxyHost(raw))
	}
	return u, nil
}

// Validate checks the configuration for contradictions.
func (c Config) Validate() error {
	switch c.Theme {
	case ThemeLight, ThemeDark, ThemeAuto:
	default:
		return errors.New(locales.ConfigErrTheme(string(c.Theme)))
	}
	if c.Poll.Interval.D() <= 0 {
		return errors.New(locales.ConfigErrPollInterval())
	}
	if c.Poll.Concurrency < 1 {
		return errors.New(locales.ConfigErrPollConcurrency())
	}
	if c.Poll.HistoryLimit != 0 && (c.Poll.HistoryLimit < MinHistoryLimit || c.Poll.HistoryLimit > MaxHistoryLimit) {
		return errors.New(locales.ConfigErrHistoryLimit(MinHistoryLimit, MaxHistoryLimit))
	}
	if c.Notify.Duration.D() <= 0 {
		return errors.New(locales.ConfigErrNotifyDuration())
	}
	if _, err := NormalizeNotifyChannel(c.Notify.Channel); err != nil {
		return err
	}
	if _, err := NormalizeNotifyMode(c.Notify.Mode); err != nil {
		return errors.New(locales.ConfigErrNotifyModeField(err.Error()))
	}
	if _, err := NormalizeNotifyMode(c.Notify.FullscreenMode); err != nil {
		return errors.New(locales.ConfigErrNotifyFullscreenMode(err.Error()))
	}
	if _, err := NormalizeNotifyMode(c.Notify.ProcessMode); err != nil {
		return errors.New(locales.ConfigErrNotifyProcessMode(err.Error()))
	}
	if _, err := NormalizeLogLevel(c.Log.Level); err != nil {
		return err
	}
	if _, err := ParseProxy(c.HTTP.Proxy); err != nil {
		return err
	}
	if _, err := NormalizeUpdateChannel(c.Update.Channel); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(c.Repos))
	for i, r := range c.Repos {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			return errors.New(locales.ConfigErrRepoNameRequired(i))
		}
		if _, ok := seen[name]; ok {
			return errors.New(locales.ConfigErrRepoDuplicateName(name))
		}
		seen[name] = struct{}{}
		switch strings.ToLower(strings.TrimSpace(r.Type)) {
		case "github", "gitee", "gitcode", "cnb.cool", "atom":
		default:
			return errors.New(locales.ConfigErrRepoUnknownType(name, r.Type))
		}
		if strings.TrimSpace(r.URL) == "" {
			return errors.New(locales.ConfigErrRepoURLRequired(name))
		}
		if _, err := NormalizeReleaseScope(r.ReleaseScope); err != nil {
			return errors.New(locales.ConfigErrRepoReleaseScope(name, err.Error()))
		}
		if r.Interval.D() < 0 {
			return errors.New(locales.ConfigErrRepoIntervalNegative(name))
		}
		if err := r.Filter.Validate(); err != nil {
			return errors.New(locales.ConfigErrRepoFilter(name, err.Error()))
		}
		if _, err := NormalizeNotifyMode(r.NotifyMode); err != nil {
			return errors.New(locales.ConfigErrRepoNotifyMode(name, err.Error()))
		}
		if len([]rune(strings.TrimSpace(r.Group))) > MaxGroupLength {
			return errors.New(locales.ConfigErrRepoGroupTooLong(name, MaxGroupLength))
		}
	}
	return nil
}

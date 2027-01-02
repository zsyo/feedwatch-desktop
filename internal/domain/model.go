// Package domain holds the implementation-neutral data model shared by every
// source, notifier and store. It must not import any other internal package.
package domain

import (
	"net/http"
	"time"
)

// SchemaVersion allows the state file format to evolve without breaking
// existing deployments. Version 2 invalidates cached validators once after
// the stable-release filter began accepting trailing release metadata.
const SchemaVersion = 2

// Release is one entry from a release feed, normalised into a common shape.
// ID is the deduplication key (the Atom <id> when available) and must be
// stable across polls.
type Release struct {
	ID          string
	Feed        string
	Title       string
	Version     string // display value, e.g. "go1.27.3" / "v3.15.2" / "1.99.1"
	CoreVersion string // numeric core, e.g. "1.27.3", used for sorting
	URL         string
	PublishedAt time.Time
	UpdatedAt   time.Time
	Summary     string
	// Message is the full release notes as plain text with line breaks kept.
	Message     string
	ContentHTML string
	IsStable    bool
}

// EffectiveTime returns the best available timestamp for ordering.
func (r Release) EffectiveTime() time.Time {
	if !r.PublishedAt.IsZero() {
		return r.PublishedAt
	}
	return r.UpdatedAt
}

// Key is the stable identity used by the UI and by per-release read state.
func (r Release) Key() string {
	if r.ID != "" {
		return r.ID
	}
	if r.URL != "" {
		return r.URL
	}
	return r.Title
}

// FeedState is the persisted knowledge about a single configured feed.
type FeedState struct {
	SeenIDs      map[string]time.Time `json:"seen_ids"`
	ETag         string               `json:"etag,omitempty"`
	LastModified string               `json:"last_modified,omitempty"`
	// omitzero (Go 1.24+) is the correct "skip zero value" tag for structs:
	// omitempty never worked on time.Time, so this used to write
	// "0001-01-01T00:00:00Z" into the state file for untouched feeds.
	LastChecked time.Time `json:"last_checked,omitzero"`
	LastVersion string    `json:"last_version,omitempty"`
	// Releases holds the latest filtered releases from the last successful
	// fetch, so the UI can show what a subscription currently offers.
	Releases []Release `json:"releases,omitempty"`
	// ReadIDs records releases the user has opened. Releases without an
	// entry are new until the row or the view action is used.
	ReadIDs map[string]time.Time `json:"read_ids,omitempty"`
	// UnavailableCode records a permanent HTTP status (404, 410, 451) that
	// made the feed unreachable. Non-zero means subsequent polls skip it.
	UnavailableCode int `json:"unavailable_code,omitempty"`
	// ErrorKind and ErrorAt record the most recent visible fetch error for
	// the UI badge. They are cleared on the next successful fetch or 304.
	ErrorKind string    `json:"error_kind,omitempty"`
	ErrorAt   time.Time `json:"error_at,omitzero"`
}

// NeedsMessageRefresh reports whether the cached releases predate the full
// Message field and need a fresh fetch to fill it.
func (fs *FeedState) NeedsMessageRefresh() bool {
	if fs == nil || len(fs.Releases) == 0 {
		return false
	}
	for _, r := range fs.Releases {
		if r.Summary != "" && r.Message == "" {
			return true
		}
	}
	return false
}

// Feed error kinds shown as red badges in the UI.
const (
	FeedErrorNotFound = "not_found"
	FeedErrorGone     = "gone"
	FeedErrorDMCA     = "dmca"
	FeedErrorRedirect = "redirect"
)

// FeedError is the UI-facing summary of a subscription's current fetch error.
type FeedError struct {
	Kind string
	At   time.Time
}

// FeedErrorKindForStatus maps a permanent HTTP status to its badge kind.
func FeedErrorKindForStatus(code int) string {
	switch code {
	case http.StatusNotFound:
		return FeedErrorNotFound
	case http.StatusGone:
		return FeedErrorGone
	case http.StatusUnavailableForLegalReasons:
		return FeedErrorDMCA
	default:
		return ""
	}
}

// FeedSnapshot is a read-only view of one feed's latest poll for the UI.
type FeedSnapshot struct {
	LastChecked time.Time
	LastVersion string
	Releases    []Release
	UnreadIDs   map[string]bool
	Error       FeedError
}

// FeedCandidate is one subscription address found by feed discovery.
type FeedCandidate struct {
	// Type is a source type: "github", "gitee", "gitcode", "cnb.cool" or
	// "atom".
	Type string
	// URL is owner/repo for repository release sources, or a feed URL for
	// Atom.
	URL   string
	Title string
}

// FeedCheckStatus is the outcome of one feed within a check cycle.
type FeedCheckStatus string

const (
	FeedCheckPending   FeedCheckStatus = "pending"
	FeedCheckOK        FeedCheckStatus = "ok"
	FeedCheckUnchanged FeedCheckStatus = "unchanged"
	FeedCheckFailed    FeedCheckStatus = "failed"
	FeedCheckSkipped   FeedCheckStatus = "skipped"
)

// FeedCheckResult is one feed's state or result within a check cycle.
type FeedCheckResult struct {
	Feed   string
	Status FeedCheckStatus
	Error  string
}

// CheckProgress summarizes the current or most recent check cycle.
type CheckProgress struct {
	Running    bool
	StartedAt  time.Time
	FinishedAt time.Time
	Total      int
	Done       int
	Results    []FeedCheckResult
}

// SeenState is the whole persisted state, keyed by feed name.
type SeenState struct {
	SchemaVersion int                   `json:"schema_version"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
	Feeds         map[string]*FeedState `json:"feeds"`
}

// NewSeenState builds an empty state ready for a first run.
func NewSeenState() SeenState {
	now := time.Now().UTC()
	return SeenState{
		SchemaVersion: SchemaVersion,
		CreatedAt:     now,
		UpdatedAt:     now,
		Feeds:         make(map[string]*FeedState),
	}
}

// EnsureFeed returns the state for name, creating it when missing.
func (s *SeenState) EnsureFeed(name string) *FeedState {
	if s.Feeds == nil {
		s.Feeds = make(map[string]*FeedState)
	}
	fs := s.Feeds[name]
	if fs == nil {
		fs = &FeedState{SeenIDs: make(map[string]time.Time)}
		s.Feeds[name] = fs
	}
	if fs.SeenIDs == nil {
		fs.SeenIDs = make(map[string]time.Time)
	}
	if fs.ReadIDs == nil {
		fs.ReadIDs = make(map[string]time.Time)
	}
	return fs
}

// NotificationKind distinguishes the first-run snapshot from later release
// notifications, so a single template can render both.
type NotificationKind string

const (
	KindBaseline    NotificationKind = "baseline"
	KindNewReleases NotificationKind = "new_releases"
)

// ReleaseItem is one row in a notification.
type ReleaseItem struct {
	Feed        string
	Version     string
	URL         string
	PublishedAt time.Time
	IsNew       bool
}

// Notification is a channel-neutral payload. Each Notifier renders it in its
// own format; the watcher never knows how it is delivered.
type Notification struct {
	Kind        NotificationKind
	GeneratedAt time.Time
	Items       []ReleaseItem
	// Scope optionally names the single feed this notification covers. It is
	// set only for per_feed batches, so templates can put the project name in
	// the subject. Empty for digest notifications and for the baseline.
	Scope string
}

// UpdateStatus is the result of comparing the running version with the latest
// matching release.
type UpdateStatus string

const (
	UpdateAvailable UpdateStatus = "available"
	UpdateCurrent   UpdateStatus = "current"
	UpdateNone      UpdateStatus = "none"
)

// UpdateInfo is the channel-neutral result shown by the settings page.
type UpdateInfo struct {
	Status  UpdateStatus
	Version string
	URL     string
}

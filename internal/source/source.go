// Package source defines the data-source contract and its registry.
// Implementations live in subpackages (see ./atom). The watcher only knows
// this interface, so a new source type never touches the core logic.
package source

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"feedwatch/internal/domain"
)

var ErrUnknownType = errors.New("unknown source type")

// HTTPStatusError carries the status code of a failed feed request, so the
// watcher can distinguish permanent "cannot reach this feed anymore" errors
// from transient ones without depending on a concrete source implementation.
type HTTPStatusError struct {
	Code int
}

func (e *HTTPStatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// PermanentErrorCode reports whether code means the feed can no longer be
// accessed and should be skipped on later polls. 403 is deliberately excluded:
// GitHub can return it for rate limiting or temporary access problems.
func PermanentErrorCode(code int) bool {
	switch code {
	case http.StatusNotFound, http.StatusGone, http.StatusUnavailableForLegalReasons:
		return true
	default:
		return false
	}
}

// PermanentError returns the permanent HTTP status code carried by err, or 0
// when err is transient or has no HTTP status code.
func PermanentError(err error) int {
	var se *HTTPStatusError
	if errors.As(err, &se) && PermanentErrorCode(se.Code) {
		return se.Code
	}
	return 0
}

// RedirectContentError reports that following a 3xx redirect did not yield a
// usable feed, for example when the server redirected to an HTML page.
type RedirectContentError struct {
	Err      error
	FinalURL string
}

func (e *RedirectContentError) Error() string {
	if e.FinalURL != "" {
		return fmt.Sprintf("redirected feed content is invalid (final url %s): %v", e.FinalURL, e.Err)
	}
	return fmt.Sprintf("redirected feed content is invalid: %v", e.Err)
}

func (e *RedirectContentError) Unwrap() error { return e.Err }

// Source returns every entry currently visible in the feed window (before
// filtering). The watcher performs the diff against the persisted seen IDs.
type Source interface {
	Type() string
	Fetch(ctx context.Context, since Cursor) (Result, error)
}

// Cursor carries conditional-request validators from the previous poll.
type Cursor struct {
	ETag         string
	LastModified string
}

type Result struct {
	Releases     []domain.Release
	ETag         string
	LastModified string
	// NotModified means HTTP 304: the watcher must not diff or clear seen IDs.
	NotModified bool
}

type SourceSpec struct {
	Name    string
	Type    string
	URL     string
	Options map[string]string
	// Client is optional; mainly used by tests to inject an httptest client.
	Client *http.Client
}

type Factory func(spec SourceSpec, log *slog.Logger) (Source, error)

type Registry struct{ m map[string]Factory }

func NewRegistry() *Registry { return &Registry{m: make(map[string]Factory)} }

func (r *Registry) Register(typ string, f Factory) { r.m[typ] = f }

func (r *Registry) Build(spec SourceSpec, log *slog.Logger) (Source, error) {
	f, ok := r.m[spec.Type]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, spec.Type)
	}
	return f(spec, log)
}

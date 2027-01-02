// Package forge implements source.Source for hosting platforms that expose
// repository releases as a JSON list. Gitee, GitCode and CNB each have their
// own source type so an address is validated against the platform it belongs
// to instead of being pooled into one generic JSON subscription.
package forge

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"feedwatch/internal/source"
)

const (
	GiteeType   = "gitee"
	GitCodeType = "gitcode"
	CNBType     = "cnb.cool"
)

// Types lists the registry keys implemented by this package.
var Types = []string{GiteeType, GitCodeType, CNBType}

const (
	maxBodyBytes    = 16 << 20 // 16 MiB guard against an abnormal response
	defaultPageSize = 30
)

type platform struct {
	typ     string
	host    string
	apiBase string
}

func platformFor(typ string) (platform, bool) {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case GiteeType:
		return platform{typ: GiteeType, host: "gitee.com", apiBase: "https://gitee.com/api/v5"}, true
	case GitCodeType:
		return platform{typ: GitCodeType, host: "gitcode.com", apiBase: "https://api.gitcode.com/api/v5"}, true
	case CNBType:
		return platform{typ: CNBType, host: "cnb.cool", apiBase: "https://cnb.cool"}, true
	default:
		return platform{}, false
	}
}

func (p platform) apiEndpoint(base, owner, repo string) string {
	switch p.typ {
	case CNBType:
		return base + "/" + owner + "/" + repo + "/-/releases"
	default:
		return base + "/repos/" + owner + "/" + repo + "/releases"
	}
}

func (p platform) pageQuery() url.Values {
	q := url.Values{}
	switch p.typ {
	case GiteeType:
		q.Set("direction", "desc")
		q.Set("per_page", strconv.Itoa(defaultPageSize))
		q.Set("page", "1")
	case GitCodeType:
		q.Set("per_page", strconv.Itoa(defaultPageSize))
		q.Set("page", "1")
	case CNBType:
		q.Set("page", "1")
		q.Set("page_size", strconv.Itoa(defaultPageSize))
	}
	return q
}

func (p platform) releasePageURL(owner, repo, tag string) string {
	if tag == "" {
		return ""
	}
	base := "https://" + p.host + "/" + owner + "/" + repo
	switch p.typ {
	case GitCodeType:
		return base + "/releases/" + url.PathEscape(tag)
	case CNBType:
		return base + "/-/releases/tag/" + url.PathEscape(tag)
	default:
		return base + "/releases/tag/" + url.PathEscape(tag)
	}
}

// Source fetches the releases of one repository on Gitee, GitCode or CNB.
// The platforms expose a prerelease flag, so the source layer filters by
// release scope and the filter package leaves IsStable alone.
type Source struct {
	typ          string
	name         string
	owner        string
	repo         string
	platform     platform
	url          string
	query        url.Values
	token        string
	tokenInQuery bool
	userAgent    string
	client       *http.Client
	policy       contentPolicy
	scope        ReleaseScope
	limit        int
	retryMax     int
	retryDelay   time.Duration
	conditional  bool
	log          *slog.Logger
}

func optionDuration(o map[string]string, key string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(o[key])
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("forge: option %s: %w", key, err)
	}
	return d, nil
}

func optionInt(o map[string]string, key string, def int) (int, error) {
	v := strings.TrimSpace(o[key])
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("forge: option %s must be a non-negative integer, got %q", key, v)
	}
	return n, nil
}

func optionBool(o map[string]string, key string, def bool) (bool, error) {
	v := strings.TrimSpace(o[key])
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("forge: option %s must be a boolean, got %q", key, v)
	}
	return b, nil
}

func newSource(spec source.SourceSpec, log *slog.Logger) (*Source, error) {
	if log == nil {
		log = slog.Default()
	}
	p, ok := platformFor(spec.Type)
	if !ok {
		return nil, fmt.Errorf("forge: unknown source type %q", spec.Type)
	}
	owner, repo, err := p.normalizeRepo(spec.URL)
	if err != nil {
		return nil, err
	}
	timeout, err := optionDuration(spec.Options, "http_timeout", 15*time.Second)
	if err != nil {
		return nil, err
	}
	retryMax, err := optionInt(spec.Options, "retry_max", 3)
	if err != nil {
		return nil, err
	}
	base, err := optionDuration(spec.Options, "retry_base_delay", 500*time.Millisecond)
	if err != nil {
		return nil, err
	}
	conditional, err := optionBool(spec.Options, "conditional", true)
	if err != nil {
		return nil, err
	}
	scope, err := ParseScope(spec.Options["release_scope"])
	if err != nil {
		return nil, err
	}
	limit, err := optionInt(spec.Options, "release_limit", 0)
	if err != nil {
		return nil, err
	}
	api := strings.TrimRight(strings.TrimSpace(spec.Options["api_base"]), "/")
	if api == "" {
		api = p.apiBase
	}
	ua := strings.TrimSpace(spec.Options["user_agent"])
	if ua == "" {
		ua = "feedwatch/1.0"
	}
	client := spec.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	return &Source{
		typ:          p.typ,
		name:         spec.Name,
		owner:        owner,
		repo:         repo,
		platform:     p,
		url:          p.apiEndpoint(api, owner, repo),
		query:        p.pageQuery(),
		token:        strings.TrimSpace(spec.Options["token"]),
		tokenInQuery: p.typ == GiteeType,
		userAgent:    ua,
		client:       client,
		policy:       parsePolicy(spec.Options["content_policy"]),
		scope:        scope,
		limit:        limit,
		retryMax:     retryMax,
		retryDelay:   base,
		conditional:  conditional,
		log:          log,
	}, nil
}

// New matches source.Factory and is registered for every type in Types.
func New(spec source.SourceSpec, log *slog.Logger) (source.Source, error) {
	return newSource(spec, log)
}

func (s *Source) Type() string { return s.typ }

func (s *Source) Fetch(ctx context.Context, since source.Cursor) (source.Result, error) {
	var lastErr error
	var retryAfter time.Duration
	for attempt := 0; attempt <= s.retryMax; attempt++ {
		if attempt > 0 {
			if err := wait(ctx, s.backoff(attempt-1, retryAfter)); err != nil {
				return source.Result{}, err
			}
		}
		res, retry, after, err := s.fetchOnce(ctx, since)
		if err == nil {
			return res, nil
		}
		lastErr = err
		retryAfter = after
		if !retry {
			return source.Result{}, err
		}
		if attempt == s.retryMax {
			break
		}
		s.log.Warn("forge fetch failed, retrying",
			"source", s.typ, "repo", s.owner+"/"+s.repo, "url", s.url, "attempt", attempt+1, "err", err)
	}
	return source.Result{}, lastErr
}

func (s *Source) backoff(attempt int, retryAfter time.Duration) time.Duration {
	exponential := min(s.retryDelay*time.Duration(1<<min(attempt, 10)), 30*time.Second)
	return min(max(exponential, retryAfter), 60*time.Second)
}

func wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *Source) fetchOnce(ctx context.Context, since source.Cursor) (source.Result, bool, time.Duration, error) {
	zero := source.Result{}
	u, err := url.Parse(s.url)
	if err != nil {
		return zero, false, 0, fmt.Errorf("forge: build request url: %w", err)
	}
	q := u.Query()
	maps.Copy(q, s.query)
	if s.token != "" && s.tokenInQuery {
		q.Set("access_token", s.token)
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return zero, false, 0, fmt.Errorf("forge: build request: %w", err)
	}
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "application/json")
	if s.token != "" && !s.tokenInQuery {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if s.conditional {
		if since.ETag != "" {
			req.Header.Set("If-None-Match", since.ETag)
		}
		if since.LastModified != "" {
			req.Header.Set("If-Modified-Since", since.LastModified)
		}
	}

	s.log.Debug("forge request started", "source", s.typ, "repo", s.owner+"/"+s.repo,
		"url", s.url, "has_etag", since.ETag != "", "has_last_modified", since.LastModified != "")
	resp, err := s.client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return zero, false, 0, ctxErr
		}
		return zero, true, 0, fmt.Errorf("forge: GET %s: %w", s.url, err)
	}
	defer resp.Body.Close()

	etag := resp.Header.Get("ETag")
	lastModified := resp.Header.Get("Last-Modified")
	switch {
	case resp.StatusCode == http.StatusNotModified:
		return source.Result{NotModified: true, ETag: etag, LastModified: lastModified}, false, 0, nil
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return zero, true, parseRetryAfter(resp.Header, time.Now()), &source.HTTPStatusError{Code: resp.StatusCode}
	case resp.StatusCode != http.StatusOK:
		return zero, false, 0, &source.HTTPStatusError{Code: resp.StatusCode}
	}

	releases, err := parseReleases(resp.Body, s.platform, s.owner, s.repo, s.name, s.scope, s.policy, s.limit)
	if err != nil {
		return zero, false, 0, err
	}
	s.log.Debug("forge releases fetched", "source", s.typ, "repo", s.owner+"/"+s.repo, "releases", len(releases))
	return source.Result{Releases: releases, ETag: etag, LastModified: lastModified}, false, 0, nil
}

func parseRetryAfter(h http.Header, now time.Time) time.Duration {
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
		if t, err := http.ParseTime(v); err == nil {
			if d := t.Sub(now); d > 0 {
				return d
			}
		}
	}
	if v := strings.TrimSpace(h.Get("X-RateLimit-Reset")); v != "" {
		if epoch, err := strconv.ParseInt(v, 10, 64); err == nil {
			if d := time.Unix(epoch, 0).Sub(now); d > 0 {
				return d
			}
		}
	}
	return 0
}

var _ source.Source = (*Source)(nil)

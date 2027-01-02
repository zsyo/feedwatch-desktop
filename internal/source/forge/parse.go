package forge

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"feedwatch/internal/domain"
)

// ReleaseScope selects which releases are turned into domain releases.
type ReleaseScope string

const (
	ScopeStable     ReleaseScope = "stable"
	ScopePrerelease ReleaseScope = "prerelease"
	ScopeAll        ReleaseScope = "all"
)

// ParseScope validates an option value and returns the normalised scope.
// An empty option means "stable".
func ParseScope(raw string) (ReleaseScope, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ScopeStable, nil
	}
	scope := ReleaseScope(s)
	switch scope {
	case ScopeStable, ScopePrerelease, ScopeAll:
		return scope, nil
	default:
		return "", fmt.Errorf("forge: release_scope must be stable, prerelease or all, got %q", raw)
	}
}

var repoPartRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validRepoPart(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return repoPartRe.MatchString(s)
}

// normalizeRepo accepts "owner/repo" or a repository URL on the platform's
// host (with optional trailing path such as /releases) and returns its two
// parts. URLs on other hosts are rejected so a Gitee subscription cannot
// silently point at another platform.
func (p platform) normalizeRepo(raw string) (string, string, error) {
	original := strings.TrimSpace(raw)
	s := original
	if s == "" {
		return "", "", errors.New("forge: repository is required (expected owner/repo)")
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/")
	lower := strings.ToLower(s)
	matched := false
	for _, prefix := range []string{"https://" + p.host + "/", "http://" + p.host + "/", p.host + "/"} {
		if strings.HasPrefix(lower, prefix) {
			s = s[len(prefix):]
			matched = true
			break
		}
	}
	if !matched && strings.Contains(s, "://") {
		return "", "", fmt.Errorf("forge: %s subscription expects a %s repository URL or owner/repo, got %q", p.typ, p.host, original)
	}
	segs := strings.Split(s, "/")
	if !matched && len(segs) != 2 {
		return "", "", fmt.Errorf("forge: %s subscription expects a %s repository URL or owner/repo, got %q", p.typ, p.host, original)
	}
	if len(segs) < 2 {
		return "", "", fmt.Errorf("forge: %s subscription expects owner/repo, got %q", p.typ, original)
	}
	owner := segs[0]
	repo := strings.TrimSuffix(segs[1], ".git")
	if !validRepoPart(owner) || !validRepoPart(repo) {
		return "", "", fmt.Errorf("forge: %s subscription expects owner/repo, got %q", p.typ, original)
	}
	return owner, repo, nil
}

// flexString decodes a JSON string or number as text. Gitee returns a numeric
// release id while CNB returns a string id.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = ""
		return nil
	}
	if s[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = flexString(v)
		return nil
	}
	*f = flexString(s)
	return nil
}

type releaseRow struct {
	ID          flexString `json:"id"`
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	Body        string     `json:"body"`
	Prerelease  bool       `json:"prerelease"`
	Draft       bool       `json:"draft"`
	CreatedAt   *string    `json:"created_at"`
	PublishedAt *string    `json:"published_at"`
	UpdatedAt   *string    `json:"updated_at"`
}

var (
	scriptStyleRe = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	tagRe         = regexp.MustCompile(`(?s)<[^>]+>`)
	whitespaceRe  = regexp.MustCompile(`\s+`)
	coreRe        = regexp.MustCompile(`\d+(?:\.\d+)+`)
	brRe          = regexp.MustCompile(`(?i)<br\s*/?>`)
	blockTagRe    = regexp.MustCompile(`(?i)</?(p|div|li|tr|h[1-6]|ul|ol|pre|blockquote|section|article|table|thead|tbody|summary|details|hr)(\s[^>]*)?>`)
)

const maxSummaryRunes = 200

func stripHTML(s string) string {
	s = scriptStyleRe.ReplaceAllString(s, " ")
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = whitespaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if runes := []rune(s); len(runes) > maxSummaryRunes {
		s = string(runes[:maxSummaryRunes]) + "…"
	}
	return s
}

// htmlToMessage converts a release body to plain text, keeping line breaks
// and paragraph spacing.
func htmlToMessage(raw string) string {
	s := scriptStyleRe.ReplaceAllString(raw, "")
	s = brRe.ReplaceAllString(s, "\n")
	s = blockTagRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			if blank || len(out) == 0 {
				continue
			}
			blank = true
			out = append(out, "")
			continue
		}
		blank = false
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

type contentPolicy string

const (
	policyNone contentPolicy = "none"
	policyText contentPolicy = "text"
	policyHTML contentPolicy = "html"
)

func parsePolicy(s string) contentPolicy {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none":
		return policyNone
	case "html":
		return policyHTML
	default:
		return policyText
	}
}

func fillBody(r *domain.Release, raw string, policy contentPolicy) {
	if raw == "" {
		return
	}
	switch policy {
	case policyHTML:
		r.ContentHTML = raw
		r.Summary = stripHTML(raw)
		r.Message = htmlToMessage(raw)
	case policyText:
		r.Summary = stripHTML(raw)
		r.Message = htmlToMessage(raw)
	case policyNone:
		// deliberately empty
	}
}

func inScope(prerelease bool, scope ReleaseScope) bool {
	switch scope {
	case ScopeStable:
		return !prerelease
	case ScopePrerelease:
		return prerelease
	case ScopeAll:
		return true
	default:
		return false
	}
}

func parseTime(field string, raw *string) (time.Time, error) {
	if raw == nil {
		return time.Time{}, nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("forge: parse %s %q: %w", field, s, err)
	}
	return t, nil
}

func makeRelease(id, title, version, url, body, feedName string, published, updated time.Time, prerelease bool, policy contentPolicy) domain.Release {
	title = strings.TrimSpace(title)
	version = strings.TrimSpace(version)
	if title == "" {
		title = version
	}
	if published.IsZero() {
		published = updated
	}
	core := coreRe.FindString(version)
	if core == "" {
		core = coreRe.FindString(title)
	}
	r := domain.Release{
		ID:          id,
		Feed:        feedName,
		Title:       title,
		Version:     version,
		CoreVersion: core,
		URL:         strings.TrimSpace(url),
		PublishedAt: published,
		UpdatedAt:   updated,
		IsStable:    !prerelease,
	}
	fillBody(&r, body, policy)
	return r
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// parseReleases maps a platform's JSON releases array to domain releases.
// Drafts are skipped, entries are filtered by the authoritative prerelease
// flag and sorted newest first, then release_limit is applied.
func parseReleases(r io.Reader, p platform, owner, repo, feedName string, scope ReleaseScope, policy contentPolicy, limit int) ([]domain.Release, error) {
	counter := &countingReader{r: r}
	var rows []releaseRow
	if err := json.NewDecoder(io.LimitReader(counter, maxBodyBytes+1)).Decode(&rows); err != nil {
		if counter.n > maxBodyBytes {
			return nil, fmt.Errorf("forge: body exceeds %d bytes", maxBodyBytes)
		}
		return nil, fmt.Errorf("forge: parse releases response: %w", err)
	}
	out := make([]domain.Release, 0, len(rows))
	for _, row := range rows {
		if row.Draft || !inScope(row.Prerelease, scope) {
			continue
		}
		tag := strings.TrimSpace(row.TagName)
		title := strings.TrimSpace(row.Name)
		version := tag
		if version == "" {
			version = title
		}
		id := strings.TrimSpace(string(row.ID))
		if id == "" {
			id = tag
		}
		if id == "" {
			continue
		}
		created, err := parseTime("created_at", row.CreatedAt)
		if err != nil {
			return nil, err
		}
		updated, err := parseTime("updated_at", row.UpdatedAt)
		if err != nil {
			return nil, err
		}
		published, err := parseTime("published_at", row.PublishedAt)
		if err != nil {
			return nil, err
		}
		if published.IsZero() {
			published = created
		}
		if updated.IsZero() {
			updated = created
		}
		if published.IsZero() {
			published = updated
		}
		out = append(out, makeRelease(
			p.typ+":"+id, title, version, p.releasePageURL(owner, repo, tag), row.Body, feedName,
			published, updated, row.Prerelease, policy,
		))
	}
	slices.SortStableFunc(out, func(a, b domain.Release) int {
		return b.EffectiveTime().Compare(a.EffectiveTime())
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

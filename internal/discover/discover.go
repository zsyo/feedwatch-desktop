// Package discover finds subscription feed addresses from a pasted URL. It
// recognises GitHub, Gitee, GitCode and CNB repositories, direct Atom/RSS
// feeds, fine-grained Git hosting pages that expose a release feed
// (GitLab, Gitea and Forgejo), HTML pages that advertise feeds through
// <link rel="alternate">, and common feed paths.
package discover

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"feedwatch/internal/domain"
)

const maxProbeBody = 2 << 20 // 2 MiB guard against an abnormal response

// Discover returns subscription candidates for raw input. It falls back to
// probing common feed paths when an HTML page has no feed links. It returns
// no candidates and a nil error when nothing could be found.
func Discover(ctx context.Context, client *http.Client, userAgent, raw string) ([]domain.FeedCandidate, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("discover: url is required")
	}
	if client == nil {
		client = &http.Client{}
	}
	if c, ok := githubCandidate(raw); ok {
		return []domain.FeedCandidate{c}, nil
	}
	if c, ok := forgeCandidate(raw); ok {
		return []domain.FeedCandidate{c}, nil
	}
	base, err := parseInput(raw)
	if err != nil {
		return nil, err
	}
	body, header, finalURL, err := fetch(ctx, client, userAgent, base.String())
	if err != nil {
		return nil, err
	}
	baseURL, err := url.Parse(finalURL)
	if err != nil {
		baseURL = base
	}
	if looksLikeFeed(header.Get("Content-Type"), body) {
		return []domain.FeedCandidate{{
			Type:  "atom",
			URL:   finalURL,
			Title: feedTitle(body),
		}}, nil
	}
	// Gitea and Forgejo serve a repository's release feed at
	// /<owner>/<repo>/releases.atom, while their repository pages also
	// negotiate an activity feed (commits) on the plain repository URL.
	if isGiteaPage(body) {
		if repo := repoPageURL(baseURL); repo != "" {
			if c, ok := probeFeed(ctx, client, userAgent, repo+"/releases.atom"); ok {
				return []domain.FeedCandidate{c}, nil
			}
		}
	}
	// GitLab serves a project's releases feed at /<project>/-/releases.atom;
	// nested groups keep the full namespace path in <project>.
	if isGitLabPage(baseURL, body) {
		if c, ok := probeGitLabReleases(ctx, client, userAgent, baseURL); ok {
			return []domain.FeedCandidate{c}, nil
		}
	}
	if candidates := htmlFeedLinks(baseURL, body); len(candidates) > 0 {
		return candidates, nil
	}
	return probeCommonPaths(ctx, client, userAgent, baseURL)
}

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

func validOwner(s string) bool {
	return len(s) <= 39 && ownerRe.MatchString(s)
}

func validRepo(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return repoRe.MatchString(s)
}

// githubCandidate resolves a GitHub repository input without a network
// request: owner/repo, github.com/owner/repo, or a repository page URL. A
// GitHub feed URL such as releases.atom is returned as an Atom candidate.
func githubCandidate(raw string) (domain.FeedCandidate, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return domain.FeedCandidate{}, false
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/")

	lower := strings.ToLower(s)
	const hostPrefix = "github.com/"
	var rest string
	switch {
	case strings.HasPrefix(lower, "https://"+hostPrefix):
		rest = s[len("https://")+len(hostPrefix):]
	case strings.HasPrefix(lower, "http://"+hostPrefix):
		rest = s[len("http://")+len(hostPrefix):]
	case strings.HasPrefix(lower, hostPrefix):
		rest = s[len(hostPrefix):]
	default:
		if strings.Contains(s, "://") {
			return domain.FeedCandidate{}, false
		}
		segs := strings.Split(s, "/")
		if len(segs) != 2 {
			return domain.FeedCandidate{}, false
		}
		owner, repo := segs[0], strings.TrimSuffix(segs[1], ".git")
		if !validOwner(owner) || !validRepo(repo) {
			return domain.FeedCandidate{}, false
		}
		return domain.FeedCandidate{Type: "github", URL: owner + "/" + repo}, true
	}

	segs := strings.Split(rest, "/")
	if len(segs) < 2 {
		return domain.FeedCandidate{}, false
	}
	owner, repo := segs[0], strings.TrimSuffix(segs[1], ".git")
	if !validOwner(owner) || !validRepo(repo) {
		return domain.FeedCandidate{}, false
	}
	if len(segs) >= 3 {
		switch strings.ToLower(segs[2]) {
		case "releases.atom", "tags.atom", "commits.atom":
			return domain.FeedCandidate{
				Type: "atom",
				URL:  "https://github.com/" + owner + "/" + repo + "/" + segs[2],
			}, true
		}
	}
	return domain.FeedCandidate{Type: "github", URL: owner + "/" + repo}, true
}

// forgeHosts maps repository hosting domains to the source type used for
// their JSON releases API.
var forgeHosts = []struct {
	host string
	typ  string
}{
	{"gitee.com", "gitee"},
	{"gitcode.com", "gitcode"},
	{"cnb.cool", "cnb.cool"},
}

var forgePartRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validForgePart(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return forgePartRe.MatchString(s)
}

// forgeCandidate resolves a Gitee, GitCode or CNB repository URL without a
// network request. Repository pages, release pages and sub paths all yield
// the owner/repo address consumed by the corresponding source type.
func forgeCandidate(raw string) (domain.FeedCandidate, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return domain.FeedCandidate{}, false
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/")
	lower := strings.ToLower(s)
	for _, fh := range forgeHosts {
		var rest string
		switch {
		case strings.HasPrefix(lower, "https://"+fh.host+"/"):
			rest = s[len("https://")+len(fh.host)+1:]
		case strings.HasPrefix(lower, "http://"+fh.host+"/"):
			rest = s[len("http://")+len(fh.host)+1:]
		case strings.HasPrefix(lower, fh.host+"/"):
			rest = s[len(fh.host)+1:]
		default:
			continue
		}
		segs := strings.Split(rest, "/")
		if len(segs) < 2 {
			return domain.FeedCandidate{}, false
		}
		owner, repo := segs[0], strings.TrimSuffix(segs[1], ".git")
		if !validForgePart(owner) || !validForgePart(repo) {
			return domain.FeedCandidate{}, false
		}
		return domain.FeedCandidate{Type: fh.typ, URL: owner + "/" + repo}, true
	}
	return domain.FeedCandidate{}, false
}

// isGitLabPage reports whether the URL host or the page content looks like a
// GitLab instance.
func isGitLabPage(u *url.URL, body []byte) bool {
	if u != nil && u.Host != "" && strings.Contains(strings.ToLower(u.Hostname()), "gitlab") {
		return true
	}
	head := body
	if len(head) > 64<<10 {
		head = head[:64<<10]
	}
	return strings.Contains(strings.ToLower(string(head)), "gitlab")
}

// probeGitLabReleases builds the project's /-/releases.atom URL and probes
// it. A GitLab project path may contain nested groups and may be followed by
// a /-/ route such as /-/tree/main, both of which are reduced to the project
// root before probing.
func probeGitLabReleases(ctx context.Context, client *http.Client, userAgent string, base *url.URL) (domain.FeedCandidate, bool) {
	if base == nil || base.Host == "" {
		return domain.FeedCandidate{}, false
	}
	p := strings.TrimSuffix(strings.TrimRight(base.Path, "/"), ".git")
	if i := strings.Index(p, "/-/"); i >= 0 {
		p = p[:i]
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	if len(segs) < 2 || segs[0] == "" || segs[1] == "" {
		return domain.FeedCandidate{}, false
	}
	cp := *base
	cp.Path = p + "/-/releases.atom"
	cp.RawQuery = ""
	cp.Fragment = ""
	return probeFeed(ctx, client, userAgent, cp.String())
}

// isGiteaPage reports whether an HTML page looks like a Gitea or Forgejo
// instance from its first bytes, where the generator meta tag appears.
func isGiteaPage(body []byte) bool {
	head := body
	if len(head) > 64<<10 {
		head = head[:64<<10]
	}
	lower := strings.ToLower(string(head))
	return strings.Contains(lower, "gitea") || strings.Contains(lower, "forgejo")
}

// repoPageURL returns the base URL of a repository page (exactly two path
// segments, as /owner/repo), or "" when u is not one.
func repoPageURL(u *url.URL) string {
	if u == nil || u.Host == "" {
		return ""
	}
	p := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), ".git")
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	if len(segs) != 2 || segs[0] == "" || segs[1] == "" {
		return ""
	}
	repo := strings.ToLower(segs[1])
	for _, ext := range []string{".atom", ".rss", ".xml", ".json"} {
		if strings.HasSuffix(repo, ext) {
			return ""
		}
	}
	cp := *u
	cp.Path = "/" + segs[0] + "/" + segs[1]
	cp.RawQuery = ""
	cp.Fragment = ""
	return cp.String()
}

// probeFeed fetches rawURL and returns it as an Atom candidate when the
// response is a feed.
func probeFeed(ctx context.Context, client *http.Client, userAgent, rawURL string) (domain.FeedCandidate, bool) {
	body, header, finalURL, err := fetch(ctx, client, userAgent, rawURL)
	if err != nil {
		return domain.FeedCandidate{}, false
	}
	if !looksLikeFeed(header.Get("Content-Type"), body) {
		return domain.FeedCandidate{}, false
	}
	return domain.FeedCandidate{Type: "atom", URL: finalURL, Title: feedTitle(body)}, true
}

func parseInput(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("discover: invalid url %q", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return nil, fmt.Errorf("discover: unsupported url scheme %q", u.Scheme)
	}
	return u, nil
}

func fetch(ctx context.Context, client *http.Client, userAgent, rawURL string) ([]byte, http.Header, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, "", fmt.Errorf("discover: build request: %w", err)
	}
	if ua := strings.TrimSpace(userAgent); ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	// Prefer HTML so pages on servers that negotiate feeds by Accept, such as
	// Gitea and Forgejo repositories, are read as pages and can advertise or
	// expose their feed URLs instead of returning the page's activity feed.
	// Feed URLs still answer with feed content when asked for HTML, and
	// looksLikeFeed inspects the body as well.
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, "", fmt.Errorf("discover: GET %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, "", fmt.Errorf("discover: GET %s: HTTP %d", rawURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody+1))
	if err != nil {
		return nil, nil, "", fmt.Errorf("discover: read %s: %w", rawURL, err)
	}
	if len(body) > maxProbeBody {
		body = body[:maxProbeBody]
	}
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return body, resp.Header, finalURL, nil
}

func looksLikeFeed(contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch ct {
	case "application/atom+xml", "application/rss+xml", "application/x-atom+xml",
		"text/atom+xml", "text/rss+xml":
		return true
	}
	head := strings.TrimPrefix(string(body), "\ufeff")
	if len(head) > 1024 {
		head = head[:1024]
	}
	head = strings.ToLower(strings.TrimSpace(head))
	for strings.HasPrefix(head, "<?") {
		end := strings.Index(head, "?>")
		if end < 0 {
			break
		}
		head = strings.TrimSpace(head[end+2:])
	}
	if strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html") {
		return false
	}
	return strings.HasPrefix(head, "<feed") || strings.HasPrefix(head, "<rss") || strings.HasPrefix(head, "<rdf")
}

var (
	linkTagRe = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrRe    = regexp.MustCompile(`(?i)([a-z_:][-a-z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	titleRe   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// isFeedType reports whether a <link> type attribute names a feed format.
func isFeedType(typ string) bool {
	typ = strings.ToLower(strings.TrimSpace(typ))
	if i := strings.Index(typ, ";"); i >= 0 {
		typ = strings.TrimSpace(typ[:i])
	}
	switch typ {
	case "application/atom+xml", "application/rss+xml", "application/x-atom+xml",
		"application/xml", "text/xml", "text/atom+xml", "text/rss+xml":
		return true
	}
	return false
}

// parseAttrs decodes the attributes of one HTML tag. Attribute names are
// lowercased; quoted and unquoted values are accepted.
func parseAttrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		key := strings.ToLower(m[1])
		val := m[2]
		if val == "" {
			val = m[3]
		}
		if val == "" {
			val = m[4]
		}
		out[key] = val
	}
	return out
}

func htmlFeedLinks(base *url.URL, body []byte) []domain.FeedCandidate {
	seen := map[string]bool{}
	var out []domain.FeedCandidate
	for _, tag := range linkTagRe.FindAllString(string(body), -1) {
		attrs := parseAttrs(tag)
		alternate := slices.Contains(strings.Fields(strings.ToLower(attrs["rel"])), "alternate")
		if !alternate || !isFeedType(attrs["type"]) {
			continue
		}
		href := strings.TrimSpace(attrs["href"])
		if href == "" {
			continue
		}
		ref, err := url.Parse(href)
		if err != nil {
			continue
		}
		abs := base.ResolveReference(ref).String()
		if seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, domain.FeedCandidate{
			Type:  "atom",
			URL:   abs,
			Title: strings.TrimSpace(html.UnescapeString(attrs["title"])),
		})
		if len(out) >= 8 {
			break
		}
	}
	return out
}

var commonFeedPaths = []string{"feed", "feed.xml", "index.xml", "atom.xml", "rss.xml"}

// probeCommonPaths tries well-known feed locations next to the page path and
// at the site root. Individual probe failures are ignored so a missing path
// does not interrupt the search.
func probeCommonPaths(ctx context.Context, client *http.Client, userAgent string, base *url.URL) ([]domain.FeedCandidate, error) {
	dir := *base
	dir.RawQuery = ""
	dir.Fragment = ""
	if !strings.HasSuffix(dir.Path, "/") {
		dir.Path += "/"
	}
	roots := []*url.URL{&dir}
	if dir.Path != "/" {
		root := *base
		root.Path = "/"
		root.RawQuery = ""
		root.Fragment = ""
		roots = append(roots, &root)
	}
	for _, root := range roots {
		for _, name := range commonFeedPaths {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			probe := *root
			probe.Path += name
			body, header, finalURL, err := fetch(ctx, client, userAgent, probe.String())
			if err != nil {
				continue
			}
			if !looksLikeFeed(header.Get("Content-Type"), body) {
				continue
			}
			return []domain.FeedCandidate{{
				Type:  "atom",
				URL:   finalURL,
				Title: feedTitle(body),
			}}, nil
		}
	}
	return nil, nil
}

func feedTitle(body []byte) string {
	m := titleRe.FindSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	raw := strings.TrimSpace(string(m[1]))
	raw = strings.TrimPrefix(raw, "<![CDATA[")
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(raw, "]]>")
	raw = html.UnescapeString(raw)
	raw = strings.Join(strings.Fields(raw), " ")
	if runes := []rune(raw); len(runes) > 80 {
		raw = string(runes[:79]) + "…"
	}
	return raw
}

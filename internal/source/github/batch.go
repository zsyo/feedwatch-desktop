package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"feedwatch/internal/source"
)

// This file implements the optional GraphQL batch channel. It deliberately
// does not touch source.Source: each poll cycle prefetches the release
// metadata of every GitHub repo once into a context-carried cache. The
// metadata carries no release bodies, because asking GraphQL for them makes
// GitHub's gateway time out (502/504) or respond too slowly. The app compares
// the metadata against the watcher's seen releases: repos with nothing new are
// marked Unchanged and their sources report NotModified without a request;
// repos with new releases are left out of the cache so Source.Fetch falls
// through to REST for the full release list with bodies.

const (
	graphQLEndpoint = "https://api.github.com/graphql"
	batchSize       = 15 // aliases per POST; keeps one metadata request well inside the HTTP timeout
	graphQLFirst    = 30 // releases fetched per repository, matching the REST page
)

// BatchResult is one repository's outcome from a metadata prefetch. Nodes are
// the raw GraphQL release nodes; each subscription may apply a different scope
// and limit, so filtering stays in the source, not here. Err is set for a
// missing/inaccessible repository or a query error; the source then falls
// back to REST so one bad repo cannot poison the whole batch. Unchanged is set
// on cache entries whose releases are all already seen by the watcher, so the
// source returns NotModified instead of fetching bodies.
type BatchResult struct {
	Nodes     []ReleaseNode
	Err       error
	Unchanged bool
}

// BatchFetcher prefetches a batch of repositories in one (or a few) calls.
type BatchFetcher interface {
	Prefetch(ctx context.Context, repos []string) map[string]BatchResult
}

// GraphQLBatchFetcher talks to GitHub's GraphQL endpoint with aliased
// metadata-only repository queries. GraphQL requires a token and has no
// ETag/304, so bodies and conditional polling stay on REST.
type GraphQLBatchFetcher struct {
	token    string
	client   *http.Client
	endpoint string
	first    int
	log      *slog.Logger
}

// NewGraphQLBatchFetcher returns nil when no token is configured: the caller
// treats nil as "batch channel disabled" and every source uses REST.
func NewGraphQLBatchFetcher(token string, client *http.Client, log *slog.Logger) *GraphQLBatchFetcher {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if log == nil {
		log = slog.Default()
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &GraphQLBatchFetcher{
		token:    strings.TrimSpace(token),
		client:   client,
		endpoint: graphQLEndpoint,
		first:    graphQLFirst,
		log:      log,
	}
}

func (b *GraphQLBatchFetcher) Prefetch(ctx context.Context, repos []string) map[string]BatchResult {
	out := make(map[string]BatchResult, len(repos))
	for start := 0; start < len(repos); start += batchSize {
		end := min(start+batchSize, len(repos))
		batch := repos[start:end]
		results, err := b.prefetchBatch(ctx, batch)
		if err != nil {
			b.log.Warn("github graphql batch failed, falling back to REST",
				"repos", len(batch), "err", err)
			for _, repo := range batch {
				out[repo] = BatchResult{Err: err}
			}
			continue
		}
		maps.Copy(out, results)
		// Any alias absent from the response also falls back to REST.
		for _, repo := range batch {
			if _, ok := out[repo]; !ok {
				out[repo] = BatchResult{Err: fmt.Errorf("github graphql: no result for %s", repo)}
			}
		}
	}
	return out
}

func (b *GraphQLBatchFetcher) prefetchBatch(ctx context.Context, repos []string) (map[string]BatchResult, error) {
	query := buildQuery(repos, b.first)
	payload, err := json.Marshal(map[string]any{"query": query})
	if err != nil {
		return nil, fmt.Errorf("marshal query: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+b.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "feedwatch/1.0")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST graphql: %w", err)
	}
	defer resp.Body.Close()
	if remaining := resp.Header.Get("X-RateLimit-Remaining"); remaining != "" {
		b.log.Debug("github graphql rate limit", "remaining", remaining, "resource", "graphql")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if len(body) > maxBodyBytes {
		return nil, fmt.Errorf("body exceeds %d bytes", maxBodyBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &source.HTTPStatusError{Code: resp.StatusCode}
	}
	var parsed graphQLResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse graphql response: %w", err)
	}
	if len(parsed.Errors) > 0 {
		// Top-level errors (bad query, rate limit) fail the whole batch; the
		// caller downgrades every repo to REST.
		return nil, fmt.Errorf("graphql error: %s", parsed.Errors[0].Message)
	}

	out := make(map[string]BatchResult, len(repos))
	for i, repo := range repos {
		alias := aliasFor(i)
		entry, ok := parsed.Data[alias]
		if !ok || entry == nil {
			out[repo] = BatchResult{Err: fmt.Errorf("github graphql: repository %s not found or inaccessible", repo)}
			continue
		}
		out[repo] = BatchResult{Nodes: entry.Releases.Nodes}
	}
	return out, nil
}

func aliasFor(i int) string { return "r" + strconv.Itoa(i) }

// buildQuery emits one aliased metadata-only repository connection per repo.
// first is bounded to GitHub's 1..100 connection limit. Release bodies are
// deliberately omitted: requesting description or descriptionHTML here makes
// GitHub's GraphQL gateway time out.
func buildQuery(repos []string, first int) string {
	if first < 1 {
		first = 1
	}
	if first > 100 {
		first = 100
	}
	var b strings.Builder
	b.WriteString("query {\n")
	for i, repo := range repos {
		owner, name := Repo(repo)
		fmt.Fprintf(&b, "  %s: repository(owner: %q, name: %q) {\n", aliasFor(i), owner, name)
		fmt.Fprintf(&b, "    releases(first: %d) {\n      nodes {\n", first)
		b.WriteString("        databaseId name tagName url isPrerelease isDraft publishedAt updatedAt\n")
		b.WriteString("      }\n    }\n  }\n")
	}
	b.WriteString("}")
	return b.String()
}

// ---- per-cycle context cache ------------------------------------------------

type cacheKey struct{}

// Cache holds one cycle's prefetched results. Entries are read-only after
// Prefetch completes, but a mutex keeps the -race detector happy when several
// fetch workers read concurrently.
type Cache struct {
	mu      sync.RWMutex
	results map[string]BatchResult
}

func NewCache() *Cache { return &Cache{results: make(map[string]BatchResult)} }

func (c *Cache) Put(repo string, res BatchResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results[repo] = res
}

// Get returns the cached result, whether a entry exists, and whether it is
// usable (no error). A miss or an errored entry both mean "use REST".
func (c *Cache) Get(repo string) (BatchResult, bool, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	res, ok := c.results[repo]
	return res, ok, ok && res.Err == nil
}

// WithCache attaches a cycle's batch cache to ctx.
func WithCache(ctx context.Context, c *Cache) context.Context {
	return context.WithValue(ctx, cacheKey{}, c)
}

// CacheFrom returns the cache attached to ctx, or nil when the channel is off.
func CacheFrom(ctx context.Context) *Cache {
	c, _ := ctx.Value(cacheKey{}).(*Cache)
	return c
}

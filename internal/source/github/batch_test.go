package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"feedwatch/internal/source"
)

// graphQLBody builds a GraphQL response with one alias per repo. A nil entry
// means the repository node was null (missing or inaccessible). The aliased
// repository object sits directly under the alias, without a "repository"
// wrapper.
func graphQLBody(repos []string, releases map[string][]ReleaseNode) string {
	data := make(map[string]any)
	for i, repo := range repos {
		alias := aliasFor(i)
		if nodes, ok := releases[repo]; ok {
			data[alias] = map[string]any{
				"releases": map[string]any{"nodes": nodes},
			}
		} else {
			data[alias] = nil
		}
	}
	b, _ := json.Marshal(map[string]any{"data": data})
	return string(b)
}

func gqlNode(id int64, tag string, prerelease bool) ReleaseNode {
	return ReleaseNode{
		DatabaseID: &id, Name: tag, TagName: tag,
		URL:          "https://github.com/acme/app/releases/tag/" + tag,
		IsPrerelease: prerelease,
	}
}

func TestBuildQueryUsesAliasesAndBoundsFirst(t *testing.T) {
	q := buildQuery([]string{"acme/app", "other/repo"}, 500)
	if !strings.Contains(q, `r0: repository(owner: "acme", name: "app")`) ||
		!strings.Contains(q, `r1: repository(owner: "other", name: "repo")`) {
		t.Errorf("missing aliases:\n%s", q)
	}
	if !strings.Contains(q, "releases(first: 100)") {
		t.Errorf("first must be capped at 100:\n%s", q)
	}
	if strings.Contains(q, "first: 500") {
		t.Errorf("unbounded first:\n%s", q)
	}
	if !strings.Contains(q, "tagName") {
		t.Errorf("metadata fields missing:\n%s", q)
	}
	if strings.Contains(q, "description") {
		t.Errorf("batch query must not request release bodies:\n%s", q)
	}
}

func TestMetadataIDsFiltersScopeDraftsAndLimit(t *testing.T) {
	id10, id11, id12 := int64(10), int64(11), int64(12)
	nodes := []ReleaseNode{
		{DatabaseID: &id10, TagName: "v1.0.0"},
		{DatabaseID: &id11, TagName: "v1.1.0-rc1", IsPrerelease: true},
		{DatabaseID: &id12, TagName: "v1.2.0", IsDraft: true},
		{TagName: "v1.3.0"},
	}
	if got := MetadataIDs(nodes, ScopeAll, 0); !slices.Equal(got, []string{"github:10", "github:11", "github-gql:v1.3.0"}) {
		t.Errorf("ScopeAll ids = %v", got)
	}
	if got := MetadataIDs(nodes, ScopeStable, 0); !slices.Equal(got, []string{"github:10", "github-gql:v1.3.0"}) {
		t.Errorf("ScopeStable ids = %v", got)
	}
	if got := MetadataIDs(nodes, ScopeAll, 1); !slices.Equal(got, []string{"github:10"}) {
		t.Errorf("limit ids = %v", got)
	}
}

func TestNewGraphQLBatchFetcherRequiresToken(t *testing.T) {
	if got := NewGraphQLBatchFetcher("  ", nil, quietLogger()); got != nil {
		t.Fatal("a missing token must disable the batch channel")
	}
	got := NewGraphQLBatchFetcher("token", nil, quietLogger())
	if got == nil {
		t.Fatal("a token should enable the batch channel")
	}
}

func TestPrefetchMapsNodesAndPartialFailures(t *testing.T) {
	repos := []string{"acme/app", "acme/missing"}
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("unexpected request %s auth=%q", r.Method, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req struct{ Query string }
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(req.Query, "r0:") || !strings.Contains(req.Query, "r1:") {
			t.Errorf("query missing aliases: %s", req.Query)
		}
		_, _ = io.WriteString(w, graphQLBody(repos, map[string][]ReleaseNode{
			"acme/app": {gqlNode(10, "v1.0.0", false), gqlNode(11, "v1.1.0-rc1", true)},
		}))
	}))
	b := NewGraphQLBatchFetcher("token", srv.Client(), quietLogger())
	b.endpoint = srv.URL
	got := b.Prefetch(context.Background(), repos)
	if len(got["acme/app"].Nodes) != 2 || got["acme/app"].Err != nil {
		t.Errorf("acme/app result: %+v", got["acme/app"])
	}
	if got["acme/missing"].Err == nil {
		t.Errorf("missing repository must carry an error for REST fallback")
	}
}

func TestPrefetchBatchesLargeRepoLists(t *testing.T) {
	repos := make([]string, 35)
	for i := range repos {
		repos[i] = "acme/repo" + string(rune('a'+i/10)) + string(rune('a'+i%10))
	}
	var hits int
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	b := NewGraphQLBatchFetcher("token", srv.Client(), quietLogger())
	b.endpoint = srv.URL
	got := b.Prefetch(context.Background(), repos)
	if hits != 3 {
		t.Errorf("expected 3 POSTs for 35 repos at 15/batch, got %d", hits)
	}
	if len(got) != len(repos) {
		t.Errorf("expected a result per repo, got %d", len(got))
	}
	for _, repo := range repos {
		if res, ok := got[repo]; !ok || res.Err == nil {
			t.Errorf("missing repos must be marked for REST fallback: %s -> %+v", repo, res)
		}
	}
}

func TestPrefetchTopLevelErrorFallsBack(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"errors":[{"message":"API rate limit exceeded"}]}`)
	}))
	b := NewGraphQLBatchFetcher("token", srv.Client(), quietLogger())
	b.endpoint = srv.URL
	got := b.Prefetch(context.Background(), []string{"acme/app"})
	if got["acme/app"].Err == nil || !strings.Contains(got["acme/app"].Err.Error(), "rate limit") {
		t.Errorf("top-level error must fall back: %+v", got["acme/app"])
	}
}

func TestSourceReportsNotModifiedForUnchangedMetadata(t *testing.T) {
	var hits int
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, releasesBody)
	}))
	s := testSource(t, srv, map[string]string{"release_scope": "stable"})
	cache := NewCache()
	cache.Put(s.RepoKey(), BatchResult{Unchanged: true})
	ctx := WithCache(context.Background(), cache)
	res, err := s.Fetch(ctx, source.Cursor{ETag: `"rest-etag"`})
	if err != nil {
		t.Fatal(err)
	}
	if hits != 0 {
		t.Errorf("unchanged metadata must not hit REST, got %d requests", hits)
	}
	if !res.NotModified || len(res.Releases) != 0 {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestSourceFetchesRESTWhenMetadataHasNewReleases(t *testing.T) {
	var hits int
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, releasesBody)
	}))
	s := testSource(t, srv, nil)
	cache := NewCache()
	cache.Put(s.RepoKey(), BatchResult{Nodes: []ReleaseNode{gqlNode(20, "v9.0.0", false)}})
	ctx := WithCache(context.Background(), cache)
	res, err := s.Fetch(ctx, source.Cursor{ETag: `"rest-etag"`})
	if err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("new releases must be fetched over REST, got %d requests", hits)
	}
	if len(res.Releases) == 0 || res.NotModified {
		t.Errorf("unexpected REST result: %+v", res)
	}
}

func TestSourceFallsBackToRESTOnCacheError(t *testing.T) {
	var hits int
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, releasesBody)
	}))
	s := testSource(t, srv, nil)
	cache := NewCache()
	cache.Put(s.RepoKey(), BatchResult{Err: errors.New("graphql failed")})
	ctx := WithCache(context.Background(), cache)
	if _, err := s.Fetch(ctx, source.Cursor{}); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("expected REST fallback, got %d requests", hits)
	}
}

func TestCacheConcurrentReadSafe(t *testing.T) {
	c := NewCache()
	c.Put("acme/app", BatchResult{Nodes: []ReleaseNode{gqlNode(1, "v1", false)}})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 100 {
				res, _, ok := c.Get("acme/app")
				if !ok || len(res.Nodes) != 1 {
					t.Errorf("unexpected cache result: %+v", res)
					return
				}
			}
		})
	}
	wg.Wait()
}

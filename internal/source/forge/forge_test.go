package forge

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"feedwatch/internal/source"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testSource(t *testing.T, typ, rawURL string, srv *httptest.Server, opts map[string]string) *Source {
	t.Helper()
	merged := map[string]string{
		"retry_max":        "2",
		"retry_base_delay": "1ms",
	}
	maps.Copy(merged, opts)
	s, err := newSource(source.SourceSpec{
		Name:    "acme/app",
		Type:    typ,
		URL:     rawURL,
		Options: merged,
		Client:  srv.Client(),
	}, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPlatformDefaults(t *testing.T) {
	cases := []struct {
		typ        string
		apiBase    string
		endpoint   string
		query      string
		releaseURL string
	}{
		{
			GiteeType,
			"https://gitee.com/api/v5",
			"https://gitee.com/api/v5/repos/acme/app/releases",
			"direction=desc&page=1&per_page=30",
			"https://gitee.com/acme/app/releases/tag/v1.2.3",
		},
		{
			GitCodeType,
			"https://api.gitcode.com/api/v5",
			"https://api.gitcode.com/api/v5/repos/acme/app/releases",
			"page=1&per_page=30",
			"https://gitcode.com/acme/app/releases/tag/v1.2.3",
		},
		{
			CNBType,
			"https://cnb.cool",
			"https://cnb.cool/acme/app/-/releases",
			"page=1&page_size=30",
			"https://cnb.cool/acme/app/-/-/releases/v1.2.3",
		},
	}
	for _, tc := range cases {
		p, ok := platformFor(tc.typ)
		if !ok {
			t.Fatalf("platformFor(%q) not found", tc.typ)
		}
		if p.apiBase != tc.apiBase || p.apiEndpoint(p.apiBase, "acme", "app") != tc.endpoint {
			t.Errorf("%s endpoint = %q (base %q), want %q", tc.typ, p.apiEndpoint(p.apiBase, "acme", "app"), p.apiBase, tc.endpoint)
		}
		if got := p.pageQuery().Encode(); got != tc.query {
			t.Errorf("%s query = %q, want %q", tc.typ, got, tc.query)
		}
		if got := p.releasePageURL("acme", "app", "v1.2.3"); got != tc.releaseURL {
			t.Errorf("%s release URL = %q, want %q", tc.typ, got, tc.releaseURL)
		}
	}
}

func TestNormalizeRepo(t *testing.T) {
	cases := []struct {
		typ       string
		in        string
		wantOwner string
		wantRepo  string
		wantOK    bool
	}{
		{GiteeType, "Acme/App", "Acme", "App", true},
		{GiteeType, "https://gitee.com/Acme/App", "Acme", "App", true},
		{GiteeType, "https://gitee.com/Acme/App.git", "Acme", "App", true},
		{GiteeType, "gitee.com/Acme/App/releases/tag/v3.9.4", "Acme", "App", true},
		{GitCodeType, "https://gitcode.com/acme/app/releases/tag/v1.1.9", "acme", "app", true},
		{CNBType, "https://cnb.cool/dbxio.com/dbx/-/releases", "dbxio.com", "dbx", true},
		{CNBType, "cnb.cool/dbxio.com/dbx", "dbxio.com", "dbx", true},
		{CNBType, "dbxio.com/dbx", "dbxio.com", "dbx", true},
		{GiteeType, "https://github.com/acme/app", "", "", false},
		{GiteeType, "https://gitcode.com/acme/app", "", "", false},
		{GiteeType, "https://gitee.com/owner", "", "", false},
		{GiteeType, "", "", "", false},
		{GiteeType, "owner", "", "", false},
		{GiteeType, "a/b/c", "", "", false},
	}
	for _, tc := range cases {
		p, _ := platformFor(tc.typ)
		owner, repo, err := p.normalizeRepo(tc.in)
		if (err == nil) != tc.wantOK {
			t.Errorf("%s normalizeRepo(%q) err = %v, wantOK %v", tc.typ, tc.in, err, tc.wantOK)
			continue
		}
		if tc.wantOK && (owner != tc.wantOwner || repo != tc.wantRepo) {
			t.Errorf("%s normalizeRepo(%q) = %q/%q, want %q/%q", tc.typ, tc.in, owner, repo, tc.wantOwner, tc.wantRepo)
		}
	}
}

const giteeBody = `[
  {"id":1471271,"tag_name":"v3.9.4","target_commitish":"abc","prerelease":false,
   "name":"notepad--v3.9.4","body":"## 更新\n\n- 修复问题","created_at":"2026-12-18T10:14:01+08:00","assets":[]},
  {"id":1471270,"tag_name":"v3.9.4-rc.1","target_commitish":"def","prerelease":true,
   "name":"Release Candidate","body":"rc notes","created_at":"2026-12-10T10:00:00+08:00","assets":[]}
]`

func TestGiteeFetch(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "gitee.com" {
			t.Errorf("host = %q", r.Host)
		}
		if r.URL.Path != "/api/v5/repos/Acme/App/releases" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("direction") != "desc" || q.Get("per_page") != "30" || q.Get("page") != "1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("access_token") != "tok" {
			t.Errorf("access_token = %q", q.Get("access_token"))
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Authorization header %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("ETag", `"gitee-1"`)
		_, _ = io.WriteString(w, giteeBody)
	}))
	s := testSource(t, GiteeType, "Acme/App", srv, map[string]string{
		"release_scope": "stable", "token": "tok",
	})
	res, err := s.Fetch(context.Background(), source.Cursor{})
	if err != nil {
		t.Fatal(err)
	}
	if res.ETag != `"gitee-1"` {
		t.Errorf("ETag = %q", res.ETag)
	}
	if len(res.Releases) != 1 {
		t.Fatalf("got %d releases, want 1: %+v", len(res.Releases), res.Releases)
	}
	r := res.Releases[0]
	if r.ID != "gitee:1471271" || r.Title != "notepad--v3.9.4" || r.Version != "v3.9.4" || r.CoreVersion != "3.9.4" {
		t.Errorf("release = %+v", r)
	}
	if r.URL != "https://gitee.com/Acme/App/releases/tag/v3.9.4" {
		t.Errorf("URL = %q", r.URL)
	}
	wantTime := time.Date(2026, 12, 18, 10, 14, 1, 0, time.FixedZone("CST", 8*3600))
	if !r.PublishedAt.Equal(wantTime) {
		t.Errorf("PublishedAt = %v, want %v", r.PublishedAt, wantTime)
	}
	if !r.IsStable || r.Summary == "" || r.Message == "" {
		t.Errorf("stability or body missing: %+v", r)
	}
}

func TestScopeFiltering(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, giteeBody)
	}))
	cases := []struct {
		scope   string
		wantIDs []string
	}{
		{"stable", []string{"gitee:1471271"}},
		{"prerelease", []string{"gitee:1471270"}},
		{"all", []string{"gitee:1471271", "gitee:1471270"}},
	}
	for _, tc := range cases {
		t.Run(tc.scope, func(t *testing.T) {
			s := testSource(t, GiteeType, "Acme/App", srv, map[string]string{"release_scope": tc.scope})
			res, err := s.Fetch(context.Background(), source.Cursor{})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Releases) != len(tc.wantIDs) {
				t.Fatalf("got %d releases, want %v", len(res.Releases), tc.wantIDs)
			}
			for i, id := range tc.wantIDs {
				if res.Releases[i].ID != id {
					t.Errorf("release[%d].ID = %q, want %q", i, res.Releases[i].ID, id)
				}
				if res.Releases[i].IsStable != (id == "gitee:1471271") {
					t.Errorf("release %s IsStable = %v", id, res.Releases[i].IsStable)
				}
			}
		})
	}
}

func TestGitCodeFetchUsesTagIDAndSorts(t *testing.T) {
	const body = `[
  {"tag_name":"v1.1.9","name":"1.1.9","body":"旧版说明","prerelease":false,
   "created_at":"2026-06-06T00:14:39+08:00","release_status":"none"},
  {"tag_name":"v1.3.1","name":"更新社区","body":"## 新功能\n\n- 社区","prerelease":false,
   "created_at":"2026-08-01T12:00:00+08:00","release_status":"none"}
]`
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "api.gitcode.com" {
			t.Errorf("host = %q", r.Host)
		}
		if r.URL.Path != "/api/v5/repos/acme/app/releases" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("per_page") != "30" || r.URL.Query().Get("page") != "1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, body)
	}))
	s := testSource(t, GitCodeType, "https://gitcode.com/acme/app", srv, nil)
	res, err := s.Fetch(context.Background(), source.Cursor{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Releases) != 2 {
		t.Fatalf("got %d releases", len(res.Releases))
	}
	if res.Releases[0].ID != "gitcode:v1.3.1" || res.Releases[1].ID != "gitcode:v1.1.9" {
		t.Errorf("order = [%s %s]", res.Releases[0].ID, res.Releases[1].ID)
	}
	r := res.Releases[0]
	if r.Title != "更新社区" || r.Version != "v1.3.1" || r.CoreVersion != "1.3.1" {
		t.Errorf("release = %+v", r)
	}
	if r.URL != "https://gitcode.com/acme/app/releases/tag/v1.3.1" {
		t.Errorf("URL = %q", r.URL)
	}
	if r.IsStable != true || r.PublishedAt.IsZero() {
		t.Errorf("release = %+v", r)
	}
}

func TestCNBFetchAndConditional(t *testing.T) {
	const body = `[
  {"id":"2138934584773574656","tag_name":"v0.6.87-beta.20270101.2","prerelease":true,"draft":false,
   "name":"DBX 0.6.87 Beta 20270101.2","body":"beta notes",
   "created_at":"2027-01-01T10:00:00+08:00","published_at":"2027-01-01T11:00:00+08:00","updated_at":"2027-01-01T12:00:00+08:00"},
  {"id":"2136344266840588288","tag_name":"v0.6.85","prerelease":false,"draft":false,
   "name":"DBX v0.6.85","body":"stable notes",
   "created_at":"2026-12-20T00:00:00+08:00","published_at":null,"updated_at":"2026-12-20T01:00:00+08:00"},
  {"id":"999","tag_name":"v0.6.86","prerelease":false,"draft":true,
   "name":"draft","body":"","created_at":"2026-12-25T00:00:00+08:00"}
]`
	var calls atomic.Int32
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "cnb.cool" {
			t.Errorf("host = %q", r.Host)
		}
		if r.URL.Path != "/dbxio.com/dbx/-/releases" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("page_size") != "30" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if calls.Add(1) > 1 {
			if r.Header.Get("If-None-Match") != `"cnb-1"` {
				t.Errorf("If-None-Match = %q", r.Header.Get("If-None-Match"))
			}
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"cnb-1"`)
		_, _ = io.WriteString(w, body)
	}))
	s := testSource(t, CNBType, "https://cnb.cool/dbxio.com/dbx", srv, map[string]string{"release_scope": "all"})
	res, err := s.Fetch(context.Background(), source.Cursor{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Releases) != 2 {
		t.Fatalf("got %d releases, want 2: %+v", len(res.Releases), res.Releases)
	}
	if res.Releases[0].ID != "cnb.cool:2138934584773574656" || res.Releases[1].ID != "cnb.cool:2136344266840588288" {
		t.Errorf("ids = [%s %s]", res.Releases[0].ID, res.Releases[1].ID)
	}
	stable := res.Releases[1]
	if stable.URL != "https://cnb.cool/dbxio.com/dbx/-/-/releases/v0.6.85" || !stable.IsStable {
		t.Errorf("stable release = %+v", stable)
	}
	wantCreated := time.Date(2026, 12, 20, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	if !stable.PublishedAt.Equal(wantCreated) {
		t.Errorf("PublishedAt falls back to created_at: got %v, want %v", stable.PublishedAt, wantCreated)
	}
	if res.Releases[0].IsStable {
		t.Errorf("beta release should not be stable")
	}

	next, err := s.Fetch(context.Background(), source.Cursor{ETag: res.ETag})
	if err != nil {
		t.Fatal(err)
	}
	if !next.NotModified {
		t.Errorf("second fetch should be NotModified: %+v", next)
	}
}

func TestFetchErrors(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	s := testSource(t, GitCodeType, "https://gitcode.com/acme/app", srv, nil)
	_, err := s.Fetch(context.Background(), source.Cursor{})
	if err == nil || source.PermanentError(err) != http.StatusNotFound {
		t.Fatalf("err = %v, permanent = %d", err, source.PermanentError(err))
	}

	if _, err := newSource(source.SourceSpec{
		Type: GiteeType,
		URL:  "https://gitlab.com/acme/app",
	}, quietLogger()); err == nil || !strings.Contains(err.Error(), "gitee.com") {
		t.Fatalf("wrong-host URL should be rejected, got %v", err)
	}
}

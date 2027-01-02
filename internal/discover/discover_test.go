package discover

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGithubCandidate(t *testing.T) {
	tests := []struct {
		raw     string
		wantURL string
		wantTyp string
		wantOK  bool
	}{
		{"golang/go", "golang/go", "github", true},
		{"golang/go.git", "golang/go", "github", true},
		{"https://github.com/golang/go", "golang/go", "github", true},
		{"http://github.com/Golang/Go/", "Golang/Go", "github", true},
		{"github.com/golang/go/releases", "golang/go", "github", true},
		{"https://github.com/golang/go/releases.atom", "https://github.com/golang/go/releases.atom", "atom", true},
		{"example.com/feed", "", "", false},
		{"not a url", "", "", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		got, ok := githubCandidate(tt.raw)
		if ok != tt.wantOK || got.URL != tt.wantURL || got.Type != tt.wantTyp {
			t.Errorf("githubCandidate(%q) = %+v, %v; want %q %q %v",
				tt.raw, got, ok, tt.wantURL, tt.wantTyp, tt.wantOK)
		}
	}
}

func TestDiscoverHTMLLinks(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head>
<link rel="alternate" type="application/atom+xml" title="Releases" href="/releases.atom">
<link rel="alternate" type="application/rss+xml" href="` + server.URL + `/rss.xml">
<link rel="stylesheet" href="/style.css">
</head><body>home</body></html>`))
	}))
	defer server.Close()

	candidates, err := Discover(context.Background(), server.Client(), "test", server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("got %d candidates, want 2: %+v", len(candidates), candidates)
	}
	if candidates[0].URL != server.URL+"/releases.atom" || candidates[0].Title != "Releases" || candidates[0].Type != "atom" {
		t.Errorf("first candidate = %+v", candidates[0])
	}
	if candidates[1].URL != server.URL+"/rss.xml" {
		t.Errorf("second candidate = %+v", candidates[1])
	}
}

func TestDiscoverDirectFeed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><feed><title>Demo Feed</title></feed>`))
	}))
	defer server.Close()

	candidates, err := Discover(context.Background(), server.Client(), "test", server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 1 || candidates[0].URL != server.URL || candidates[0].Title != "Demo Feed" {
		t.Fatalf("candidates = %+v", candidates)
	}
}

func TestDiscoverGiteaReleases(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owner/repo":
			// Forgejo and Gitea negotiate the repository activity feed
			// (commits) when the request accepts feed media types.
			accept := r.Header.Get("Accept")
			if strings.Contains(accept, "application/atom+xml") || strings.Contains(accept, "application/rss+xml") {
				w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
				_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Recent activity</title></channel></rss>`))
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><meta name="generator" content="Forgejo 9.0">
<link rel="alternate" type="application/atom+xml" href="/owner/repo.atom"><title>repo</title></head><body></body></html>`))
		case "/owner/repo/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
			_, _ = w.Write([]byte(`<?xml version="1.0"?><feed><title>Releases for owner/repo</title></feed>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	candidates, err := Discover(context.Background(), server.Client(), "test", server.URL+"/owner/repo")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("got %d candidates, want 1: %+v", len(candidates), candidates)
	}
	if candidates[0].URL != server.URL+"/owner/repo/releases.atom" || candidates[0].Type != "atom" || candidates[0].Title != "Releases for owner/repo" {
		t.Errorf("candidate = %+v", candidates[0])
	}
}

func TestDiscoverGiteaWithoutReleasesFallsBackToAtomLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owner/repo":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><meta name="generator" content="Gitea 1.22">
<link rel="alternate" type="application/atom+xml" href="/owner/repo.atom"><title>repo</title></head><body></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	candidates, err := Discover(context.Background(), server.Client(), "test", server.URL+"/owner/repo")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 1 || candidates[0].URL != server.URL+"/owner/repo.atom" || candidates[0].Type != "atom" {
		t.Fatalf("candidates = %+v", candidates)
	}
}

func TestForgeCandidate(t *testing.T) {
	tests := []struct {
		raw     string
		wantURL string
		wantTyp string
		wantOK  bool
	}{
		{"https://gitee.com/cxasm/notepad--", "cxasm/notepad--", "gitee", true},
		{"gitee.com/cxasm/notepad--", "cxasm/notepad--", "gitee", true},
		{"https://gitee.com/cxasm/notepad--/releases/tag/v3.9.4", "cxasm/notepad--", "gitee", true},
		{"https://gitcode.com/luolangaga/tubatool", "luolangaga/tubatool", "gitcode", true},
		{"https://gitcode.com/luolangaga/tubatool/releases/tag/v1.1.9", "luolangaga/tubatool", "gitcode", true},
		{"https://cnb.cool/dbxio.com/dbx", "dbxio.com/dbx", "cnb.cool", true},
		{"https://cnb.cool/dbxio.com/dbx/-/releases", "dbxio.com/dbx", "cnb.cool", true},
		{"https://gitee.com/onlyowner", "", "", false},
		{"https://github.com/golang/go", "", "", false},
		{"https://example.com/owner/repo", "", "", false},
		{"owner/repo", "", "", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		got, ok := forgeCandidate(tt.raw)
		if ok != tt.wantOK || got.URL != tt.wantURL || got.Type != tt.wantTyp {
			t.Errorf("forgeCandidate(%q) = %+v, %v; want %q %q %v",
				tt.raw, got, ok, tt.wantURL, tt.wantTyp, tt.wantOK)
		}
	}
}

func TestDiscoverGitLabReleases(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/group/sub/proj", "/group/sub/proj/-/tree/main":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!DOCTYPE html><html><head><title>proj</title></head><body>GitLab project</body></html>`)
		case "/group/sub/proj/-/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><feed><title>proj releases</title></feed>`)
		default:
			http.NotFound(w, r)
		}
	}))
	for _, raw := range []string{
		"https://gitlab.com/group/sub/proj",
		"https://gitlab.com/group/sub/proj/-/tree/main",
	} {
		candidates, err := Discover(context.Background(), srv.Client(), "test", raw)
		if err != nil {
			t.Fatalf("Discover(%q): %v", raw, err)
		}
		if len(candidates) != 1 {
			t.Fatalf("Discover(%q) = %+v, want 1 candidate", raw, candidates)
		}
		c := candidates[0]
		if c.Type != "atom" || c.URL != "https://gitlab.com/group/sub/proj/-/releases.atom" || c.Title != "proj releases" {
			t.Errorf("Discover(%q) candidate = %+v", raw, c)
		}
	}
}

func TestDiscoverGitLabCustomHostByContent(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/team/proj":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!DOCTYPE html><html><head><meta content="GitLab" property="og:site_name"><title>proj</title></head><body></body></html>`)
		case "/team/proj/-/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><feed><title>team proj releases</title></feed>`)
		default:
			http.NotFound(w, r)
		}
	}))
	candidates, err := Discover(context.Background(), srv.Client(), "test", "https://code.example.com/team/proj")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 1 || candidates[0].Type != "atom" || candidates[0].URL != "https://code.example.com/team/proj/-/releases.atom" {
		t.Fatalf("candidates = %+v", candidates)
	}
}

func TestDiscoverCommonPaths(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write([]byte(`<rss><channel><title>Blog</title></channel></rss>`))
		default:
			if r.URL.Path == "/blog/page" {
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<html><head></head><body>page</body></html>`))
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	candidates, err := Discover(context.Background(), server.Client(), "test", server.URL+"/blog/page")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(candidates) != 1 || candidates[0].URL != server.URL+"/feed.xml" || candidates[0].Title != "Blog" {
		t.Fatalf("candidates = %+v", candidates)
	}
}

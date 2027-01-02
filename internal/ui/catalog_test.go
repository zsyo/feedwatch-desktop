package ui

import (
	"slices"
	"testing"

	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
)

func TestCatalogSourceTypesDeduplicatesInOrder(t *testing.T) {
	p := catalog.Preset{Sources: []catalog.Source{
		{Type: "github", URL: "a/b"},
		{Type: "atom", URL: "https://github.com/a/b/releases.atom"},
		{Type: "github", URL: "c/d"},
	}}
	got := catalogSourceTypes(p)
	want := []string{"github", "atom"}
	if !slices.Equal(got, want) {
		t.Errorf("catalogSourceTypes() = %v, want %v", got, want)
	}
}

func TestCatalogSourceURL(t *testing.T) {
	p := catalog.Preset{Sources: []catalog.Source{
		{Type: "github", URL: "acme/app"},
		{Type: "atom", URL: "https://github.com/acme/app/releases.atom"},
	}}
	if got := catalogSourceURL(p, "atom"); got != "https://github.com/acme/app/releases.atom" {
		t.Errorf("catalogSourceURL(atom) = %q", got)
	}
	if got := catalogSourceURL(p, "gitee"); got != "" {
		t.Errorf("catalogSourceURL(gitee) = %q, want empty", got)
	}
}

func TestFindCatalogSubscription(t *testing.T) {
	p := catalog.Preset{Key: "app", Sources: []catalog.Source{
		{Type: "github", URL: "Acme/App"},
		{Type: "atom", URL: "https://github.com/acme/app/releases.atom"},
	}}
	repos := []config.RepoConfig{
		{Name: "other", Type: "atom", URL: "https://example.com/feed.atom"},
		{Name: "app", Type: "github", URL: "acme/app"},
	}
	got, ok := findCatalogSubscription(repos, p)
	if !ok || got.Name != "app" {
		t.Errorf("findCatalogSubscription() = %+v, %v; want app, true", got, ok)
	}
	if _, ok := findCatalogSubscription(repos[:1], p); ok {
		t.Error("findCatalogSubscription() matched unrelated repo")
	}
}

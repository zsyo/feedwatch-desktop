package notifier

import (
	"context"
	"testing"
	"time"

	"feedwatch/internal/domain"
)

func TestDesktopBaselineIsSilent(t *testing.T) {
	shown := false
	plays := 0
	d := NewDesktop(func(Message) { shown = true }, nil)
	d.SetPlay(func() { plays++ })
	note := domain.Notification{
		Kind:  domain.KindBaseline,
		Items: []domain.ReleaseItem{{Feed: "golang/go", Version: "go1.27.3"}},
	}
	if err := d.Send(context.Background(), note); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if shown {
		t.Fatal("baseline must not show a bubble")
	}
	if plays != 0 {
		t.Fatalf("baseline plays = %d, want 0", plays)
	}
}

func TestDesktopNewReleasesShows(t *testing.T) {
	var got Message
	plays := 0
	d := NewDesktop(func(m Message) { got = m }, nil)
	d.SetPlay(func() { plays++ })
	note := domain.Notification{
		Kind: domain.KindNewReleases,
		Items: []domain.ReleaseItem{
			{Feed: "golang/go", Version: "go1.27.3", URL: "https://example.com/1", PublishedAt: time.Now()},
			{Feed: "cli/cli", Version: "v2.70.0", URL: "https://example.com/2"},
		},
	}
	if err := d.Send(context.Background(), note); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got.Title != "发现 2 个新版本" {
		t.Fatalf("title = %q", got.Title)
	}
	if got.Body != "golang/go  go1.27.3\ncli/cli  v2.70.0" {
		t.Fatalf("body = %q", got.Body)
	}
	if len(got.Items) != 2 {
		t.Fatalf("items = %d", len(got.Items))
	}
	if plays != 1 {
		t.Fatalf("plays = %d, want 1", plays)
	}
}

func TestRenderPerFeedScope(t *testing.T) {
	m := Render(domain.Notification{
		Kind:  domain.KindNewReleases,
		Scope: "golang/go",
		Items: []domain.ReleaseItem{{Feed: "golang/go", Version: "go1.27.3"}},
	})
	if m.Title != "golang/go 有新版本" {
		t.Fatalf("title = %q", m.Title)
	}
}

func TestDesktopSoundOncePerRound(t *testing.T) {
	plays := 0
	d := NewDesktop(func(Message) {}, nil)
	d.SetPlay(func() { plays++ })

	generatedAt := time.Now().UTC()
	for _, scope := range []string{"golang/go", "cli/cli"} {
		note := domain.Notification{
			Kind:        domain.KindNewReleases,
			GeneratedAt: generatedAt,
			Scope:       scope,
			Items:       []domain.ReleaseItem{{Feed: scope, Version: "v1.0.0"}},
		}
		if err := d.Send(context.Background(), note); err != nil {
			t.Fatalf("Send: %v", err)
		}
	}
	if plays != 1 {
		t.Fatalf("same-round plays = %d, want 1", plays)
	}

	next := domain.Notification{
		Kind:        domain.KindNewReleases,
		GeneratedAt: generatedAt.Add(time.Second),
		Items:       []domain.ReleaseItem{{Feed: "golang/go", Version: "v1.1.0"}},
	}
	if err := d.Send(context.Background(), next); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if plays != 2 {
		t.Fatalf("next-round plays = %d, want 2", plays)
	}
}

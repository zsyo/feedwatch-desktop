package notifier

import (
	"context"
	"testing"
	"time"

	"feedwatch/internal/domain"
)

func TestDesktopBaselineIsSilent(t *testing.T) {
	shown := false
	d := NewDesktop(func(Message) { shown = true }, nil)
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
}

func TestDesktopNewReleasesShows(t *testing.T) {
	var got Message
	d := NewDesktop(func(m Message) { got = m }, nil)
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

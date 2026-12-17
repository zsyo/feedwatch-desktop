package app

import (
	"testing"

	"feedwatch/internal/domain"
)

func TestClassifyUpdate(t *testing.T) {
	const releaseURL = "https://github.com/zsyo/feedwatch-desktop/releases/tag/v0.2.0"

	tests := []struct {
		name    string
		tag     string
		current string
		want    domain.UpdateStatus
	}{
		{name: "older current without v prefix", tag: "v0.2.0", current: "0.1.1", want: domain.UpdateAvailable},
		{name: "equal versions", tag: "v0.2.0", current: "v0.2.0", want: domain.UpdateCurrent},
		{name: "newer current", tag: "v0.2.0", current: "0.3.0", want: domain.UpdateCurrent},
		{name: "prerelease current", tag: "v0.2.0", current: "v0.2.0-beta.1", want: domain.UpdateAvailable},
		{name: "unparsable current", tag: "v0.2.0", current: "dev", want: domain.UpdateAvailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := classifyUpdate(tt.tag, releaseURL, tt.current)
			if info.Status != tt.want {
				t.Fatalf("status = %q, want %q", info.Status, tt.want)
			}
			if info.Version != tt.tag {
				t.Fatalf("version = %q, want %q", info.Version, tt.tag)
			}
			wantURL := releaseURL
			if tt.want == domain.UpdateCurrent {
				wantURL = ""
			}
			if info.URL != wantURL {
				t.Fatalf("url = %q, want %q", info.URL, wantURL)
			}
		})
	}
}

func TestCanonicalVersion(t *testing.T) {
	for _, raw := range []string{"0.1.1", "v0.1.1", " V0.1.1 "} {
		if got := canonicalVersion(raw); got != "v0.1.1" {
			t.Fatalf("canonicalVersion(%q) = %q, want v0.1.1", raw, got)
		}
	}
	if got := canonicalVersion("dev"); got != "" {
		t.Fatalf("canonicalVersion(dev) = %q, want empty", got)
	}
}

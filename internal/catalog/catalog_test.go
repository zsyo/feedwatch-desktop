package catalog

import (
	"strings"
	"testing"

	"feedwatch/internal/config"
)

func TestLoadEmbeddedPresets(t *testing.T) {
	categories, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(categories) == 0 {
		t.Fatal("no categories loaded")
	}
	seenKeys := map[string]bool{}
	total := 0
	withMultiple := 0
	for _, cat := range categories {
		if cat.Name == "" || len(cat.Presets) == 0 {
			t.Errorf("category %q is empty or unnamed", cat.Name)
		}
		for _, p := range cat.Presets {
			total++
			if seenKeys[p.Key] {
				t.Errorf("duplicate preset key %q", p.Key)
			}
			seenKeys[p.Key] = true
			if p.Name == "" {
				t.Errorf("preset %q missing name", p.Key)
			}
			if len(p.Sources) == 0 {
				t.Errorf("preset %q has no sources", p.Key)
				continue
			}
			if len(p.Sources) > 1 {
				withMultiple++
			}
			for _, s := range p.Sources {
				if s.Type != "atom" && !config.IsReleasesSource(s.Type) {
					t.Errorf("preset %q has unsupported source type %q", p.Key, s.Type)
				}
				if strings.TrimSpace(s.URL) == "" {
					t.Errorf("preset %q has empty %s source url", p.Key, s.Type)
				}
				if s.Type == "github" && strings.Contains(s.URL, "://") {
					t.Errorf("preset %q github source should be owner/repo, got %q", p.Key, s.URL)
				}
			}
		}
	}
	if total == 0 {
		t.Fatal("no presets loaded")
	}
	if withMultiple == 0 {
		t.Fatal("no preset offers more than one subscription source")
	}
}

func TestNormalizeSources(t *testing.T) {
	multi, err := normalizeSources([]Source{
		{Type: "github", URL: "owner/repo"},
		{Type: "", URL: "https://example.com/feed.atom"},
		{Type: "github", URL: "owner/repo"},
	})
	if err != nil {
		t.Fatalf("normalizeSources: %v", err)
	}
	if len(multi) != 2 || multi[0].Type != "github" || multi[1].Type != "atom" {
		t.Fatalf("multi = %+v", multi)
	}

	if _, err := normalizeSources([]Source{{Type: "json", URL: "owner/repo"}}); err == nil {
		t.Fatal("unknown source type should be rejected")
	}
	if _, err := normalizeSources(nil); err == nil {
		t.Fatal("missing sources should be rejected")
	}
}

// Package catalog exposes the read-only preset subscriptions embedded in the
// binary. The JSON files under presets/ are the single source of truth: to
// update the catalog, replace those files and rebuild. There is no remote
// sync, management UI or per-user state here.
package catalog

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"feedwatch/internal/config"
)

//go:embed presets/*.json
var files embed.FS

// Source is one subscription option of a preset. Type is a source type such
// as "github", "atom", "gitcode", "gitee" or "cnb.cool"; URL is the address
// that source type expects (owner/repo for repository sources, a feed URL for
// atom).
type Source struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// Preset is one subscribable entry in the catalog. Sources lists the
// alternative subscription options users can choose from.
type Preset struct {
	Key         string `json:"preset_key"`
	Name        string `json:"name"`
	Sources     []Source
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	Category    string
}

// Category groups presets shown under one heading in the UI.
type Category struct {
	Name    string
	Presets []Preset
}

type manifest struct {
	Format string `json:"format"`
	Files  []struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	} `json:"files"`
}

type categoryFile struct {
	Category string `json:"category"`
	Presets  []struct {
		Key         string   `json:"preset_key"`
		Name        string   `json:"name"`
		Sources     []Source `json:"sources"`
		Description string   `json:"description"`
		Homepage    string   `json:"homepage"`
		Enabled     bool     `json:"enabled"`
	} `json:"presets"`
}

// Load reads the embedded manifest and category files, returning categories
// in manifest order and enabled presets in file order. Disabled entries are
// omitted. It returns an error if any embedded file is missing or malformed.
func Load() ([]Category, error) {
	raw, err := files.ReadFile("presets/manifest.json")
	if err != nil {
		return nil, fmt.Errorf("catalog: read manifest: %w", err)
	}
	var mf manifest
	if err := json.Unmarshal(raw, &mf); err != nil {
		return nil, fmt.Errorf("catalog: parse manifest: %w", err)
	}

	out := make([]Category, 0, len(mf.Files))
	for _, entry := range mf.Files {
		raw, err := files.ReadFile("presets/" + entry.Name)
		if err != nil {
			return nil, fmt.Errorf("catalog: read %s: %w", entry.Name, err)
		}
		var cf categoryFile
		if err := json.Unmarshal(raw, &cf); err != nil {
			return nil, fmt.Errorf("catalog: parse %s: %w", entry.Name, err)
		}
		name := cf.Category
		if name == "" {
			name = entry.Category
		}
		cat := Category{Name: name, Presets: make([]Preset, 0, len(cf.Presets))}
		for _, p := range cf.Presets {
			if !p.Enabled {
				continue
			}
			if strings.TrimSpace(p.Key) == "" {
				return nil, fmt.Errorf("catalog: %s: preset_key is required", entry.Name)
			}
			sources, err := normalizeSources(p.Sources)
			if err != nil {
				return nil, fmt.Errorf("catalog: %s: preset %q: %w", entry.Name, p.Key, err)
			}
			cat.Presets = append(cat.Presets, Preset{
				Key:         p.Key,
				Name:        p.Name,
				Sources:     sources,
				Description: p.Description,
				Homepage:    p.Homepage,
				Category:    name,
			})
		}
		sort.SliceStable(cat.Presets, func(i, j int) bool {
			return cat.Presets[i].Name < cat.Presets[j].Name
		})
		out = append(out, cat)
	}
	return out, nil
}

// normalizeSources validates and deduplicates a preset's subscription
// options. An omitted source type defaults to Atom.
func normalizeSources(raw []Source) ([]Source, error) {
	out := make([]Source, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, s := range raw {
		typ := strings.ToLower(strings.TrimSpace(s.Type))
		u := strings.TrimSpace(s.URL)
		if typ == "" {
			typ = "atom"
		}
		if !knownSourceType(typ) {
			return nil, fmt.Errorf("unsupported source type %q", s.Type)
		}
		if u == "" {
			return nil, fmt.Errorf("source url is required for %s", typ)
		}
		key := typ + "\x00" + u
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Source{Type: typ, URL: u})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one source is required")
	}
	return out, nil
}

func knownSourceType(typ string) bool {
	return typ == "atom" || config.IsReleasesSource(typ)
}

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
)

//go:embed presets/*.json
var files embed.FS

// Preset is one subscribable entry in the catalog.
type Preset struct {
	Key         string `json:"preset_key"`
	Name        string `json:"name"`
	URL         string `json:"url"`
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
		Key         string `json:"preset_key"`
		Name        string `json:"name"`
		URL         string `json:"url"`
		Description string `json:"description"`
		Homepage    string `json:"homepage"`
		Enabled     bool   `json:"enabled"`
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
			cat.Presets = append(cat.Presets, Preset{
				Key:         p.Key,
				Name:        p.Name,
				URL:         p.URL,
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

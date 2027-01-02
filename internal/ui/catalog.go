package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
	"feedwatch/resources/locales"
)

// catalogView builds the read-only subscription center. Presets come from the
// embedded catalog; a click opens the subscribe form prefilled from the preset
// and saves through the callback. Subscription state follows the repos signal
// so it stays in sync when repos change on the "my subscriptions" page.
func catalogView(repos *ui.Signal[[]config.RepoConfig], categories []catalog.Category, openSubscribe func(catalog.Preset)) {
	keyword := ui.NewSignal("")
	category := ui.NewSignal("") // "" means all

	names := make([]string, 0, len(categories))
	for _, c := range categories {
		names = append(names, c.Name)
	}

	ui.Column().Style(contentStyle).Children(func() {
		ui.Text(locales.NavCatalog()).Style(headlineStyle)
		ui.Text(locales.CatalogSubtitle()).Style(subStyle)

		ui.Column().Style(s.Of(cardStyle, s.Padding(10, 14))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center))).Children(func() {
				ui.Row().Style(s.Of(
					s.Gap(6), s.Align(s.Center), s.Grow(1), s.Padding(0, 8), s.Radius(9),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.055))),
				)).Children(func() {
					ui.Icon(func() *ui.SVG { return svgSearch }).Style(s.Size(15, 15), s.TextColor(s.Palette.TextMuted))
					ui.TextInput(keyword).Placeholder(locales.CatalogSearchPlaceholder()).Style(s.Grow(1))
				})
				ui.SelectNamed(category, append([]string{""}, names...), func(v string) string {
					if v == "" {
						return locales.CatalogAllCategories()
					}
					return v
				})
			})
		})

		ui.Show(func() bool { return len(categories) == 0 }, func() {
			ui.Text(locales.CatalogEmpty()).Style(s.Of(s.TextColor(s.Palette.TextMuted), s.Padding(18, 4)))
		})

		for _, cat := range categories {
			presets := cat.Presets
			catName := cat.Name
			ui.Show(func() bool {
				return category.Get() != "" && category.Get() != catName
			}, func() {}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						ui.Icon(func() *ui.SVG { return svgCatalog }).Style(s.Size(16, 16), s.TextColor(s.Palette.Accent))
						ui.Text(catName).Style(sectionStyle)
					})
					for _, p := range presets {
						preset := p
						ui.Show(func() bool {
							return catalogMatches(preset, strings.ToLower(strings.TrimSpace(keyword.Get())))
						}, func() {
							catalogRow(preset, repos, openSubscribe)
						})
					}
				})
			})
		}
	})
}

// catalogMatches reports whether a preset matches the lower-cased search
// keyword, checking its name, description and every subscription option.
func catalogMatches(p catalog.Preset, needle string) bool {
	if needle == "" {
		return true
	}
	if strings.Contains(strings.ToLower(p.Name), needle) ||
		strings.Contains(strings.ToLower(p.Description), needle) {
		return true
	}
	for _, src := range p.Sources {
		if strings.Contains(strings.ToLower(src.Type), needle) ||
			strings.Contains(strings.ToLower(src.URL), needle) {
			return true
		}
	}
	return false
}

// sameCatalogSource reports whether a subscription already uses the given
// preset source. GitHub owner/repo addresses compare case-insensitively
// because the GitHub source normalises them.
func sameCatalogSource(r config.RepoConfig, src catalog.Source) bool {
	if !strings.EqualFold(r.Type, src.Type) {
		return false
	}
	if src.Type == "github" {
		return strings.EqualFold(r.URL, src.URL)
	}
	return r.URL == src.URL
}

// catalogSourceTypes returns the source types a preset offers in declaration
// order without duplicates.
func catalogSourceTypes(p catalog.Preset) []string {
	seen := make(map[string]bool, len(p.Sources))
	types := make([]string, 0, len(p.Sources))
	for _, src := range p.Sources {
		if seen[src.Type] {
			continue
		}
		seen[src.Type] = true
		types = append(types, src.Type)
	}
	return types
}

// catalogSourceURL returns the preset address for the given source type.
func catalogSourceURL(p catalog.Preset, typ string) string {
	for _, src := range p.Sources {
		if strings.EqualFold(src.Type, typ) {
			return src.URL
		}
	}
	return ""
}

// findCatalogSubscription returns the existing subscription whose source
// matches any option of the preset.
func findCatalogSubscription(repos []config.RepoConfig, p catalog.Preset) (config.RepoConfig, bool) {
	for _, r := range repos {
		for _, src := range p.Sources {
			if sameCatalogSource(r, src) {
				return r, true
			}
		}
	}
	return config.RepoConfig{}, false
}

// catalogRow renders one preset as a card with its detail and a single
// subscribe entry: a subscribe button, or a clickable subscribed badge that
// opens the same form to edit the existing subscription or switch source.
func catalogRow(
	p catalog.Preset,
	repos *ui.Signal[[]config.RepoConfig],
	openSubscribe func(catalog.Preset),
) {
	ui.Row().Style(s.Of(
		releaseRowStyle, s.Align(s.Center), s.Gap(12),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(34), s.Height(34), s.Radius(10), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Selection),
		)).Children(func() {
			ui.Icon(func() *ui.SVG { return svgRss }).Style(s.Size(16, 16), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Text(p.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true)))
			})
			if p.Description != "" {
				ui.Text(p.Description).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
			}
			ui.Text(p.Sources[0].URL).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		})

		if p.Homepage != "" {
			ui.Row().Style(iconBtnStyle).Tooltip(locales.CatalogOpenHomepage()).
				TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
				Children(func() {
					ui.Icon(func() *ui.SVG { return svgExternal }).Style(s.Size(15, 15), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() {
				ui.Current().OpenURL(p.Homepage)
			})
		}

		ui.Row().Style(s.Of(
			s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(8),
		)).Children(func() {
			ui.Show(func() bool {
				_, ok := findCatalogSubscription(repos.Get(), p)
				return ok
			}, func() {
				ui.Row().Style(s.Of(
					s.Gap(5), s.Align(s.Center), s.NoShrink(true), s.Padding(5, 10), s.Radius(9),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.03), s.RGBA(255, 255, 255, 0.05))),
				)).OnClick(func() { openSubscribe(p) }).Children(func() {
					ui.Icon(func() *ui.SVG { return svgCheck }).Style(s.Size(15, 15), s.TextColor(s.Palette.Success))
					ui.Text(locales.CatalogSubscribedBadge()).
						Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Success)))
				})
			}, func() {
				ui.PrimaryButton(locales.CatalogSubscribeButton()).Style(primaryBtn).
					OnClick(func() { openSubscribe(p) })
			})
		})
	})
}

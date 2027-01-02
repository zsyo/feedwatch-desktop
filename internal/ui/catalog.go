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
// embedded catalog; a click subscribes by copying a preset into the watched
// repos via the controller. Subscription state follows the repos signal so it
// stays in sync when repos change on the "my subscriptions" page.
func catalogView(ctrl Controller, repos *ui.Signal[[]config.RepoConfig], categories []catalog.Category) {
	keyword := ui.NewSignal("")
	category := ui.NewSignal("") // "" means all

	names := make([]string, 0, len(categories))
	for _, c := range categories {
		names = append(names, c.Name)
	}

	subscribed := func(src catalog.Source) bool {
		for _, r := range repos.Get() {
			if sameCatalogSource(r, src) {
				return true
			}
		}
		return false
	}
	subscribe := func(p catalog.Preset, src catalog.Source) {
		if subscribed(src) {
			return
		}
		err := ctrl.UpsertRepo(config.RepoConfig{
			Name:         p.Key,
			Type:         src.Type,
			URL:          src.URL,
			Enabled:      true,
			ReleaseScope: config.ReleaseScopeAll,
		})
		if err != nil {
			ui.Current().Toast(locales.CatalogSubscribeFailed(err.Error()))
			return
		}
		repos.Set(append([]config.RepoConfig(nil), ctrl.Repos()...))
		ui.Current().Toast(locales.CatalogSubscribed(p.Name))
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
							catalogRow(preset, subscribed, subscribe)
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

// catalogRow renders one preset as a card with its detail and one subscribe
// button per source option. Each option flips to its own subscribed state
// once that type and URL are watched.
func catalogRow(
	p catalog.Preset,
	subscribed func(catalog.Source) bool,
	subscribe func(catalog.Preset, catalog.Source),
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
			for _, src := range p.Sources {
				source := src
				ui.Show(func() bool { return subscribed(source) }, func() {
					ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Children(func() {
						ui.Icon(func() *ui.SVG { return svgCheck }).Style(s.Size(15, 15), s.TextColor(s.Palette.Success))
						ui.Text(typeLabel(source.Type) + " · " + locales.CatalogSubscribedBadge()).
							Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Success)))
					})
				}, func() {
					ui.PrimaryButton(locales.CatalogSubscribeSource(typeLabel(source.Type))).Style(primaryBtn).
						OnClick(func() { subscribe(p, source) })
				})
			}
		})
	})
}

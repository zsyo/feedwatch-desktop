package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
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

	subscribed := func(url string) bool {
		for _, r := range repos.Get() {
			if r.URL == url {
				return true
			}
		}
		return false
	}
	subscribe := func(p catalog.Preset) {
		if subscribed(p.URL) {
			return
		}
		err := ctrl.UpsertRepo(config.RepoConfig{
			Name:         p.Key,
			Type:         "atom",
			URL:          p.URL,
			Enabled:      true,
			ReleaseScope: config.ReleaseScopeStable,
			Filter:       config.FilterConfig{StableOnly: true},
		})
		if err != nil {
			ui.Current().Toast("订阅失败: " + err.Error())
			return
		}
		repos.Set(append([]config.RepoConfig(nil), ctrl.Repos()...))
		ui.Current().Toast("已订阅 " + p.Name)
	}

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(24), s.Gap(18))).Children(func() {
		ui.Text("订阅中心").Style(headlineStyle)
		ui.Text("从内置目录挑选订阅源，一键加入「我的订阅」。目录为只读，更新随应用发布。").Style(subStyle)

		ui.Column().Style(s.Of(cardStyle, s.Padding(10, 14))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center))).Children(func() {
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Grow(1))).Children(func() {
					iconText(iconSearch, 15, s.Palette.TextMuted)
					ui.TextInput(keyword).Placeholder("搜索名称、简介或链接").Style(s.Grow(1))
				})
				ui.SelectNamed(category, append([]string{""}, names...), func(v string) string {
					if v == "" {
						return "全部分类"
					}
					return v
				})
			})
		})

		ui.Show(func() bool { return len(categories) == 0 }, func() {
			ui.Text("内置目录为空。").Style(s.Of(s.TextColor(s.Palette.TextMuted), s.Padding(18, 4)))
		})

		for _, cat := range categories {
			presets := cat.Presets
			catName := cat.Name
			ui.Show(func() bool {
				return category.Get() != "" && category.Get() != catName
			}, func() {}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						iconText(iconCollection, 16, s.Palette.Accent)
						ui.Text(catName).Style(sectionStyle)
					})
					for _, p := range presets {
						preset := p
						ui.Show(func() bool {
							needle := strings.ToLower(strings.TrimSpace(keyword.Get()))
							if needle == "" {
								return true
							}
							return strings.Contains(strings.ToLower(preset.Name), needle) ||
								strings.Contains(strings.ToLower(preset.Description), needle) ||
								strings.Contains(strings.ToLower(preset.URL), needle)
						}, func() {
							catalogRow(preset, subscribed, subscribe)
						})
					}
				})
			})
		}
	})
}

// catalogRow renders one preset as a card with its detail and a subscribe
// button that flips to "已订阅" once the URL is watched.
func catalogRow(
	p catalog.Preset,
	subscribed func(string) bool,
	subscribe func(catalog.Preset),
) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(12, 14), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				iconText(iconRss, 14, s.Palette.Accent)
				ui.Text(p.Name).Style(s.Of(s.FontWeight(s.Semibold), s.NoWrap(true)))
			})
			if p.Description != "" {
				ui.Text(p.Description).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
			}
			ui.Text(p.URL).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		})

		if p.Homepage != "" {
			ui.Box().Style(s.Of(s.Radius(8), s.Padding(6), s.Cursor(s.CursorPointer))).
				Tooltip("打开项目主页").Children(func() {
					iconText(iconExternal, 15, s.Palette.TextMuted)
				}).OnClick(func() {
					ui.Current().OpenURL(p.Homepage)
				})
		}

		ui.Show(func() bool { return subscribed(p.URL) }, func() {
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Padding(6, 10))).Children(func() {
				iconText(iconCheckCircle, 15, s.Palette.Success)
				ui.Text("已订阅").Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Success)))
			})
		}, func() {
			ui.PrimaryButton("订阅").Style(s.Radius(8)).OnClick(func() { subscribe(p) })
		})
	})
}

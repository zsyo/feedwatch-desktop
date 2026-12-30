package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
)

// iconButton is a compact icon-only button with a hover tooltip.
func iconButton(icon func() *ui.SVG, tip string, color s.Color, onClick func()) ui.Element {
	return ui.Row().Style(iconBtnStyle).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Size(16, 16), s.TextColor(color))
	})
}

// repoIcon chooses the line icon for a subscription's source type.
func repoIcon(t string) func() *ui.SVG {
	if t == "atom" {
		return func() *ui.SVG { return svgRss }
	}
	return func() *ui.SVG { return svgGithub }
}

// repoListItem renders one subscription in the left list of the "my
// subscriptions" page. Clicking it selects the subscription on the right.
func repoListItem(
	r config.RepoConfig,
	selected *ui.Signal[string],
	onSelect func(string),
	lastChecked *ui.Signal[map[string]time.Time],
	unreadFeeds *ui.Signal[map[string]bool],
	feedErrors *ui.Signal[map[string]domain.FeedError],
) {
	chosen := func() bool { return selected.Get() == r.Name }
	ui.Row().Style(s.Of(
		repoItemStyle, s.Gap(10), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if !chosen() {
				return s.Attr{}
			}
			return s.Background(s.Palette.Selection)
		}),
	)).OnClick(func() { onSelect(r.Name) }).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(32), s.Height(32), s.Radius(9), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				if chosen() {
					return s.Background(s.Palette.Surface)
				}
				return s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.05)))
			}),
		)).Children(func() {
			ui.Icon(repoIcon(r.Type)).Style(s.Size(16, 16), s.TextColor(func() s.Color {
				if chosen() {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}))
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				ui.Text(r.Name).Style(s.Of(
					s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true),
				))
				ui.Show(func() bool { return unreadFeeds.Get()[r.Name] }, func() {
					ui.Text("新").Style(newBadgeStyle)
				})
				ui.Show(func() bool { return feedErrors.Get()[r.Name].Kind != "" }, func() {
					errorBadge(feedErrors.Get()[r.Name])
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(5), s.Align(s.Center))).Children(func() {
				ui.Text(typeLabel(r.Type)).Style(s.Of(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
				))
				if !r.Enabled {
					ui.Text("· 已停用").Style(s.Of(
						s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
					))
				}
				ui.Box().Style(s.Grow(1))
				ui.Text(func() string {
					if err := feedErrors.Get()[r.Name]; err.Kind != "" {
						if err.At.IsZero() {
							return "检查失败"
						}
						return "失败 " + err.At.Local().Format("01-02 15:04")
					}
					t := lastChecked.Get()[r.Name]
					if t.IsZero() {
						return "未检查"
					}
					return t.Local().Format("01-02 15:04")
				}).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)))
			})
		})
	})
}

// releaseRow renders one release of the selected subscription. Clicking the
// row marks it read and opens the full release message in a dialog.
func releaseRow(rel domain.Release, unread *ui.Signal[bool], viewing *ui.Signal[*domain.Release], onRead func(domain.Release)) {
	title := rel.Title
	if title == "" {
		title = rel.Version
	}
	if title == "" {
		title = rel.ID
	}
	row := ui.Row().Style(s.Of(
		releaseRowStyle, s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if !unread.Get() {
				return s.Attr{}
			}
			return s.Background(s.LightDark(s.RGBA(120, 100, 218, 0.08), s.RGBA(176, 160, 239, 0.12)))
		}),
	)).Tooltip("查看发版说明").
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Children(func() {
			ui.Row().Style(s.Of(
				s.Width(3), s.Align(s.Stretch), s.Radius(2), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if !unread.Get() {
						return s.Background(s.Transparent)
					}
					return s.Background(s.Palette.Accent)
				}),
			))
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1),
					))
					ui.Show(func() bool { return unread.Get() }, func() {
						ui.Text("新").Style(newBadgeStyle)
					})
				})
				if t := rel.EffectiveTime(); !t.IsZero() {
					ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Children(func() {
						ui.Icon(func() *ui.SVG { return svgClock }).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted))
						ui.Text(t.Local().Format("2006-01-02 15:04")).Style(s.Of(
							s.FontSize(12), s.TextColor(s.Palette.TextMuted),
						))
					})
				}
			})
			ui.Icon(func() *ui.SVG { return svgExternal }).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted))
		})
	row.OnClick(func() {
		if onRead != nil {
			onRead(rel)
		}
		viewing.Set(&rel)
	})
}

func typeLabel(t string) string {
	if t == "atom" {
		return "Atom"
	}
	return "GitHub"
}

func errorBadgeLabel(kind string) string {
	switch kind {
	case domain.FeedErrorNotFound:
		return "源不存在"
	case domain.FeedErrorGone:
		return "源已删除"
	case domain.FeedErrorDMCA:
		return "DMCA"
	case domain.FeedErrorRedirect:
		return "重定向错误"
	default:
		return "不可访问"
	}
}

func errorBadgeDescription(kind string) string {
	switch kind {
	case domain.FeedErrorNotFound:
		return "源不存在，已自动跳过请求"
	case domain.FeedErrorGone:
		return "源已删除，已自动跳过请求"
	case domain.FeedErrorDMCA:
		return "DMCA 下架，已自动跳过请求"
	case domain.FeedErrorRedirect:
		return "重定向后的地址不是 Atom/RSS 格式，下一轮会重试"
	default:
		return "订阅源访问异常"
	}
}

// errorBadge renders the red badge for a feed with a current fetch error.
func errorBadge(err domain.FeedError) ui.Element {
	label := errorBadgeLabel(err.Kind)
	tip := errorBadgeDescription(err.Kind)
	if !err.At.IsZero() {
		tip += " · 最近失败 " + err.At.Local().Format("01-02 15:04")
	}
	return ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Children(func() {
			ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.Danger)))
			ui.Text(label).Style(errorBadgeStyle)
		})
}

// Signal aliases keep the form helper signatures readable.
type strSignal = *ui.Signal[string]

// repoForm renders the add/edit subscription form, shown inside a dialog.
func repoForm(
	formOpen *ui.Signal[bool],
	formEdit strSignal,
	fName, fType, fURL, fToken, fScope strSignal,
	formErr *ui.Memo[string],
	saveForm func(*ui.Context),
) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
		ui.Icon(func() *ui.SVG { return svgRss }).Style(s.Size(18, 18), s.TextColor(s.Palette.Accent))
		ui.Text(func() string {
			if formEdit.Get() == "" {
				return "添加订阅"
			}
			return "编辑订阅"
		}).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1)))
	})

	ui.Form(func() {
		ui.Field("名称", func() {
			ui.TextInput(fName).Placeholder("例如 golang/go")
		})
		ui.Field("类型", func() {
			ui.Select(fType, []string{"github", "atom"})
		})
		ui.Field("地址", func() {
			ui.Show(func() bool { return fType.Get() == "github" }, func() {
				ui.TextInput(fURL).Placeholder("owner/repo")
			}, func() {
				ui.TextInput(fURL).Placeholder("https://github.com/owner/repo/releases.atom")
			})
		})
		ui.Show(func() bool { return fType.Get() == "github" }, func() {
			ui.Field("发布范围", func() {
				ui.SelectNamed(fScope, []string{
					config.ReleaseScopeStable,
					config.ReleaseScopePrerelease,
					config.ReleaseScopeAll,
				}, scopeName)
			})
			ui.Field("Token", func() {
				ui.TextInput(fToken).Placeholder("可选，留空使用全局 Token").Password(true)
			})
		})
		ui.Show(func() bool { return fType.Get() == "atom" }, func() {
			ui.Field("发布条目", func() {
				ui.Text("Atom 订阅固定获取全部条目，不区分正式版和预发布。").Style(s.Of(
					s.FontSize(12), s.TextColor(s.Palette.TextMuted),
				))
			})
		})
	})

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
		ui.Text(formErr).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1)))
		ui.Button("取消").Style(primaryBtn).OnClick(func() { formOpen.Set(false) })
		ui.PrimaryButton("保存").Style(primaryBtn).OnClick(func() { saveForm(ui.Current()) })
	})
}

func scopeName(v string) string {
	switch v {
	case config.ReleaseScopeStable:
		return "仅稳定版"
	case config.ReleaseScopePrerelease:
		return "仅预发布"
	default:
		return "全部"
	}
}

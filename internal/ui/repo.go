package ui

import (
	"fmt"
	"net/http"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
)

// iconButton is a compact icon-only button with a hover tooltip.
func iconButton(glyph rune, tip string, color s.Color, onClick func()) ui.Element {
	return ui.Row().Style(iconBtnStyle).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		OnClick(onClick).Children(func() {
		iconText(glyph, 15, color)
	})
}

// repoListItem renders one subscription in the left list of the "my
// subscriptions" page. Clicking it selects the subscription on the right.
func repoListItem(
	r config.RepoConfig,
	selected *ui.Signal[string],
	onSelect func(string),
	lastChecked *ui.Signal[map[string]time.Time],
	unreadFeeds *ui.Signal[map[string]bool],
	feedErrors *ui.Signal[map[string]int],
) {
	ui.Column().Style(s.Of(
		repoItemStyle,
		s.Dynamic(func() s.Attr {
			if selected.Get() != r.Name {
				return s.Attr{}
			}
			return s.Background(s.Palette.Selection)
		}),
	)).OnClick(func() { onSelect(r.Name) }).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
			ui.Text(r.Name).Style(s.Of(
				s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true),
			))
			ui.Show(func() bool { return unreadFeeds.Get()[r.Name] }, func() {
				ui.Text("新").Style(newBadgeStyle)
			})
			ui.Show(func() bool { return feedErrors.Get()[r.Name] != 0 }, func() {
				errorBadge(feedErrors.Get()[r.Name])
			})
			if !r.Enabled {
				ui.Text("已停用").Style(s.Of(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
				))
			}
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
			ui.Text(typeLabel(r.Type)).Style(s.Of(
				s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
			))
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				t := lastChecked.Get()[r.Name]
				if t.IsZero() {
					return "未检查"
				}
				return "最后检查 " + t.Local().Format("01-02 15:04")
			}).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)))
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
	st := s.Of(releaseRowStyle, s.Cursor(s.CursorPointer))
	row := ui.Row().Style(st).Tooltip("查看发版说明").
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1),
					))
					ui.Show(func() bool { return unread.Get() }, func() {
						ui.Text("新").Style(newBadgeStyle)
					})
				})
				if t := rel.EffectiveTime(); !t.IsZero() {
					ui.Text("发布时间 · " + t.Local().Format("2006-01-02 15:04")).Style(s.Of(
						s.FontSize(12), s.TextColor(s.Palette.TextMuted),
					))
				}
			})
		})
	row.OnClick(func() {
		if onRead != nil {
			onRead(rel)
		}
		viewing.Set(&rel)
	})
}

// repoRow renders one repository as a horizontal card with its status and
// edit/delete actions.
func repoRow(
	ctrl Controller,
	refresh func(),
	openEdit func(config.RepoConfig),
	r config.RepoConfig,
) {
	enabled := ui.NewSignal(r.Enabled)
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Text(r.Name).Style(s.Of(s.FontWeight(s.Semibold), s.NoWrap(true)))
				ui.Text(typeLabel(r.Type)).Style(badgeStyle)
			})
			ui.Text(r.URL).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		})

		ui.Switch(enabled, "").OnChange(func() {
			_ = ctrl.SetEnabled(r.Name, enabled.Get())
			refresh()
		}).Label("启用或停用该仓库")

		ui.Button("编辑").Style(primaryBtn).OnClick(func() { openEdit(r) })
		ui.Button("删除").Style(s.Of(s.Radius(8), s.TextColor(s.Palette.Danger))).OnClick(func() {
			if err := ctrl.RemoveRepo(r.Name); err != nil {
				ui.Current().Toast("删除失败: " + err.Error())
				return
			}
			refresh()
			ui.Current().Toast("已删除 " + r.Name)
		})
	})
}

func typeLabel(t string) string {
	if t == "atom" {
		return "Atom"
	}
	return "GitHub"
}

// errorBadgeLabel names a permanent HTTP status for the red subscription badge.
func errorBadgeLabel(code int) string {
	switch code {
	case http.StatusNotFound:
		return "源不存在"
	case http.StatusGone:
		return "源已删除"
	case http.StatusUnavailableForLegalReasons:
		return "DMCA"
	default:
		return "不可访问"
	}
}

// errorBadge renders the red badge for a feed that is permanently unreachable.
func errorBadge(code int) ui.Element {
	label := errorBadgeLabel(code)
	return ui.Row().Tooltip(fmt.Sprintf("HTTP %d：%s，已自动跳过请求", code, label)).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Children(func() {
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
		iconText(iconRss, 17, s.Palette.Accent)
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

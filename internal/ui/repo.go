package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/config"
)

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

// Signal aliases keep the form helper signatures readable.
type (
	strSignal = *ui.Signal[string]
	boolSig   = *ui.Signal[bool]
)

// repoForm renders the inline add/edit form.
func repoForm(
	ctrl Controller,
	refresh func(),
	formOpen *ui.Signal[bool],
	formEdit strSignal,
	fName, fType, fURL, fToken, fScope strSignal,
	fStable boolSig,
	formErr *ui.Memo[string],
	saveForm func(*ui.Context),
) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Gap(12), s.Radius(12),
		s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Text(func() string {
				if formEdit.Get() == "" {
					return "添加仓库"
				}
				return "编辑仓库"
			}).Style(s.Of(s.FontWeight(s.Semibold), s.Grow(1)))
			ui.Button("取消").Style(primaryBtn).OnClick(func() { formOpen.Set(false) })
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
			ui.Field("发布范围", func() {
				ui.SelectNamed(fScope, []string{"stable", "prerelease", "all"}, scopeName)
			})
			ui.Field("Token", func() {
				ui.TextInput(fToken).Placeholder("可选，用于提高 GitHub API 限额").Password(true)
			})
			ui.Field("仅稳定版", func() {
				ui.Switch(fStable, "")
			})
		})

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Justify(s.End))).Children(func() {
			ui.Text(formErr).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1)))
			ui.PrimaryButton("保存").Style(primaryBtn).OnClick(func() { saveForm(ui.Current()) })
		})
	})
}

func scopeName(v string) string {
	switch v {
	case "stable":
		return "仅稳定版"
	case "prerelease":
		return "仅预发布"
	default:
		return "全部"
	}
}

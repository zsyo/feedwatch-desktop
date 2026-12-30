package ui

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
)

// AppVersion is the fallback version shown in Settings > About when the app
// runs outside a mygo package build. It can also be set at build time with
// -ldflags "-X feedwatch/internal/ui.AppVersion=v0.1.0".
var AppVersion = "dev"

const (
	projectHomepageURL = "https://github.com/zsyo/feedwatch-desktop"
	projectFeedbackURL = "https://github.com/zsyo/feedwatch-desktop/issues/new"
)

func updateChannelIndex(channel string) int {
	if strings.EqualFold(strings.TrimSpace(channel), config.UpdateChannelPrerelease) {
		return 0
	}
	return 1
}

func updateChannelValue(index int) string {
	if index == 0 {
		return config.UpdateChannelPrerelease
	}
	return config.UpdateChannelStable
}

func updateStatusText(info domain.UpdateInfo) (string, string) {
	switch info.Status {
	case domain.UpdateAvailable:
		return "发现更新：" + info.Version, info.URL
	case domain.UpdateCurrent:
		return "已是最新版：" + info.Version, ""
	default:
		return "暂无可用版本", ""
	}
}

func aboutAction(icon func() *ui.SVG, label string, onClick func()) ui.Element {
	return ui.Row().Style(s.Of(
		s.Gap(6), s.Align(s.Center), s.Padding(6, 10), s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Text)))
	})
}

// aboutStaticButton gives a read-only value the same borderless button box
// and padding as the clickable actions so right edges line up.
func aboutStaticButton(label string) ui.Element {
	return ui.Row().Style(s.Of(
		s.Align(s.Center), s.Justify(s.Center), s.Padding(6, 10), s.Radius(8),
	)).Children(func() {
		ui.Text(label).Style(s.Of(
			s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
			s.NoWrap(true),
		))
	})
}

// settingRow lays out one settings entry with its title and notes on the
// left and its control on the right. Optional notes render dynamic status
// lines below the static subtitle.
func settingRow(title, subtitle string, right func(), notes ...func() string) ui.Element {
	return ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(12))).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
			}
			for _, note := range notes {
				ui.Text(note).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
			}
		})
		if right != nil {
			right()
		}
	})
}

// aboutCard renders the project info section of the settings page.
func aboutCard(
	ctrl Controller,
	ctx *ui.Context,
	channel *ui.Signal[int],
	updateStatus *ui.Signal[string],
	updateURL *ui.Signal[string],
) ui.Element {
	version := strings.TrimSpace(mygo.App.Version())
	if version == "" {
		version = strings.TrimSpace(AppVersion)
	}
	if version == "" {
		version = "dev"
	}
	return ui.Column().Style(cardStyle).Children(func() {
		cardTitle(func() *ui.SVG { return svgInfo }, "关于")

		settingRow("项目主页", "github.com/zsyo/feedwatch-desktop", func() {
			ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
				aboutAction(func() *ui.SVG { return svgGithub }, "前往主页", func() {
					ui.Current().OpenURL(projectHomepageURL)
				})
				aboutAction(func() *ui.SVG { return svgExternal }, "前往反馈", func() {
					ui.Current().OpenURL(projectFeedbackURL)
				})
			})
		})

		settingRow("当前版本", "FeedWatch 正在运行的版本号", func() {
			aboutStaticButton(version)
		})

		settingRow("更新渠道", "正式版仅包含稳定发布；预览版可提前体验新功能，包含预发布版本", func() {
			ui.Segmented(channel, "预览版", "正式版").Label("更新渠道").OnChange(func() {
				if err := ctrl.SetUpdateChannel(updateChannelValue(channel.Get())); err != nil {
					ui.Current().Toast("更新渠道设置失败: " + err.Error())
				}
			})
		})

		settingRow("检查更新", "从 GitHub Releases 获取最新版本信息", func() {
			ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Show(func() bool { return updateStatus.Get() != "" }, func() {
					ui.Text(func() string { return updateStatus.Get() }).Style(s.Of(
						s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1),
					))
				})
				ui.Show(func() bool { return updateURL.Get() != "" }, func() {
					ui.PrimaryButton("前往发布页").Style(primaryBtn).OnClick(func() {
						if url := updateURL.Get(); url != "" {
							ui.Current().OpenURL(url)
						}
					})
				})
				ui.PrimaryButton("检查更新").Style(primaryBtn).OnClick(func() {
					updateStatus.Set("正在检查更新...")
					updateURL.Set("")
					ctrl.CheckUpdate(updateChannelValue(channel.Get()), version, func(info domain.UpdateInfo, err error) {
						if err != nil {
							ctx.Post(func() {
								updateStatus.Set("检查更新失败: " + err.Error())
								updateURL.Set("")
							})
							return
						}
						msg, url := updateStatusText(info)
						ctx.Post(func() {
							updateStatus.Set(msg)
							updateURL.Set(url)
						})
					})
				})
			})
		})
	})
}

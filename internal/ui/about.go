package ui

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/resources/data/locales"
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

// updateState holds the state of the last manual update check, kept as data
// so its label follows the app's language.
type updateState struct {
	checking bool
	failed   bool
	err      string
	info     domain.UpdateInfo
}

// updateStatusLabel renders the state of the last update check in the app's
// language.
func updateStatusLabel(s updateState) string {
	if s.checking {
		return locales.AboutCheckRunning()
	}
	if s.failed {
		return locales.AboutCheckFailed(s.err)
	}
	switch s.info.Status {
	case domain.UpdateAvailable:
		return locales.AboutUpdateAvailable(s.info.Version)
	case domain.UpdateCurrent:
		return locales.AboutUpdateCurrent(s.info.Version)
	default:
		return locales.AboutUpdateNone()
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
	updateStatus *ui.Signal[updateState],
) ui.Element {
	version := strings.TrimSpace(mygo.App.Version())
	if version == "" {
		version = strings.TrimSpace(AppVersion)
	}
	if version == "" {
		version = "dev"
	}
	return ui.Column().Style(cardStyle).Children(func() {
		cardTitle(func() *ui.SVG { return svgInfo }, locales.AboutCardTitle())

		settingRow(locales.AboutHomepageTitle(), "github.com/zsyo/feedwatch-desktop", func() {
			ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
				aboutAction(func() *ui.SVG { return svgGithub }, locales.AboutGoHomepage(), func() {
					ui.Current().OpenURL(projectHomepageURL)
				})
				aboutAction(func() *ui.SVG { return svgExternal }, locales.AboutFeedback(), func() {
					ui.Current().OpenURL(projectFeedbackURL)
				})
			})
		})

		settingRow(locales.AboutVersionTitle(), locales.AboutVersionSubtitle(), func() {
			aboutStaticButton(version)
		})

		settingRow(locales.AboutChannelTitle(), locales.AboutChannelSubtitle(), func() {
			ui.Segmented(channel, locales.AboutChannelPrerelease(), locales.AboutChannelStable()).Label(locales.AboutChannelLabel()).OnChange(func() {
				if err := ctrl.SetUpdateChannel(updateChannelValue(channel.Get())); err != nil {
					ui.Current().Toast(locales.AboutChannelFailed(err.Error()))
				}
			})
		})

		settingRow(locales.AboutCheckTitle(), locales.AboutCheckSubtitle(), func() {
			ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Show(func() bool {
					st := updateStatus.Get()
					return st.checking || st.failed || st.info.Status != ""
				}, func() {
					ui.Text(func() string { return updateStatusLabel(updateStatus.Get()) }).Style(s.Of(
						s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1),
					))
				})
				ui.Show(func() bool { return updateStatus.Get().info.URL != "" }, func() {
					ui.PrimaryButton(locales.AboutCheckReleasePage()).Style(primaryBtn).OnClick(func() {
						if url := updateStatus.Get().info.URL; url != "" {
							ui.Current().OpenURL(url)
						}
					})
				})
				ui.PrimaryButton(locales.AboutCheckButton()).Style(primaryBtn).OnClick(func() {
					updateStatus.Set(updateState{checking: true})
					ctrl.CheckUpdate(updateChannelValue(channel.Get()), version, func(info domain.UpdateInfo, err error) {
						if err != nil {
							ctx.Post(func() {
								updateStatus.Set(updateState{failed: true, err: err.Error()})
							})
							return
						}
						ctx.Post(func() {
							updateStatus.Set(updateState{info: info})
						})
					})
				})
			})
		})
	})
}

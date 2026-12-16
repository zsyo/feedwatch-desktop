// Package ui holds the mygo native-UI views of the desktop app. It depends on
// a small Controller interface so it never imports the app package.
package ui

import (
	"log"
	"reflect"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/assets"
	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
)

// Controller is the set of actions the main window needs from the app layer.
type Controller interface {
	Repos() []config.RepoConfig
	UpsertRepo(config.RepoConfig) error
	RemoveRepo(name string) error
	SetEnabled(name string, enabled bool) error
	SetTheme(config.Theme) error
	SetInterval(time.Duration) error
	CheckNow()
}

const (
	pageSubs     = "subs"
	pageCatalog  = "catalog"
	pageSettings = "settings"
)

// Shared style bundles give the whole app a consistent, modern look. Palette
// tokens make both themes work without per-widget branching.
var (
	pageStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Palette.Background),
	)

	contentStyle = s.Of(
		s.Width(s.Fill), s.Grow(1),
		s.Padding(24), s.Gap(20),
		s.MaxWidth(860),
	)

	sidebarStyle = s.Of(
		s.Width(208), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(14, 12), s.Gap(6),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)

	navItemStyle = s.Of(
		s.Width(s.Fill), s.Gap(10), s.Align(s.Center),
		s.Padding(10, 12), s.Radius(9), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	cardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(20),
		s.Gap(14),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)}),
	)

	headlineStyle = s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	subStyle      = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	sectionStyle  = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))

	rowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(10), s.Padding(10, 12),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	badgeStyle = s.Of(
		s.Padding(2, 8), s.Radius(999),
		s.FontSize(11), s.FontWeight(s.Medium),
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
	)

	primaryBtn = s.Of(s.Radius(8))
)

var intervalOptions = []string{"5m", "10m", "15m", "30m", "1h", "2h", "6h", "12h"}

var themeOptions = []string{
	string(config.ThemeLight), string(config.ThemeDark), string(config.ThemeAuto),
}

func themeName(v string) string {
	switch config.Theme(v) {
	case config.ThemeLight:
		return "浅色"
	case config.ThemeDark:
		return "深色"
	default:
		return "自动（跟随系统）"
	}
}

// navItem is one clickable sidebar row. The chosen item is highlighted via a
// dynamic style that follows the page signal. Its label and icon switch to
// the plain text color so they stay readable on the tinted selection fill.
func navItem(page *ui.Signal[string], id string, glyph rune, label string) {
	selected := func() bool { return page.Get() == id }
	ui.Row().Style(s.Of(
		navItemStyle,
		s.Dynamic(func() s.Attr {
			if !selected() {
				return s.Attr{}
			}
			return s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Text))
		}),
	)).OnClick(func() { page.Set(id) }).Children(func() {
		iconTextColor(glyph, 17, func() s.Color {
			if selected() {
				return s.Palette.Text
			}
			return s.Palette.Accent
		})
		ui.Text(label).Style(s.Of(s.FontSize(14), s.NoWrap(true)))
	})
}

// contentThemes returns the light and dark window themes with the inactive
// accent left unset: the accent keeps its color when the window loses focus,
// so only the native title bar grays out, not the content.
func contentThemes() (light, dark *ui.Theme) {
	light = ui.LightTheme()
	light.InactiveAccent = s.Color{}
	dark = ui.DarkTheme()
	dark.InactiveAccent = s.Color{}
	return light, dark
}

// NewMainView builds the main window's view. The view runs once; signals keep
// the pages reactive afterwards.
func NewMainView(ctrl Controller, cfg config.Config) func() {
	return func() {
		ui.Current().SetThemes(contentThemes())
		page := ui.NewSignal(pageSubs)
		repos := ui.NewSignalFunc(cfg.Repos, func(a, b []config.RepoConfig) bool {
			return reflect.DeepEqual(a, b)
		})
		theme := ui.NewSignal(string(cfg.Theme))
		interval := ui.NewSignal(cfg.Poll.Interval.String())

		// Draft signals for the add/edit form live for the whole view.
		formOpen := ui.NewSignal(false)
		formEdit := ui.NewSignal("") // "" means a new repo
		fName := ui.NewSignal("")
		fType := ui.NewSignal("github")
		fURL := ui.NewSignal("")
		fToken := ui.NewSignal("")
		fScope := ui.NewSignal("stable")
		fStable := ui.NewSignal(true)
		formErr := ui.NewMemo(func() string {
			if strings.TrimSpace(fName.Get()) == "" {
				return "请输入仓库名称"
			}
			if strings.TrimSpace(fURL.Get()) == "" {
				if fType.Get() == "github" {
					return "请输入 owner/repo"
				}
				return "请输入 releases.atom 地址"
			}
			return ""
		})
		repoCount := ui.NewMemo(func() int { return len(repos.Get()) })

		refresh := func() { repos.Set(append([]config.RepoConfig(nil), ctrl.Repos()...)) }

		openNew := func() {
			formEdit.Set("")
			fName.Set("")
			fType.Set("github")
			fURL.Set("")
			fToken.Set("")
			fScope.Set("stable")
			fStable.Set(true)
			formOpen.Set(true)
		}
		openEdit := func(r config.RepoConfig) {
			formEdit.Set(r.Name)
			fName.Set(r.Name)
			fType.Set(r.Type)
			fURL.Set(r.URL)
			fToken.Set(r.Token)
			if r.ReleaseScope == "" {
				fScope.Set("stable")
			} else {
				fScope.Set(r.ReleaseScope)
			}
			fStable.Set(r.Filter.StableOnly)
			formOpen.Set(true)
		}
		saveForm := func(c *ui.Context) {
			if errMsg := formErr.Get(); errMsg != "" {
				c.Toast(errMsg)
				return
			}
			r := config.RepoConfig{
				Name:         strings.TrimSpace(fName.Get()),
				Type:         fType.Get(),
				URL:          strings.TrimSpace(fURL.Get()),
				Enabled:      true,
				Token:        strings.TrimSpace(fToken.Get()),
				ReleaseScope: fScope.Get(),
				Filter:       config.FilterConfig{StableOnly: fStable.Get()},
			}
			// Editing an existing repo by name preserves its enabled flag.
			if formEdit.Get() != "" {
				for _, old := range ctrl.Repos() {
					if old.Name == formEdit.Get() {
						r.Enabled = old.Enabled
					}
				}
			}
			if err := ctrl.UpsertRepo(r); err != nil {
				c.Toast("保存失败: " + err.Error())
				return
			}
			refresh()
			formOpen.Set(false)
			c.Toast("已保存，设置将在下一轮生效")
		}

		categories, err := catalog.Load()
		if err != nil {
			log.Println("catalog:", err)
			categories = nil
		}

		subsPage := func() {
			ui.ScrollView().Style(pageStyle).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					// Header
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(12))).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							ui.Text("我的订阅").Style(headlineStyle)
							ui.Text("管理正在监听的 GitHub Releases 与 Atom 订阅源").Style(subStyle)
						})
						ui.PrimaryButton("立即检查").Style(primaryBtn).OnClick(func() {
							ctrl.CheckNow()
							ui.Current().Toast("已开始检查")
						})
					})

					// Repos card
					ui.Column().Style(cardStyle).Children(func() {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text("监听的仓库").Style(sectionStyle)
								ui.Textf("%d 个仓库", repoCount).Style(subStyle)
							})
							ui.Button("+ 添加仓库").Style(primaryBtn).OnClick(openNew)
						})

						ui.Show(func() bool { return len(repos.Get()) == 0 }, func() {
							ui.Text("还没有订阅。点击「添加仓库」或在「订阅中心」一键订阅。").Style(
								s.Of(s.TextColor(s.Palette.TextMuted), s.Padding(18, 4)),
							)
						}, func() {
							ui.List(repos, func(r config.RepoConfig) string { return r.Name }, func(r config.RepoConfig, _ ui.ListRow) {
								repoRow(ctrl, refresh, openEdit, r)
							}).RowHeight(62).Label("仓库列表").Style(s.Width(s.Fill))
						})

						ui.Show(formOpen, func() {
							repoForm(ctrl, refresh, formOpen, formEdit, fName, fType, fURL, fToken, fScope, fStable, formErr, saveForm)
						})
					})
				})
			})
		}

		settingsPage := func() {
			ui.ScrollView().Style(pageStyle).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					ui.Text("设置中心").Style(headlineStyle)
					ui.Text("偏好设置与轮询参数").Style(subStyle)

					ui.Column().Style(cardStyle).Children(func() {
						ui.Text("偏好设置").Style(sectionStyle)
						ui.Form(func() {
							ui.Field("主题", func() {
								ui.SelectNamed(theme, themeOptions, themeName).OnChange(func() {
									if err := ctrl.SetTheme(config.Theme(theme.Get())); err != nil {
										ui.Current().Toast("主题设置失败: " + err.Error())
									}
								})
							})
							ui.Field("检查间隔", func() {
								ui.Select(interval, intervalOptions).OnChange(func() {
									d, err := time.ParseDuration(interval.Get())
									if err != nil {
										return
									}
									if err := ctrl.SetInterval(d); err != nil {
										ui.Current().Toast("轮询间隔设置失败: " + err.Error())
									}
								})
							})
						})
						ui.Text("间隔越短越及时，但会增加对 GitHub 的请求量。").Style(subStyle)
					})
				})
			})
		}

		ui.Row().Style(pageStyle).Children(func() {
			// Sidebar
			ui.Column().Style(sidebarStyle).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10, 16, 10))).Children(func() {
					iconText(iconGithub, 22, s.Palette.Accent)
					ui.Text("FeedWatch").Style(s.Of(s.FontWeight(s.Bold), s.FontSize(16), s.TextColor(s.Palette.Text)))
				})
				navItem(page, pageSubs, iconCollection, "我的订阅")
				navItem(page, pageCatalog, iconShop, "订阅中心")
				navItem(page, pageSettings, iconGear, "设置中心")
			})

			// Content region
			ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill))).Children(func() {
				ui.Show(func() bool { return page.Get() == pageSubs }, subsPage)
				ui.Show(func() bool { return page.Get() == pageCatalog }, func() {
					ui.ScrollView().Style(pageStyle).Children(func() {
						catalogView(ctrl, repos, categories)
					})
				})
				ui.Show(func() bool { return page.Get() == pageSettings }, settingsPage)
			})
		})
	}
}

// NewMainWindow creates the application's main window.
func NewMainWindow(ctrl Controller, cfg config.Config) *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "FeedWatch",
		Width:     920,
		Height:    640,
		MinWidth:  720,
		MinHeight: 500,
		Content:   ui.View(NewMainView(ctrl, cfg)),
	})
	if err := win.SetIcon(assets.WindowIcon()); err != nil {
		log.Println("window icon:", err)
	}
	return win
}

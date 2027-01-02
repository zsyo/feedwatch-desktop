// Package ui holds the mygo native-UI views of the desktop app. It depends on
// a small Controller interface so it never imports the app package.
package ui

import (
	"fmt"
	"log"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/assets"
	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/resources/locales"
)

// Controller is the set of actions the main window needs from the app layer.
type Controller interface {
	Repos() []config.RepoConfig
	UpsertRepo(config.RepoConfig) error
	UpdateRepo(oldName string, r config.RepoConfig) error
	RemoveRepo(name string) error
	SetEnabled(name string, enabled bool) error
	OpenAtLogin() bool
	SetOpenAtLogin(open bool) error
	SetTheme(config.Theme) error
	SetInterval(time.Duration) error
	SetPollHistoryLimit(int) error
	ExportBackup() ([]byte, error)
	ImportBackup([]byte) error
	DiscoverFeed(string) ([]domain.FeedCandidate, error)
	ReloadLocales() ([]string, error)
	LocalesDir() string
	LogFilePath() string
	GitHubToken() string
	SetGitHubToken(string) error
	SetNotifyChannel(string) error
	SetNotifyDuration(time.Duration) error
	SetNotifyCardEnabled(bool) error
	SetNotifySoundEnabled(bool) error
	OnNotifyChange(func(card, sound bool))
	SetNotifyFullscreenMode(string) error
	SetNotifyProcessMode(string) error
	SetNotifyProcesses([]string) error
	SetLogEnabled(bool) error
	SetLogLevel(string) error
	SetProxy(string) error
	SetUpdateChannel(string) error
	CheckUpdate(channel, currentVersion string, done func(domain.UpdateInfo, error))
	CheckNow()
	CheckFeed(name string)
	CheckProgress() domain.CheckProgress
	FeedSnapshot(name string) domain.FeedSnapshot
	MarkReleaseRead(feed, id string) error
	UnmarkReleaseRead(feed, id string) error
	MarkAllReleasesRead(feed string) error
	LatestReleaseTimes() map[string]time.Time
	LastCheckedTimes() map[string]time.Time
	UnreadFeeds() map[string]bool
	FeedErrors() map[string]domain.FeedError
	OnUpdate(fn func())
}

const (
	pageSubs     = "subs"
	pageCatalog  = "catalog"
	pageSettings = "settings"
)

var intervalOptions = []string{"5m", "10m", "15m", "30m", "1h", "2h", "6h", "12h"}

// intervalOptionValue maps a stored duration back to its select option value,
// returning "" when the subscription follows the global interval.
func intervalOptionValue(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	for _, opt := range intervalOptions {
		if parsed, err := time.ParseDuration(opt); err == nil && parsed == d {
			return opt
		}
	}
	return d.String()
}

// intervalName renders a stored duration as a Chinese label. Matching the
// parsed value handles both "5m" and its reload form "5m0s".
func intervalName(v string) string {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return v
	}
	switch d {
	case 5 * time.Minute:
		return locales.IntervalOption5m()
	case 10 * time.Minute:
		return locales.IntervalOption10m()
	case 15 * time.Minute:
		return locales.IntervalOption15m()
	case 30 * time.Minute:
		return locales.IntervalOption30m()
	case time.Hour:
		return locales.IntervalOption1h()
	case 2 * time.Hour:
		return locales.IntervalOption2h()
	case 6 * time.Hour:
		return locales.IntervalOption6h()
	case 12 * time.Hour:
		return locales.IntervalOption12h()
	default:
		return v
	}
}

var (
	processChipStyle = s.Of(
		s.Gap(4), s.Align(s.Center), s.Padding(3, 6, 3, 10), s.Radius(999),
		s.NoShrink(true),
		s.Background(s.Palette.Selection),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	processChipTextStyle = s.Of(
		s.FontSize(12), s.TextColor(s.Palette.Text), s.NoWrap(true),
	)
	processChipIconBtnStyle = s.Of(
		s.Width(18), s.Height(18), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	processChipEditStyle = s.Of(
		s.Gap(4), s.Align(s.Center), s.Padding(2, 6), s.Radius(999),
		s.NoShrink(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
	)
)

// processChip is one process entry with its position in the list, used as
// the key for the reactive chip rows.
type processChip struct {
	index int
	value string
}

// processChipMaxRunes caps a process chip's label. Longer values keep their
// trailing characters, which name the executable and its extension.
const processChipMaxRunes = 24

func truncateProcessLabel(label string, maxRunes int) string {
	runes := []rune(label)
	if maxRunes <= 1 || len(runes) <= maxRunes {
		return label
	}
	return "…" + string(runes[len(runes)-maxRunes+1:])
}

var historyLimitOptions = []string{"50", "100", "200", "500"}

func historyLimitName(v string) string {
	return locales.HistoryLimitCount(v)
}

var notifyDurationOptions = []string{"3s", "5s", "10s", "15s", "30s"}

var (
	notifyRestrictionOptions = []string{config.NotifyModeOff, config.NotifyModeSound, config.NotifyModeSilent}
	repoNotifyModeOptions    = []string{"", config.NotifyModeNormal, config.NotifyModeSound, config.NotifyModeSilent}
	notifyChannelOptions     = []string{config.NotifyChannelBubble, config.NotifyChannelNative}
)

// notifyChannelValue returns the stored notification channel, defaulting to
// the self-drawn bubble deck.
func notifyChannelValue(raw string) string {
	if channel, err := config.NormalizeNotifyChannel(raw); err == nil {
		return channel
	}
	return config.NotifyChannelBubble
}

func notifyChannelName(v string) string {
	switch v {
	case config.NotifyChannelNative:
		return locales.NotifyChannelNative()
	default:
		return locales.NotifyChannelBubble()
	}
}

// notifyRestrictionValue returns the stored rule mode, defaulting to off.
func notifyRestrictionValue(raw string) string {
	if mode, err := config.NormalizeNotifyMode(raw); err == nil && mode != "" {
		return mode
	}
	return config.NotifyModeOff
}

func notifyModeName(v string) string {
	switch v {
	case config.NotifyModeSound:
		return locales.NotifyModeSoundOnly()
	case config.NotifyModeSilent:
		return locales.NotifyModeSilent()
	default:
		return locales.NotifyModeCardSound()
	}
}

func notifyRestrictionName(v string) string {
	switch v {
	case config.NotifyModeSound:
		return locales.NotifyModeSoundOnly()
	case config.NotifyModeSilent:
		return locales.NotifyModeSilent()
	default:
		return locales.NotifyRestrictionOff()
	}
}

func repoNotifyModeName(v string) string {
	if strings.TrimSpace(v) == "" {
		return locales.NotifyModeGlobal()
	}
	return notifyModeName(v)
}

// notifyDurationName renders a stored duration as a localized label. Matching
// the parsed value handles normalized forms such as "5s0ms".
func notifyDurationName(v string) string {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return v
	}
	switch d {
	case 3 * time.Second:
		return locales.NotifyDuration3s()
	case 5 * time.Second:
		return locales.NotifyDuration5s()
	case 10 * time.Second:
		return locales.NotifyDuration10s()
	case 15 * time.Second:
		return locales.NotifyDuration15s()
	case 30 * time.Second:
		return locales.NotifyDuration30s()
	default:
		return v
	}
}

var logLevelOptions = []string{
	config.LogLevelDebug, config.LogLevelInfo, config.LogLevelWarn, config.LogLevelError,
}

var themeOptions = []string{
	string(config.ThemeLight), string(config.ThemeDark), string(config.ThemeAuto),
}

func compareTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	default:
		return 0
	}
}

const (
	defaultSortField = "updated" // name | sub | updated
	defaultSortDir   = "desc"    // asc | desc
)

// sortRepos orders subscriptions with the same rules as the subscription list.
func sortRepos(list []config.RepoConfig, field, dir string, latest map[string]time.Time) []config.RepoConfig {
	out := append([]config.RepoConfig(nil), list...)
	asc := dir == "asc"
	switch field {
	case "name":
		slices.SortStableFunc(out, func(a, b config.RepoConfig) int {
			c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			if asc {
				return c
			}
			return -c
		})
	case "sub":
		slices.SortStableFunc(out, func(a, b config.RepoConfig) int {
			c := compareTime(a.UpdatedAt, b.UpdatedAt)
			if asc {
				return c
			}
			return -c
		})
	default: // updated
		slices.SortStableFunc(out, func(a, b config.RepoConfig) int {
			c := compareTime(latest[a.Name], latest[b.Name])
			if asc {
				return c
			}
			return -c
		})
	}
	return out
}

// sortOption renders one clickable choice inside the sort popover.
func sortOption(label string, selected func() bool, onClick func()) {
	ui.Row().Style(s.Of(
		sortOptionStyle,
		s.Dynamic(func() s.Attr {
			if !selected() {
				return s.Attr{}
			}
			return s.Background(s.Palette.Selection)
		}),
	)).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Text), s.NoWrap(true)))
	})
}

func themeName(v string) string {
	switch config.Theme(v) {
	case config.ThemeLight:
		return locales.ThemeLight()
	case config.ThemeDark:
		return locales.ThemeDark()
	default:
		return locales.ThemeAuto()
	}
}

func groupFilterName(v string) string {
	if strings.TrimSpace(v) == "" {
		return locales.SubsGroupAll()
	}
	return v
}

// languageName renders a language choice: the empty value follows the
// system, and any other value shows its autonym, or the tag itself when the
// language has none.
func languageName(v string) string {
	if v == "" {
		return locales.SettingsLanguageSystem()
	}
	if name := i18n.Autonym(v); name != "" {
		return name
	}
	return v
}

func logLevelName(v string) string {
	switch v {
	case config.LogLevelDebug:
		return locales.LogLevelDebug()
	case config.LogLevelWarn:
		return locales.LogLevelWarn()
	case config.LogLevelError:
		return locales.LogLevelError()
	default:
		return locales.LogLevelInfo()
	}
}

// navItem is one clickable sidebar entry. The chosen item is highlighted with
// a soft accent surface and accent foreground that follow the page signal.
func navItem(page *ui.Signal[string], id string, icon func() *ui.SVG, label string) {
	selected := func() bool { return page.Get() == id }
	accent := func() s.Color {
		if selected() {
			return s.Palette.Accent
		}
		return s.Palette.TextMuted
	}
	ui.Row().Style(s.Of(
		navItemStyle,
		s.Dynamic(func() s.Attr {
			if !selected() {
				return s.Attr{}
			}
			return s.Background(s.Palette.Selection)
		}),
	)).OnClick(func() { page.Set(id) }).Children(func() {
		ui.Icon(icon).Style(s.Size(18, 18), s.TextColor(accent))
		ui.Text(label).Style(s.Of(
			navLabelStyle,
			s.Dynamic(func() s.Attr {
				if !selected() {
					return s.Attr{}
				}
				return s.TextColor(s.Palette.Accent)
			}),
		))
	})
}

// sidebarQuickAction is a secondary sidebar action with the same geometry as
// a navigation item, without a selected state.
func sidebarQuickAction(icon func() *ui.SVG, label string, onClick func()) {
	ui.Row().Style(navItemStyle).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Size(17, 17), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.Of(navLabelStyle, s.TextColor(s.Palette.TextMuted)))
	})
}

// cardTitle draws a section heading with a small accent icon inside a card.
func cardTitle(icon func() *ui.SVG, label string) ui.Element {
	return ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
		ui.Icon(icon).Style(s.Size(16, 16), s.TextColor(s.Palette.Accent))
		ui.Text(label).Style(sectionStyle)
	})
}

// mainNav forwards a feed selection or settings request, possibly issued
// before the main view has mounted, to the mounted view.
type mainNav struct {
	mu              sync.Mutex
	open            func(string)
	openSettings    func()
	pending         string
	hasPending      bool
	pendingSettings bool
}

func (n *mainNav) request(feed string) {
	n.mu.Lock()
	open := n.open
	if open == nil {
		n.pending = feed
		n.hasPending = true
		n.mu.Unlock()
		return
	}
	n.mu.Unlock()
	open(feed)
}

func (n *mainNav) requestSettings() {
	n.mu.Lock()
	open := n.openSettings
	if open == nil {
		n.pendingSettings = true
		n.mu.Unlock()
		return
	}
	n.mu.Unlock()
	open()
}

func (n *mainNav) bind(open func(string), openSettings func()) {
	n.mu.Lock()
	n.open = open
	n.openSettings = openSettings
	pending, hasPending := n.pending, n.hasPending
	pendingSettings := n.pendingSettings
	n.pending, n.hasPending, n.pendingSettings = "", false, false
	n.mu.Unlock()
	if hasPending && open != nil {
		open(pending)
	}
	if pendingSettings && openSettings != nil {
		openSettings()
	}
}

func newMainView(ctrl Controller, cfg config.Config, nav *mainNav, win func() *mygo.Window) func() {
	return func() {
		ctx := ui.Current()
		appIcon, err := ui.DecodeBitmap(assets.WindowIcon())
		if err != nil {
			log.Println("app icon:", err)
		}
		ctx.SetThemes(appThemes())
		ctx.SetTooltipStyle(s.Of(
			s.Background(s.Palette.Surface),
			s.TextColor(s.Palette.Text),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Radius(10),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.08)}),
		))
		vibrant := ctx.Vibrancy()
		ctx.Root().Style(s.Dynamic(func() s.Attr {
			if vibrant.Get() {
				return s.Background(s.Transparent)
			}
			return s.Attr{}
		}))
		page := ui.NewSignal(pageSubs)
		pageTitle := ui.NewMemo(func() string {
			switch page.Get() {
			case pageCatalog:
				return locales.NavCatalog()
			case pageSettings:
				return locales.NavSettings()
			default:
				return locales.NavSubs()
			}
		})
		repos := ui.NewSignalFunc(cfg.Repos, func(a, b []config.RepoConfig) bool {
			return reflect.DeepEqual(a, b)
		})
		initialList := sortRepos(cfg.Repos, defaultSortField, defaultSortDir, ctrl.LatestReleaseTimes())
		initialSelected := ""
		if len(initialList) > 0 {
			initialSelected = initialList[0].Name
		}
		initialEnabled := false
		for _, r := range cfg.Repos {
			if r.Name == initialSelected {
				initialEnabled = r.Enabled
				break
			}
		}
		initialSnapshot := domain.FeedSnapshot{}
		if initialSelected != "" {
			initialSnapshot = ctrl.FeedSnapshot(initialSelected)
		}
		selected := ui.NewSignal(initialSelected)
		snapshot := ui.NewSignalFunc(initialSnapshot, func(a, b domain.FeedSnapshot) bool {
			return reflect.DeepEqual(a, b)
		})
		unreadSignals := make(map[string]*ui.Signal[bool])
		latestTimes := ui.NewSignalFunc(ctrl.LatestReleaseTimes(), func(a, b map[string]time.Time) bool {
			return reflect.DeepEqual(a, b)
		})
		lastChecked := ui.NewSignalFunc(ctrl.LastCheckedTimes(), func(a, b map[string]time.Time) bool {
			return reflect.DeepEqual(a, b)
		})
		unreadFeeds := ui.NewSignalFunc(ctrl.UnreadFeeds(), func(a, b map[string]bool) bool {
			return reflect.DeepEqual(a, b)
		})
		feedErrors := ui.NewSignalFunc(ctrl.FeedErrors(), func(a, b map[string]domain.FeedError) bool {
			return reflect.DeepEqual(a, b)
		})
		filter := ui.NewSignal("")
		groupFilter := ui.NewSignal("")
		groups := ui.NewMemoFunc(func() []string {
			seen := map[string]bool{}
			var out []string
			for _, r := range repos.Get() {
				g := strings.TrimSpace(r.Group)
				if g == "" || seen[g] {
					continue
				}
				seen[g] = true
				out = append(out, g)
			}
			slices.Sort(out)
			return out
		}, slices.Equal[[]string])
		groupOptions := ui.NewMemoFunc(func() []string {
			opts := append([]string{""}, groups.Get()...)
			if g := strings.TrimSpace(groupFilter.Get()); g != "" && !slices.Contains(groups.Get(), g) {
				opts = append(opts, g)
			}
			return opts
		}, slices.Equal[[]string])
		releaseQuery := ui.NewSignal("")
		onlyUnread := ui.NewSignal(false)
		sortField := ui.NewSignal(defaultSortField)
		sortDir := ui.NewSignal(defaultSortDir)
		sortOpen := ui.NewSignal(false)
		enabled := ui.NewSignal(initialEnabled)
		openAtLogin := ui.NewSignal(ctrl.OpenAtLogin())
		theme := ui.NewSignal(string(cfg.Theme))
		langChoice := ui.NewSignal(mygo.App.ChosenLocale())
		langOptions := func() []string {
			langs, err := ctrl.ReloadLocales()
			if err != nil {
				msg := locales.SettingsLanguageReloadFailed(err.Error())
				if ctx := ui.Current(); ctx != nil {
					ctx.Post(func() { ctx.Toast(msg) })
				}
				return append([]string{""}, mygo.App.Languages()...)
			}
			return append([]string{""}, langs...)
		}
		mygo.App.OnLocaleChanged(func(string) {
			langChoice.Set(mygo.App.ChosenLocale())
		})
		interval := ui.NewSignal(cfg.Poll.Interval.String())
		historyLimit := ui.NewSignal(strconv.Itoa(func() int {
			if cfg.Poll.HistoryLimit > 0 {
				return cfg.Poll.HistoryLimit
			}
			return config.DefaultHistoryLimit
		}()))
		tokenDraft := ui.NewSignal(ctrl.GitHubToken())
		savedToken := ui.NewSignal(ctrl.GitHubToken())
		notifyChannel := ui.NewSignal(notifyChannelValue(cfg.Notify.Channel))
		notifyDuration := ui.NewSignal(cfg.Notify.Duration.String())
		notifyCardEnabled := ui.NewSignal(cfg.Notify.CardEnabled)
		notifySoundEnabled := ui.NewSignal(cfg.Notify.SoundEnabled)
		ctrl.OnNotifyChange(func(card, sound bool) {
			ctx.Post(func() {
				notifyCardEnabled.Set(card)
				notifySoundEnabled.Set(sound)
			})
		})
		notifyFullscreenMode := ui.NewSignal(notifyRestrictionValue(cfg.Notify.FullscreenMode))
		notifyProcessMode := ui.NewSignal(notifyRestrictionValue(cfg.Notify.ProcessMode))
		notifyProcesses := ui.NewSignalFunc(append([]string(nil), cfg.Notify.Processes...), slices.Equal[[]string])
		processDraft := ui.NewSignal("")
		processEditing := ui.NewSignal("")
		processEditDraft := ui.NewSignal("")
		logEnabled := ui.NewSignal(cfg.Log.Enabled)
		logLevel := ui.NewSignal(cfg.Log.Level)
		proxyDraft := ui.NewSignal(cfg.HTTP.Proxy)
		savedProxy := ui.NewSignal(cfg.HTTP.Proxy)
		updateChannel := ui.NewSignal(updateChannelIndex(cfg.Update.Channel))
		updateStatus := ui.NewSignalFunc(updateState{}, func(a, b updateState) bool {
			return a == b
		})
		checkProgress := ui.NewSignalFunc(domain.CheckProgress{}, func(a, b domain.CheckProgress) bool {
			return reflect.DeepEqual(a, b)
		})
		checkResults := ui.NewMemoFunc(func() []domain.FeedCheckResult {
			return checkProgress.Get().Results
		}, func(a, b []domain.FeedCheckResult) bool {
			return slices.Equal(a, b)
		})
		checkOpen := ui.NewSignal(false)

		// Draft signals for the add/edit form live for the whole view.
		viewing := ui.NewSignal[*domain.Release](nil)
		formOpen := ui.NewSignal(false)
		formEdit := ui.NewSignal("") // "" means a new repo
		catalogPreset := ui.NewSignal[*catalog.Preset](nil)
		fName := ui.NewSignal("")
		fType := ui.NewSignal("github")
		fURL := ui.NewSignal("")
		fToken := ui.NewSignal("")
		fScope := ui.NewSignal(config.ReleaseScopeAll)
		fInclude := ui.NewSignal("")
		fExclude := ui.NewSignal("")
		fVersionPattern := ui.NewSignal("")
		fTestTitle := ui.NewSignal("")
		fNotifyMode := ui.NewSignal("")
		fInterval := ui.NewSignal("")
		fGroup := ui.NewSignal("")
		discoverNote := ui.NewSignal("")
		discoverResults := ui.NewSignalFunc([]domain.FeedCandidate(nil), slices.Equal[[]domain.FeedCandidate])
		discoverBusy := ui.NewSignal(false)
		discoverLast := ""
		discoverSeq := 0
		formErr := ui.NewMemo(func() string {
			name := strings.TrimSpace(fName.Get())
			if name == "" {
				return locales.FormErrNameRequired()
			}
			oldName := formEdit.Get()
			for _, r := range repos.Get() {
				if r.Name == name && r.Name != oldName {
					return locales.FormErrDuplicateName()
				}
			}
			if catalogPreset.Get() == nil && strings.TrimSpace(fURL.Get()) == "" {
				if config.IsReleasesSource(fType.Get()) {
					return locales.FormErrURLRequiredGitHub()
				}
				return locales.FormErrURLRequiredAtom()
			}
			if raw := strings.TrimSpace(fInterval.Get()); raw != "" {
				if d, err := time.ParseDuration(raw); err != nil || d <= 0 {
					return locales.FormErrIntervalInvalid()
				}
			}
			if len([]rune(strings.TrimSpace(fGroup.Get()))) > config.MaxGroupLength {
				return locales.FormErrGroupTooLong(config.MaxGroupLength)
			}
			if config.IsReleasesSource(fType.Get()) {
				filterCfg := config.FilterConfig{
					Include:        parseRuleLines(fInclude.Get()),
					Exclude:        parseRuleLines(fExclude.Get()),
					VersionPattern: strings.TrimSpace(fVersionPattern.Get()),
				}
				if err := filterCfg.Validate(); err != nil {
					return locales.FormErrFilterInvalid(err.Error())
				}
			}
			return ""
		})

		resetDiscover := func() {
			discoverSeq++
			discoverLast = ""
			discoverBusy.Set(false)
			discoverNote.Set("")
			discoverResults.Set(nil)
		}
		applyCandidate := func(c domain.FeedCandidate) {
			fType.Set(c.Type)
			fURL.Set(c.URL)
			if strings.TrimSpace(fName.Get()) == "" {
				fName.Set(candidateName(c))
			}
			discoverResults.Set(nil)
			discoverNote.Set(locales.DiscoverFilled(c.URL))
		}
		runDiscover := func(force bool) {
			raw := strings.TrimSpace(fURL.Get())
			if raw == "" {
				return
			}
			if discoverBusy.Get() && raw == discoverLast {
				return
			}
			if raw == discoverLast && !force {
				return
			}
			discoverSeq++
			seq := discoverSeq
			discoverLast = raw
			discoverBusy.Set(true)
			discoverNote.Set(locales.DiscoverProbing())
			discoverResults.Set(nil)
			go func() {
				candidates, err := ctrl.DiscoverFeed(raw)
				ctx.Post(func() {
					if seq != discoverSeq {
						return
					}
					discoverBusy.Set(false)
					if err != nil {
						discoverNote.Set(locales.DiscoverFailed(err.Error()))
						return
					}
					switch len(candidates) {
					case 0:
						discoverNote.Set(locales.DiscoverNone())
					case 1:
						applyCandidate(candidates[0])
					default:
						discoverResults.Set(candidates)
						discoverNote.Set(locales.DiscoverFound(len(candidates)))
					}
				})
			}()
		}
		discoverForm := discoverFormState{
			note:    discoverNote,
			results: discoverResults,
			onRun:   func() { runDiscover(true) },
			onAuto: func() {
				raw := strings.TrimSpace(fURL.Get())
				if raw == "" || raw == discoverLast {
					return
				}
				runDiscover(false)
			},
			onChange: func() {
				// Editing the address invalidates the previous result.
				discoverSeq++
				discoverLast = ""
				discoverBusy.Set(false)
				discoverNote.Set("")
				discoverResults.Set(nil)
			},
			onPick: applyCandidate,
		}

		syncEnabled := func() {
			name := selected.Get()
			on := false
			for _, r := range repos.Get() {
				if r.Name == name {
					on = r.Enabled
					break
				}
			}
			enabled.Set(on)
		}
		unreadSignal := func(key string) *ui.Signal[bool] {
			sig := unreadSignals[key]
			if sig == nil {
				sig = ui.NewSignal(false)
				unreadSignals[key] = sig
			}
			return sig
		}
		syncUnreadSignals := func() {
			unread := snapshot.Get().UnreadIDs
			for key, sig := range unreadSignals {
				sig.Set(unread[key])
			}
			for key := range unread {
				unreadSignal(key).Set(true)
			}
		}
		syncUnreadSignals()
		setUnreadFeed := func(name string, unread bool) {
			if name == "" {
				return
			}
			next := make(map[string]bool, len(unreadFeeds.Get())+1)
			maps.Copy(next, unreadFeeds.Get())
			if unread {
				next[name] = true
			} else {
				delete(next, name)
			}
			unreadFeeds.Set(next)
		}
		refreshSnapshot := func() {
			name := selected.Get()
			if name == "" {
				snapshot.Set(domain.FeedSnapshot{})
			} else {
				snapshot.Set(ctrl.FeedSnapshot(name))
			}
			syncUnreadSignals()
		}
		markReleaseRead := func(rel domain.Release) {
			feed := selected.Get()
			key := rel.Key()
			if feed == "" || key == "" {
				return
			}
			if err := ctrl.MarkReleaseRead(feed, key); err != nil {
				ui.Current().Toast(locales.ToastMarkReadFailed(err.Error()))
				return
			}
			if sig := unreadSignals[key]; sig != nil {
				sig.Set(false)
			}
			next := snapshot.Get()
			if !next.UnreadIDs[key] {
				return
			}
			unread := make(map[string]bool, len(next.UnreadIDs))
			maps.Copy(unread, next.UnreadIDs)
			delete(unread, key)
			next.UnreadIDs = unread
			snapshot.Set(next)
			if len(unread) == 0 {
				setUnreadFeed(feed, false)
			}
		}
		markAllRead := func() {
			feed := selected.Get()
			if feed == "" || len(snapshot.Get().UnreadIDs) == 0 {
				return
			}
			if err := ctrl.MarkAllReleasesRead(feed); err != nil {
				ui.Current().Toast(locales.ToastMarkAllReadFailed(err.Error()))
				return
			}
			for _, sig := range unreadSignals {
				sig.Set(false)
			}
			next := snapshot.Get()
			next.UnreadIDs = map[string]bool{}
			snapshot.Set(next)
			setUnreadFeed(feed, false)
			ui.Current().Toast(locales.ToastAllMarkedRead())
		}
		unmarkReleaseRead := func(rel domain.Release) {
			feed := selected.Get()
			key := rel.Key()
			if feed == "" || key == "" {
				return
			}
			if err := ctrl.UnmarkReleaseRead(feed, key); err != nil {
				ui.Current().Toast(locales.ToastMarkUnreadFailed(err.Error()))
				return
			}
			if sig := unreadSignals[key]; sig != nil {
				sig.Set(true)
			}
			next := snapshot.Get()
			if next.UnreadIDs[key] {
				return
			}
			unread := make(map[string]bool, len(next.UnreadIDs)+1)
			maps.Copy(unread, next.UnreadIDs)
			unread[key] = true
			next.UnreadIDs = unread
			snapshot.Set(next)
			setUnreadFeed(feed, true)
		}
		refresh := func() {
			next := append([]config.RepoConfig(nil), ctrl.Repos()...)
			repos.Set(next)
			name := selected.Get()
			valid := false
			for _, r := range next {
				if r.Name == name {
					valid = true
					break
				}
			}
			if !valid {
				name = ""
				if len(next) > 0 {
					name = next[0].Name
				}
				selected.Set(name)
			}
			syncEnabled()
			refreshSnapshot()
			latestTimes.Set(ctrl.LatestReleaseTimes())
			lastChecked.Set(ctrl.LastCheckedTimes())
			unreadFeeds.Set(ctrl.UnreadFeeds())
			feedErrors.Set(ctrl.FeedErrors())
			checkProgress.Set(ctrl.CheckProgress())
		}
		selectRepo := func(name string) {
			selected.Set(name)
			syncEnabled()
			refreshSnapshot()
		}
		// openFeed switches to the subscriptions page and selects feed so its
		// release data is shown in the right pane.
		openFeed := func(feed string) {
			page.Set(pageSubs)
			refresh()
			found := false
			for _, r := range repos.Get() {
				if r.Name == feed {
					found = true
					break
				}
			}
			if !found {
				return
			}
			filter.Set("")
			releaseQuery.Set("")
			selectRepo(feed)
		}
		if nav != nil {
			nav.bind(openFeed, func() { page.Set(pageSettings) })
		}
		ctrl.OnUpdate(func() {
			ctx.Post(refresh)
		})

		visible := ui.NewMemoFunc(func() []config.RepoConfig {
			list := append([]config.RepoConfig(nil), repos.Get()...)
			needle := strings.ToLower(strings.TrimSpace(filter.Get()))
			group := strings.TrimSpace(groupFilter.Get())
			if needle != "" || group != "" {
				list = slices.DeleteFunc(list, func(r config.RepoConfig) bool {
					if group != "" && strings.TrimSpace(r.Group) != group {
						return true
					}
					if needle == "" {
						return false
					}
					return !strings.Contains(strings.ToLower(r.Name), needle) &&
						!strings.Contains(strings.ToLower(r.URL), needle) &&
						!strings.Contains(strings.ToLower(typeLabel(r.Type)), needle)
				})
			}
			return sortRepos(list, sortField.Get(), sortDir.Get(), latestTimes.Get())
		}, func(a, b []config.RepoConfig) bool {
			return reflect.DeepEqual(a, b)
		})

		visibleReleases := ui.NewMemoFunc(func() []domain.Release {
			releases := snapshot.Get().Releases
			unread := snapshot.Get().UnreadIDs
			needle := strings.ToLower(strings.TrimSpace(releaseQuery.Get()))
			only := onlyUnread.Get()
			if needle == "" && !only {
				return releases
			}
			out := make([]domain.Release, 0, len(releases))
			for _, r := range releases {
				if only && !unread[r.Key()] {
					continue
				}
				if needle != "" &&
					!strings.Contains(strings.ToLower(r.Title), needle) &&
					!strings.Contains(strings.ToLower(r.Version), needle) &&
					!strings.Contains(strings.ToLower(r.Summary), needle) {
					continue
				}
				out = append(out, r)
			}
			return out
		}, func(a, b []domain.Release) bool {
			return reflect.DeepEqual(a, b)
		})

		openNew := func() {
			catalogPreset.Set(nil)
			formEdit.Set("")
			fName.Set("")
			fType.Set("github")
			fURL.Set("")
			fToken.Set("")
			fScope.Set(config.ReleaseScopeAll)
			fInclude.Set("")
			fExclude.Set("")
			fVersionPattern.Set("")
			fTestTitle.Set("")
			fNotifyMode.Set("")
			fInterval.Set("")
			fGroup.Set("")
			resetDiscover()
			formOpen.Set(true)
		}
		openEdit := func(r config.RepoConfig) {
			catalogPreset.Set(nil)
			formEdit.Set(r.Name)
			fName.Set(r.Name)
			fType.Set(r.Type)
			fURL.Set(r.URL)
			fToken.Set(r.Token)
			if r.Type == "atom" {
				fScope.Set(config.ReleaseScopeAll)
			} else {
				fScope.Set(r.EffectiveReleaseScope())
			}
			fInclude.Set(strings.Join(r.Filter.Include, "\n"))
			fExclude.Set(strings.Join(r.Filter.Exclude, "\n"))
			fVersionPattern.Set(r.Filter.VersionPattern)
			fTestTitle.Set("")
			fNotifyMode.Set(strings.TrimSpace(r.NotifyMode))
			fInterval.Set(intervalOptionValue(r.Interval.D()))
			fGroup.Set(strings.TrimSpace(r.Group))
			resetDiscover()
			formOpen.Set(true)
		}
		openCatalogForm := func(p catalog.Preset) {
			preset := p
			catalogPreset.Set(&preset)
			if existing, ok := findCatalogSubscription(repos.Get(), preset); ok {
				formEdit.Set(existing.Name)
				fName.Set(existing.Name)
				fType.Set(existing.Type)
				fURL.Set(existing.URL)
				fToken.Set(existing.Token)
				if existing.Type == "atom" {
					fScope.Set(config.ReleaseScopeAll)
				} else {
					fScope.Set(existing.EffectiveReleaseScope())
				}
				fInclude.Set(strings.Join(existing.Filter.Include, "\n"))
				fExclude.Set(strings.Join(existing.Filter.Exclude, "\n"))
				fVersionPattern.Set(existing.Filter.VersionPattern)
				fTestTitle.Set("")
				fNotifyMode.Set(strings.TrimSpace(existing.NotifyMode))
				fInterval.Set(intervalOptionValue(existing.Interval.D()))
				fGroup.Set(strings.TrimSpace(existing.Group))
			} else {
				formEdit.Set("")
				fName.Set(preset.Name)
				srcType, srcURL := "", ""
				if len(preset.Sources) > 0 {
					srcType = preset.Sources[0].Type
					srcURL = preset.Sources[0].URL
				}
				fType.Set(srcType)
				fURL.Set(srcURL)
				fToken.Set("")
				fScope.Set(config.ReleaseScopeAll)
				fInclude.Set("")
				fExclude.Set("")
				fVersionPattern.Set("")
				fTestTitle.Set("")
				fNotifyMode.Set("")
				fInterval.Set("")
				fGroup.Set("")
			}
			resetDiscover()
			formOpen.Set(true)
		}
		saveForm := func(c *ui.Context) {
			if errMsg := formErr.Get(); errMsg != "" {
				c.Toast(errMsg)
				return
			}
			preset := catalogPreset.Get()
			inCatalog := preset != nil
			r := config.RepoConfig{
				Name:       strings.TrimSpace(fName.Get()),
				Type:       fType.Get(),
				URL:        strings.TrimSpace(fURL.Get()),
				Enabled:    true,
				NotifyMode: strings.TrimSpace(fNotifyMode.Get()),
				Group:      strings.TrimSpace(fGroup.Get()),
			}
			if inCatalog {
				r.URL = catalogSourceURL(*preset, r.Type)
			}
			if raw := strings.TrimSpace(fInterval.Get()); raw != "" {
				d, err := time.ParseDuration(raw)
				if err != nil || d <= 0 {
					c.Toast(locales.FormErrIntervalInvalid())
					return
				}
				r.Interval = config.Duration(d)
			}
			oldName := formEdit.Get()
			var old config.RepoConfig
			if oldName != "" {
				for _, existing := range ctrl.Repos() {
					if existing.Name == oldName {
						old = existing
						break
					}
				}
			}
			if config.IsReleasesSource(r.Type) {
				r.ReleaseScope = fScope.Get()
				// Release scope already decides which stable/prerelease
				// releases are fetched, so title-based stable-only filtering
				// is not applied on top of it.
				if r.Type == "github" {
					r.Token = strings.TrimSpace(fToken.Get())
				} else if oldName != "" && old.Type == r.Type {
					r.Token = old.Token
				}
				// Keep fields the form does not expose, then overlay the
				// edited rules.
				r.Filter = old.Filter
				r.Filter.StableOnly = false
				r.Filter.Include = parseRuleLines(fInclude.Get())
				r.Filter.Exclude = parseRuleLines(fExclude.Get())
				r.Filter.VersionPattern = strings.TrimSpace(fVersionPattern.Get())
			} else {
				r.ReleaseScope = config.ReleaseScopeAll
				r.Filter = config.FilterConfig{}
			}
			// Editing an existing repo preserves its enabled flag; renaming
			// updates that same entry instead of adding another subscription.
			failToast := func(err error) {
				if inCatalog {
					c.Toast(locales.CatalogSubscribeFailed(err.Error()))
					return
				}
				c.Toast(locales.ToastSaveFailed(err.Error()))
			}
			if oldName != "" {
				r.Enabled = old.Enabled
				if err := ctrl.UpdateRepo(oldName, r); err != nil {
					failToast(err)
					return
				}
			} else if err := ctrl.UpsertRepo(r); err != nil {
				failToast(err)
				return
			}
			refresh()
			selectRepo(r.Name)
			formOpen.Set(false)
			if inCatalog {
				c.Toast(locales.CatalogSubscribed(r.Name))
				return
			}
			c.Toast(locales.ToastSaved())
		}

		saveToken := func() {
			token := strings.TrimSpace(tokenDraft.Get())
			if err := ctrl.SetGitHubToken(token); err != nil {
				ui.Current().Toast(locales.SettingsGitHubTokenFailed(err.Error()))
				return
			}
			tokenDraft.Set(token)
			savedToken.Set(token)
			if token == "" {
				ui.Current().Toast(locales.SettingsGitHubTokenCleared())
			} else {
				ui.Current().Toast(locales.SettingsGitHubTokenSaved())
			}
		}

		saveProxy := func() {
			raw := strings.TrimSpace(proxyDraft.Get())
			if err := ctrl.SetProxy(raw); err != nil {
				ui.Current().Toast(locales.SettingsProxyFailed(err.Error()))
				return
			}
			proxyDraft.Set(raw)
			savedProxy.Set(raw)
			if raw == "" {
				ui.Current().Toast(locales.SettingsProxyCleared())
			} else {
				ui.Current().Toast(locales.SettingsProxySaved())
			}
		}

		categories, err := catalog.Load()
		if err != nil {
			log.Println("catalog:", err)
			categories = nil
		}

		subsPage := func() {
			ui.Row().Style(pageStyle).Children(func() {
				// Left pane: subscription list.
				ui.Column().Style(subsListStyle).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6))).Children(func() {
						ui.Text(locales.NavSubs()).Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1)))
						ui.Text(func() string { return fmt.Sprintf("%d", len(repos.Get())) }).Style(badgeStyle)
						iconButton(func() *ui.SVG { return svgPlus }, locales.SubsAdd(), s.Palette.TextMuted, openNew)
						iconButton(func() *ui.SVG { return svgRefresh }, locales.NavCheckNow(), s.Palette.TextMuted, func() {
							ctrl.CheckNow()
							ui.Current().Toast(locales.ToastCheckStarted())
						})
					})
					ui.Show(func() bool { return len(repos.Get()) == 0 }, func() {
						ui.Text(locales.SubsEmpty()).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4)))
					}, func() {
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(0, 8),
							s.Radius(9),
							s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.055))),
						)).Children(func() {
							ui.Icon(func() *ui.SVG { return svgSearch }).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted))
							ui.TextInput(filter).Placeholder(locales.SubsFilterPlaceholder()).Style(s.Grow(1))
							sortBtn := iconButton(func() *ui.SVG { return svgSort }, locales.SubsSortTooltip(), s.Palette.TextMuted, func() {
								sortOpen.Set(!sortOpen.Peek())
							})
							ui.Popover(sortBtn, sortOpen, func(panel ui.Element) {
								panel.Style(s.Width(236), s.Padding(8), s.Gap(8))
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Start))).Children(func() {
									ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
										ui.Text(locales.SubsSortField()).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(2, 8)))
										sortOption(locales.SubsSortName(), func() bool { return sortField.Get() == "name" }, func() { sortField.Set("name") })
										sortOption(locales.SubsSortSubTime(), func() bool { return sortField.Get() == "sub" }, func() { sortField.Set("sub") })
										sortOption(locales.SubsSortUpdated(), func() bool { return sortField.Get() == "updated" }, func() { sortField.Set("updated") })
									})
									ui.Column().Style(s.Of(s.Width(92), s.Gap(2))).Children(func() {
										ui.Text(locales.SubsSortDir()).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(2, 8)))
										sortOption(locales.SubsSortAsc(), func() bool { return sortDir.Get() == "asc" }, func() { sortDir.Set("asc") })
										sortOption(locales.SubsSortDesc(), func() bool { return sortDir.Get() == "desc" }, func() { sortDir.Set("desc") })
									})
								})
							}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
						})
						ui.Show(func() bool { return !checkProgress.Get().StartedAt.IsZero() }, func() {
							ui.Row().Style(s.Of(
								s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(4, 8), s.Radius(8),
								s.Cursor(s.CursorPointer),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.055))),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							)).OnClick(func() { checkOpen.Set(true) }).Children(func() {
								ui.Icon(func() *ui.SVG { return svgRefresh }).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted))
								ui.Text(func() string { return checkSummaryText(checkProgress.Get()) }).Style(s.Of(
									s.FontSize(11), s.TextColor(func() s.Color {
										p := checkProgress.Get()
										if p.Running {
											return s.Palette.Accent
										}
										for _, r := range p.Results {
											if r.Status == domain.FeedCheckFailed {
												return s.Palette.Danger
											}
										}
										return s.Palette.TextMuted
									}), s.Grow(1), s.SingleLine(true),
								))
								ui.Text(locales.SubsCheckDetail()).Style(s.Of(
									s.FontSize(11), s.TextColor(s.Palette.Accent), s.NoShrink(true),
								))
							})
						})
						ui.Show(func() bool { return len(groups.Get()) > 0 }, func() {
							ui.SelectNamed(groupFilter, groupOptions, groupFilterName).Style(s.Width(s.Fill)).Label(locales.SubsGroupFilter())
						})
						ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
							ui.Text(locales.SubsNoMatch()).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4)))
						}, func() {
							ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1))).
								ScrollbarInsets(s.Pad(4, 2, 4, 0)).Children(func() {
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(0, 12, 0, 0))).Children(func() {
									ui.For(visible, func(r config.RepoConfig) string { return r.Name }, func(r config.RepoConfig) {
										repoListItem(r, selected, selectRepo, lastChecked, unreadFeeds, feedErrors)
									})
								})
							})
						})
					})
				})

				// Right pane: releases of the selected subscription.
				ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.Padding(24), s.Gap(14))).Children(func() {
					ui.Show(func() bool { return selected.Get() == "" }, func() {
						ui.Column().Style(s.Of(cardStyle, s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))).Children(func() {
							ui.Row().Style(s.Of(
								s.Width(56), s.Height(56), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
								s.Background(s.Palette.Selection),
							)).Children(func() {
								ui.Icon(func() *ui.SVG { return svgRss }).Style(s.Size(26, 26), s.TextColor(s.Palette.Accent))
							})
							ui.Text(locales.SubsEmpty()).Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
							ui.Text(locales.SubsEmptyHint()).Style(subStyle)
							ui.PrimaryButton(locales.SubsGoCatalog()).Style(primaryBtn).OnClick(func() { page.Set(pageCatalog) })
						})
					}, func() {
						currentRepo := func() config.RepoConfig {
							name := selected.Get()
							for _, r := range repos.Get() {
								if r.Name == name {
									return r
								}
							}
							return config.RepoConfig{}
						}

						ui.Row().Style(s.Of(cardStyle, s.Align(s.Center), s.Gap(14))).Children(func() {
							ui.Row().Style(s.Of(
								s.Width(42), s.Height(42), s.Radius(12), s.NoShrink(true),
								s.Align(s.Center), s.Justify(s.Center),
								s.Background(s.Palette.Selection),
							)).Children(func() {
								ui.Icon(repoIcon(currentRepo().Type)).Style(s.Size(20, 20), s.TextColor(s.Palette.Accent))
							})
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
									ui.Text(func() string { return currentRepo().Name }).Style(s.Of(
										s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text),
										s.NoWrap(true), s.FixedLineHeight(26),
									))
									ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
										ui.Text(func() string { return typeLabel(currentRepo().Type) }).Style(badgeStyle)
										ui.Show(func() bool { return feedErrors.Get()[selected.Get()].Kind != "" }, func() {
											errorBadge(feedErrors.Get()[selected.Get()])
										})
										ui.Show(func() bool { return currentRepo().Group != "" }, func() {
											ui.Text(func() string { return currentRepo().Group }).Style(badgeStyle)
										})
									})
								})
								ui.Text(func() string { return currentRepo().URL }).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
								ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Children(func() {
									ui.Icon(func() *ui.SVG { return svgClock }).Style(s.Size(12, 12), s.TextColor(s.Palette.TextMuted))
									ui.Text(func() string {
										repo := currentRepo()
										snap := snapshot.Get()
										parts := make([]string, 0, 2)
										if !repo.UpdatedAt.IsZero() {
											parts = append(parts, locales.SubsSubscribedAt(repo.UpdatedAt.Local().Format("2006-01-02")))
										}
										switch {
										case snap.Error.Kind != "":
											if snap.Error.At.IsZero() {
												parts = append(parts, locales.SubsLastCheckFailed())
											} else {
												parts = append(parts, locales.SubsLastCheckFailedAt(snap.Error.At.Local().Format("01-02 15:04")))
											}
										case snap.LastChecked.IsZero():
											parts = append(parts, locales.SubsNotChecked())
										default:
											checked := locales.SubsLastChecked(snap.LastChecked.Local().Format("01-02 15:04"))
											if snap.LastVersion != "" {
												checked += " · " + snap.LastVersion
											}
											parts = append(parts, checked)
										}
										return strings.Join(parts, " · ")
									}).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
								})
							})
							ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
								ui.Switch(enabled, "").OnChange(func() {
									if err := ctrl.SetEnabled(selected.Get(), enabled.Get()); err != nil {
										ui.Current().Toast(locales.SubsEnableFailed(err.Error()))
									}
									refresh()
								}).Label(locales.SubsEnableToggle())
								iconButton(func() *ui.SVG { return svgEdit }, locales.SubsEdit(), s.Palette.TextMuted, func() {
									openEdit(currentRepo())
								})
								iconButton(func() *ui.SVG { return svgTrash }, locales.SubsDelete(), s.Palette.Danger, func() {
									name := currentRepo().Name
									if name == "" {
										return
									}
									if err := ctrl.RemoveRepo(name); err != nil {
										ui.Current().Toast(locales.SubsDeleteFailed(err.Error()))
										return
									}
									refresh()
									ui.Current().Toast(locales.SubsDeleted(name))
								})
							})
						})

						ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(2, 2))).Children(func() {
							ui.Text(locales.ReleasesTitle()).Style(sectionStyle)
							ui.Text(func() string {
								total := len(snapshot.Get().Releases)
								visible := len(visibleReleases.Get())
								if visible == total {
									return locales.ReleasesCount(total)
								}
								return locales.ReleasesCountFiltered(visible, total)
							}).Style(badgeStyle)
							ui.Box().Style(s.Grow(1))
							ui.Button(locales.ReleasesMarkAllRead()).Style(primaryBtn).OnClick(markAllRead)
						})
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(0, 2))).Children(func() {
							ui.Row().Style(s.Of(
								s.Grow(1), s.Gap(6), s.Align(s.Center), s.Padding(0, 8), s.Height(32), s.Radius(9),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.055))),
							)).Children(func() {
								ui.Icon(func() *ui.SVG { return svgSearch }).Style(s.Size(14, 14), s.TextColor(s.Palette.TextMuted))
								ui.TextInput(releaseQuery).Placeholder(locales.ReleasesSearchPlaceholder()).Style(s.Grow(1))
							})
							ui.Switch(onlyUnread, locales.ReleasesOnlyUnread())
						})

						ui.Show(func() bool { return len(snapshot.Get().Releases) == 0 }, func() {
							ui.Column().Style(s.Of(cardStyle, s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))).Children(func() {
								ui.Row().Style(s.Of(
									s.Width(48), s.Height(48), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
									s.Background(s.Palette.Selection),
								)).Children(func() {
									ui.Icon(func() *ui.SVG { return svgBell }).Style(s.Size(22, 22), s.TextColor(s.Palette.Accent))
								})
								ui.Text(locales.ReleasesEmpty()).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))
								ui.Text(func() string {
									if snapshot.Get().LastChecked.IsZero() {
										return locales.ReleasesEmptyFirst()
									}
									return locales.ReleasesEmptyOther()
								}).Style(subStyle)
								ui.Button(locales.NavCheckNow()).Style(primaryBtn).OnClick(func() {
									name := currentRepo().Name
									if name == "" {
										return
									}
									ctrl.CheckFeed(name)
									ui.Current().Toast(locales.ToastCheckStarted())
								})
							})
						}, func() {
							ui.Show(func() bool { return len(visibleReleases.Get()) == 0 }, func() {
								ui.Column().Style(s.Of(cardStyle, s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
									ui.Text(func() string {
										if onlyUnread.Get() {
											return locales.ReleasesNoUnread()
										}
										return locales.ReleasesNoMatch()
									}).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))
									ui.Text(func() string {
										if onlyUnread.Get() {
											return locales.ReleasesNoUnreadHint()
										}
										return locales.ReleasesNoMatchHint()
									}).Style(subStyle)
								})
							}, func() {
								ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1))).
									ScrollbarInsets(s.Pad(6, 2, 6, 0)).Children(func() {
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(0, 12, 8, 0))).Children(func() {
										ui.For(visibleReleases, func(r domain.Release) string {
											return r.Key()
										}, func(r domain.Release) {
											releaseRow(r, unreadSignal(r.Key()), viewing, markReleaseRead, unmarkReleaseRead)
										})
									})
								})
							})
						})
					})
				})
			})
		}

		indexOfProcess := func(list []string, value string) int {
			for i, p := range list {
				if p == value {
					return i
				}
			}
			return -1
		}
		indexOfProcessFold := func(list []string, value string) int {
			for i, p := range list {
				if strings.EqualFold(p, value) {
					return i
				}
			}
			return -1
		}
		applyProcesses := func(next []string) bool {
			if err := ctrl.SetNotifyProcesses(next); err != nil {
				ui.Current().Toast(locales.SettingsProcessSaveFailed(err.Error()))
				return false
			}
			notifyProcesses.Set(next)
			return true
		}
		addProcess := func() {
			entry := strings.TrimSpace(processDraft.Get())
			if entry == "" {
				return
			}
			list := notifyProcesses.Get()
			if indexOfProcessFold(list, entry) >= 0 {
				processDraft.Set("")
				ui.Current().Toast(locales.SettingsProcessDuplicate())
				return
			}
			if !applyProcesses(append(append([]string(nil), list...), entry)) {
				return
			}
			processDraft.Set("")
		}
		startEditProcess := func(value string) {
			processEditing.Set(value)
			processEditDraft.Set(value)
		}
		cancelEditProcess := func() {
			processEditing.Set("")
			processEditDraft.Set("")
		}
		commitEditProcess := func() {
			current := processEditing.Get()
			if current == "" {
				return
			}
			list := notifyProcesses.Get()
			idx := indexOfProcess(list, current)
			if idx < 0 {
				cancelEditProcess()
				return
			}
			entry := strings.TrimSpace(processEditDraft.Get())
			if entry == "" {
				ui.Current().Toast(locales.SettingsProcessEmptyInput())
				return
			}
			if entry == current {
				cancelEditProcess()
				return
			}
			if other := indexOfProcessFold(list, entry); other >= 0 && other != idx {
				ui.Current().Toast(locales.SettingsProcessDuplicate())
				return
			}
			next := append([]string(nil), list...)
			next[idx] = entry
			if !applyProcesses(next) {
				return
			}
			cancelEditProcess()
		}
		removeProcess := func(value string) {
			list := notifyProcesses.Get()
			idx := indexOfProcess(list, value)
			if idx < 0 {
				return
			}
			next := append(append([]string(nil), list[:idx]...), list[idx+1:]...)
			if !applyProcesses(next) {
				return
			}
			if processEditing.Get() == value {
				cancelEditProcess()
			}
		}
		processChips := ui.NewMemoFunc(func() []processChip {
			list := notifyProcesses.Get()
			out := make([]processChip, len(list))
			for i, p := range list {
				out[i] = processChip{index: i, value: p}
			}
			return out
		}, func(a, b []processChip) bool {
			return slices.Equal(a, b)
		})

		settingsPage := func() {
			ui.ScrollView().Style(pageStyle).ScrollbarInsets(s.Pad(8, 2, 8, 0)).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					ui.Text(locales.NavSettings()).Style(headlineStyle)
					ui.Text(locales.SettingsSubhead()).Style(subStyle)

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgSettings }, locales.SettingsCardGeneral())
						settingRow(locales.SettingsThemeTitle(), locales.SettingsThemeSubtitle(), func() {
							ui.SelectNamed(theme, themeOptions, themeName).Style(settingsSelectStyle).Label(locales.SettingsThemeLabel()).OnChange(func() {
								if err := ctrl.SetTheme(config.Theme(theme.Get())); err != nil {
									ui.Current().Toast(locales.SettingsThemeFailed(err.Error()))
								}
							})
						})
						settingRow(locales.SettingsLanguageTitle(), locales.SettingsLanguageSubtitle(), func() {
							ui.SelectNamed(langChoice, langOptions, languageName).Style(settingsSelectStyle).Label(locales.SettingsLanguageTitle()).OnChange(func() {
								mygo.App.SetLocale(langChoice.Get())
							})
						}, func() string {
							if dir := ctrl.LocalesDir(); dir != "" {
								return locales.SettingsLanguageDir(dir)
							}
							return ""
						})
						settingRow(locales.SettingsIntervalTitle(), locales.SettingsIntervalSubtitle(), func() {
							ui.SelectNamed(interval, intervalOptions, intervalName).Style(settingsSelectStyle).Label(locales.SettingsIntervalLabel()).OnChange(func() {
								d, err := time.ParseDuration(interval.Get())
								if err != nil {
									return
								}
								if err := ctrl.SetInterval(d); err != nil {
									ui.Current().Toast(locales.SettingsIntervalFailed(err.Error()))
								}
							})
						})
						settingRow(locales.SettingsHistoryTitle(), locales.SettingsHistorySubtitle(), func() {
							ui.SelectNamed(historyLimit, historyLimitOptions, historyLimitName).Style(settingsSelectStyle).Label(locales.SettingsHistoryLabel()).OnChange(func() {
								n, err := strconv.Atoi(historyLimit.Get())
								if err != nil {
									return
								}
								if err := ctrl.SetPollHistoryLimit(n); err != nil {
									ui.Current().Toast(locales.SettingsHistoryFailed(err.Error()))
								}
							})
						})
						settingRow(locales.SettingsAutoStartTitle(), locales.SettingsAutoStartSubtitle(), func() {
							ui.Switch(openAtLogin, "").OnChange(func() {
								if err := ctrl.SetOpenAtLogin(openAtLogin.Get()); err != nil {
									openAtLogin.Set(ctrl.OpenAtLogin())
									ui.Current().Toast(locales.SettingsAutoStartFailed(err.Error()))
								}
							}).Label(locales.SettingsAutoStartLabel())
						})
					})

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgBell }, locales.SettingsCardNotify())
						settingRow(locales.SettingsNotifyChannelTitle(), locales.SettingsNotifyChannelSubtitle(), func() {
							ui.SelectNamed(notifyChannel, notifyChannelOptions, notifyChannelName).Style(settingsSelectStyle).Label(locales.SettingsNotifyChannelLabel()).OnChange(func() {
								if err := ctrl.SetNotifyChannel(notifyChannel.Get()); err != nil {
									ui.Current().Toast(locales.SettingsNotifyChannelFailed(err.Error()))
								}
							})
						})
						settingRow(locales.SettingsNotifyCardTitle(), locales.SettingsNotifyCardSubtitle(), func() {
							ui.Switch(notifyCardEnabled, "").OnChange(func() {
								enabled := notifyCardEnabled.Get()
								if err := ctrl.SetNotifyCardEnabled(enabled); err != nil {
									notifyCardEnabled.Set(!enabled)
									ui.Current().Toast(locales.SettingsNotifyCardFailed(err.Error()))
								}
							}).Label(locales.SettingsNotifyCardLabel())
						})
						ui.Show(func() bool { return notifyChannel.Get() != config.NotifyChannelNative }, func() {
							settingRow(locales.SettingsNotifyDurationTitle(), locales.SettingsNotifyDurationSubtitle(), func() {
								ui.SelectNamed(notifyDuration, notifyDurationOptions, notifyDurationName).Style(settingsSelectStyle).Label(locales.SettingsNotifyDurationLabel()).OnChange(func() {
									d, err := time.ParseDuration(notifyDuration.Get())
									if err != nil {
										return
									}
									if err := ctrl.SetNotifyDuration(d); err != nil {
										ui.Current().Toast(locales.SettingsNotifyDurationFailed(err.Error()))
									}
								})
							})
						})
						settingRow(locales.SettingsNotifySoundTitle(), locales.SettingsNotifySoundSubtitle(), func() {
							ui.Switch(notifySoundEnabled, "").OnChange(func() {
								enabled := notifySoundEnabled.Get()
								if err := ctrl.SetNotifySoundEnabled(enabled); err != nil {
									notifySoundEnabled.Set(!enabled)
									ui.Current().Toast(locales.SettingsNotifySoundFailed(err.Error()))
								}
							}).Label(locales.SettingsNotifySoundLabel())
						})
					})

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgBell }, locales.SettingsCardRules())
						settingRow(locales.SettingsFullscreenTitle(), locales.SettingsFullscreenSubtitle(), func() {
							ui.SelectNamed(notifyFullscreenMode, notifyRestrictionOptions, notifyRestrictionName).Style(settingsSelectStyle).Label(locales.SettingsFullscreenLabel()).OnChange(func() {
								if err := ctrl.SetNotifyFullscreenMode(notifyFullscreenMode.Get()); err != nil {
									ui.Current().Toast(locales.SettingsFullscreenFailed(err.Error()))
								}
							})
						})
						settingRow(locales.SettingsProcessModeTitle(), locales.SettingsProcessModeSubtitle(), func() {
							ui.SelectNamed(notifyProcessMode, notifyRestrictionOptions, notifyRestrictionName).Style(settingsSelectStyle).Label(locales.SettingsProcessModeLabel()).OnChange(func() {
								if err := ctrl.SetNotifyProcessMode(notifyProcessMode.Get()); err != nil {
									ui.Current().Toast(locales.SettingsProcessModeFailed(err.Error()))
								}
							})
						})
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							ui.Text(locales.SettingsProcessListTitle()).Style(s.Of(
								s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text),
							))
							ui.Text(locales.SettingsProcessListSubtitle()).Style(subStyle)
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
								input := ui.TextInput(processDraft).
									Placeholder(locales.SettingsProcessPlaceholder()).
									OnSubmit(addProcess)
								input.Label(locales.SettingsProcessAddLabel())
								input.Style(s.Grow(1))
								ui.Button(locales.SettingsProcessAddButton()).Style(primaryBtn).OnClick(addProcess)
							})
							ui.Show(func() bool { return len(notifyProcesses.Get()) == 0 }, func() {
								ui.Text(locales.SettingsProcessEmpty()).Style(subStyle)
							}, func() {
								ui.Row().Style(s.Of(
									s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true),
								)).Children(func() {
									ui.For(processChips, func(c processChip) string {
										return fmt.Sprintf("%d:%s", c.index, c.value)
									}, func(c processChip) {
										p := c.value
										ui.Show(func() bool { return processEditing.Get() == p }, func() {
											ui.Row().Style(processChipEditStyle).Children(func() {
												input := ui.TextInput(processEditDraft).OnSubmit(commitEditProcess)
												input.Label(locales.SettingsProcessEditLabel())
												input.Style(s.Width(200))
												ui.Row().Style(processChipIconBtnStyle).Tooltip(locales.CommonSave()).
													OnClick(commitEditProcess).Children(func() {
													ui.Icon(func() *ui.SVG { return svgCheck }).Style(s.Size(13, 13), s.TextColor(s.Palette.Accent))
												})
												ui.Row().Style(processChipIconBtnStyle).Tooltip(locales.CommonCancel()).
													OnClick(cancelEditProcess).Children(func() {
													ui.Icon(func() *ui.SVG { return svgWinClose }).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted))
												})
											})
										}, func() {
											ui.Row().Style(processChipStyle).Children(func() {
												ui.Text(truncateProcessLabel(p, processChipMaxRunes)).Style(processChipTextStyle).
													Tooltip(p).
													TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6})
												ui.Row().Style(processChipIconBtnStyle).Tooltip(locales.CommonEdit()).
													OnClick(func() { startEditProcess(p) }).Children(func() {
													ui.Icon(func() *ui.SVG { return svgEdit }).Style(s.Size(12, 12), s.TextColor(s.Palette.TextMuted))
												})
												ui.Row().Style(processChipIconBtnStyle).Tooltip(locales.CommonDelete()).
													OnClick(func() { removeProcess(p) }).Children(func() {
													ui.Icon(func() *ui.SVG { return svgTrash }).Style(s.Size(12, 12), s.TextColor(s.Palette.Danger))
												})
											})
										})
									})
								})
							})
						})
					})

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgInfo }, locales.SettingsCardLog())
						settingRow(locales.SettingsLogTitle(), locales.SettingsLogSubtitle(), func() {
							ui.Switch(logEnabled, "").OnChange(func() {
								if err := ctrl.SetLogEnabled(logEnabled.Get()); err != nil {
									logEnabled.Set(!logEnabled.Get())
									ui.Current().Toast(locales.SettingsLogFailed(err.Error()))
								}
							}).Label(locales.SettingsLogLabel())
						})
						settingRow(locales.SettingsLogLevelTitle(), locales.SettingsLogLevelSubtitle(), func() {
							ui.SelectNamed(logLevel, logLevelOptions, logLevelName).Style(settingsSelectStyle).Label(locales.SettingsLogLevelLabel()).OnChange(func() {
								if err := ctrl.SetLogLevel(logLevel.Get()); err != nil {
									ui.Current().Toast(locales.SettingsLogLevelFailed(err.Error()))
								}
							})
						}, func() string {
							return locales.SettingsLogArchivesNote()
						})
						settingRow(locales.SettingsLogViewTitle(), locales.SettingsLogViewSubtitle(), func() {
							ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
								ui.Button(locales.SettingsLogOpenButton()).Style(primaryBtn).OnClick(func() {
									OpenLogWindow(ctrl.LogFilePath())
								})
								ui.Button(locales.SettingsLogLocateButton()).Style(primaryBtn).OnClick(func() {
									if err := LocateLogFile(ctrl.LogFilePath()); err != nil {
										ui.Current().Toast(locales.SettingsLogLocateFailed(err.Error()))
									}
								})
							})
						})
					})

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgExternal }, locales.SettingsCardProxy())
						settingRow(locales.SettingsProxyTitle(), locales.SettingsProxySubtitle(), func() {
							ui.Row().Style(settingsInputRowStyle).Children(func() {
								input := ui.TextInput(proxyDraft).Placeholder(locales.SettingsProxyLabel()).OnSubmit(saveProxy)
								input.Label(locales.SettingsProxyLabel())
								input.Style(s.Grow(1))
								ui.Button(locales.CommonSave()).Style(primaryBtn).OnClick(saveProxy)
							})
						}, func() string {
							if savedProxy.Get() == "" {
								return locales.SettingsProxyUnset()
							}
							return locales.SettingsProxyUsing(savedProxy.Get())
						})
					})

					ui.Column().Style(cardStyle).Children(func() {
						cardTitle(func() *ui.SVG { return svgGithub }, locales.SettingsCardGitHub())
						settingRow(locales.SettingsGitHubTokenTitle(), locales.SettingsGitHubTokenSubtitle(), func() {
							ui.Row().Style(settingsInputRowStyle).Children(func() {
								input := ui.TextInput(tokenDraft).Placeholder(locales.SettingsGitHubTokenPlaceholder()).Password(true).OnSubmit(saveToken)
								input.Label(locales.SettingsGitHubTokenLabel())
								input.Style(s.Grow(1))
								ui.Button(locales.CommonSave()).Style(primaryBtn).OnClick(saveToken)
							})
						}, func() string {
							if savedToken.Get() == "" {
								return locales.SettingsGitHubTokenUnset()
							}
							return locales.SettingsGitHubTokenSet()
						})
					})

					backupCard(win, ctrl, ctx)

					aboutCard(ctrl, ctx, updateChannel, updateStatus)
				})
			})
		}

		ui.Column().Style(rootStyle).Children(func() {
			customTitleBar(win, pageTitle.Get, appIcon)
			ui.Row().Style(s.Of(s.Grow(1), s.Height(s.Fill))).Children(func() {
				// Sidebar: brand, navigation and quick actions.
				ui.Column().Style(sidebarStyle).Children(func() {
					ui.Row().Style(sidebarBrandStyle).Children(func() {
						ui.Image(appIcon).Style(s.Size(34, 34), s.NoShrink(true))
						ui.Column().Style(s.Gap(1)).Children(func() {
							ui.Text("FeedWatch").Style(s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
							ui.Text(locales.AppTagline()).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
						})
					})
					ui.Text(locales.NavSection()).Style(navSectionStyle)
					navItem(page, pageSubs, func() *ui.SVG { return svgSubs }, locales.NavSubs())
					navItem(page, pageCatalog, func() *ui.SVG { return svgCatalog }, locales.NavCatalog())
					ui.Box().Style(s.Grow(1))
					ui.Text(locales.NavQuickActions()).Style(navSectionStyle)
					sidebarQuickAction(func() *ui.SVG { return svgRefresh }, locales.NavCheckNow(), func() {
						ctrl.CheckNow()
						ui.Current().Toast(locales.ToastCheckStarted())
					})
					navItem(page, pageSettings, func() *ui.SVG { return svgSettings }, locales.NavSettings())
				})
				ui.Row().Style(s.Of(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border)))

				// Content region
				ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill))).Children(func() {
					ui.Show(func() bool { return page.Get() == pageSubs }, subsPage)
					ui.Show(func() bool { return page.Get() == pageCatalog }, func() {
						ui.ScrollView().Style(pageStyle).ScrollbarInsets(s.Pad(8, 2, 8, 0)).Children(func() {
							catalogView(repos, categories, openCatalogForm)
						})
					})
					ui.Show(func() bool { return page.Get() == pageSettings }, settingsPage)
				})
			})
		})

		// Add/edit subscription dialog.
		ui.Dialog(formOpen, func(panel ui.Element) {
			panel.Style(s.Width(460), s.Radius(16))
			repoForm(formOpen, formEdit, catalogPreset, fName, fType, fURL, fToken, fScope, fInclude, fExclude, fVersionPattern, fTestTitle, fNotifyMode, fInterval, fGroup, formErr, groups, discoverForm, saveForm)
		})

		checkProgressDialog(checkOpen, checkProgress, checkResults)

		// Release message dialog.
		ui.DialogFor(viewing, func(rel *domain.Release, panel ui.Element) {
			panel.Style(s.Width(560), s.Gap(14), s.Radius(16))
			title := rel.Title
			if title == "" {
				title = rel.Version
			}
			if title == "" {
				title = rel.ID
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Text(title).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1)))
				if rel.Version != "" && rel.Version != title {
					ui.Text(rel.Version).Style(badgeStyle)
				}
			})
			if t := rel.EffectiveTime(); !t.IsZero() {
				ui.Text(locales.ReleasePublishedAt(t.Local().Format("2006-01-02 15:04"))).Style(s.Of(
					s.FontSize(12), s.TextColor(s.Palette.TextMuted),
				))
			}
			message := rel.Message
			if strings.TrimSpace(message) == "" {
				message = rel.Summary
			}
			if strings.TrimSpace(message) == "" {
				message = locales.ReleaseNoNotes()
			}
			ui.ScrollView().Style(s.Of(
				s.Width(s.Fill), s.MaxHeight(360),
				s.Padding(14, 16), s.Radius(12),
				s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.025), s.RGBA(255, 255, 255, 0.035))),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ui.Text(message).Style(s.Of(
						s.FontSize(13), s.TextColor(s.Palette.Text), s.LineHeight(1.5),
					)).Selectable()
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
				if rel.URL != "" {
					ui.Button(locales.ReleaseOpenLink()).Style(primaryBtn).OnClick(func() { ui.Current().OpenURL(rel.URL) })
				}
				ui.PrimaryButton(locales.CommonClose()).Style(primaryBtn).OnClick(func() { viewing.Set(nil) })
			})
		})
	}
}

// MainWindow wraps the main window with navigation actions exposed to other
// windows, such as notification cards.
type MainWindow struct {
	*mygo.Window
	nav *mainNav
}

// NewMainWindow creates the application's main window.
func NewMainWindow(ctrl Controller, cfg config.Config) *MainWindow {
	nav := &mainNav{}
	// The view runs once NewWindow returns; pass a getter so the title bar
	// controls reach the live window instead of the nil value captured here.
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "FeedWatch",
		Width:             1060,
		Height:            700,
		MinWidth:          820,
		MinHeight:         560,
		StateKey:          "main",
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		AutoHideMenuBar:   true,
		Vibrancy:          mygo.VibrancySidebar,
		Content:           ui.View(newMainView(ctrl, cfg, nav, func() *mygo.Window { return win })),
	})
	if err := win.SetIcon(assets.WindowIcon()); err != nil {
		log.Println("window icon:", err)
	}
	return &MainWindow{Window: win, nav: nav}
}

// SelectFeed switches the main view to "my subscriptions" and selects feed,
// showing its release data in the right pane.
func (m *MainWindow) SelectFeed(feed string) {
	if m == nil || m.nav == nil {
		return
	}
	m.nav.request(feed)
}

// ShowSettings switches the main view to "settings".
func (m *MainWindow) ShowSettings() {
	if m == nil || m.nav == nil {
		return
	}
	m.nav.requestSettings()
}

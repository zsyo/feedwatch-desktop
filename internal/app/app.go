// Package app wires configuration, sources, the watcher and the desktop
// notifier together, and implements the ui.Controller interface.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/internal/filter"
	"feedwatch/internal/localepack"
	"feedwatch/internal/logging"
	"feedwatch/internal/notifier"
	"feedwatch/internal/sound"
	"feedwatch/internal/source"
	"feedwatch/internal/source/atom"
	"feedwatch/internal/source/forge"
	"feedwatch/internal/source/github"
	"feedwatch/internal/storage"
	"feedwatch/internal/store"
	"feedwatch/internal/watcher"
	"feedwatch/resources/locales"
)

// App owns the running watcher and the application configuration.
type App struct {
	mu             sync.RWMutex
	st             *storage.Store
	cfg            config.Config
	show           notifier.ShowFunc
	nativeShow     notifier.ShowFunc
	notifySound    *sound.Notification
	onUpdate       func()
	onUnreadChange func()
	onNotifyChange func(card, sound bool)
	log            *slog.Logger
	logFile        *logging.Logger

	cancel context.CancelFunc
	runID  uint64
	// pollMu is shared by the periodic watcher and every CheckNow watcher so
	// overlapping triggers skip instead of sending duplicate notifications.
	pollMu sync.Mutex

	// check tracks the running or most recent check cycle for the UI.
	check checkState

	// locales holds the external language files loaded at run time.
	locales *localepack.Pack

	// Detection cache for the notification process and fullscreen rules.
	notifyDetectMu       sync.Mutex
	notifyProcessAt      time.Time
	notifyFullscreenAt   time.Time
	notifyProcessRunning bool
	notifyFullscreen     bool
}

// New builds an App. show is the bubble callback supplied by the UI layer.
// Configuration is loaded from the SQLite store, falling back to defaults on
// a fresh database.
func New(st *storage.Store, show notifier.ShowFunc, log *slog.Logger) (*App, error) {
	if log == nil {
		log = slog.Default()
	}
	cfg, err := st.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("app: load config: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	configChanged := false
	for i := range cfg.Repos {
		r := &cfg.Repos[i]
		if r.Type != "atom" || !needsAtomFullFetchInvalidation(*r) {
			continue
		}
		if err := st.InvalidateFeed(ctx, r.Name); err != nil {
			return nil, fmt.Errorf("app: invalidate legacy atom cache %q: %w", r.Name, err)
		}
		r.ReleaseScope = config.ReleaseScopeAll
		r.Filter = config.FilterConfig{}
		configChanged = true
		log.Info("invalidated legacy atom filter cache", "feed", r.Name)
	}
	if configChanged {
		if err := st.SaveConfig(cfg); err != nil {
			return nil, fmt.Errorf("app: save normalized atom config: %w", err)
		}
	}
	notifySound, err := sound.NewNotification()
	if err != nil {
		return nil, fmt.Errorf("app: load notification sound: %w", err)
	}
	return &App{
		st:          st,
		cfg:         cfg,
		show:        show,
		notifySound: notifySound,
		log:         log,
	}, nil
}

// needsAtomFullFetchInvalidation reports whether an Atom subscription still
// carries filter settings from before Atom was switched to full fetch. Those
// validators must be cleared once so the next poll refills the release list.
func needsAtomFullFetchInvalidation(r config.RepoConfig) bool {
	if r.ReleaseScope != "" && r.ReleaseScope != config.ReleaseScopeAll {
		return true
	}
	return r.Filter.StableOnly || r.Filter.VersionPattern != "" ||
		len(r.Filter.Include) > 0 || len(r.Filter.Exclude) > 0
}

// SetShow installs the bubble presentation callback. It must be called before
// Start so the watcher's notifier picks it up.
func (a *App) SetShow(show notifier.ShowFunc) {
	a.mu.Lock()
	a.show = show
	a.mu.Unlock()
}

// SetNativeShow installs the system notification presentation callback. It
// must be called before Start so the watcher's notifier picks it up.
func (a *App) SetNativeShow(show notifier.ShowFunc) {
	a.mu.Lock()
	a.nativeShow = show
	a.mu.Unlock()
}

// notificationShow returns the callback the watcher's notifier presents with,
// or nil when neither presentation channel is installed.
func (a *App) notificationShow() notifier.ShowFunc {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.show == nil && a.nativeShow == nil {
		return nil
	}
	return a.dispatchNotify
}

// SetLogManager installs the file log manager so settings changes can
// reconfigure it without restarting the watcher.
func (a *App) SetLogManager(logger *logging.Logger) {
	a.mu.Lock()
	a.logFile = logger
	cfg := a.cfg
	a.mu.Unlock()
	if logger != nil {
		logger.Reconfigure(cfg.Log.Enabled, cfg.Log.Level)
	}
}

// Start applies the configured theme source and starts the polling loop.
func (a *App) Start() {
	cfg := a.Config()
	ApplyTheme(cfg.Theme)
	a.log.Info("app started",
		"repos", len(cfg.Repos),
		"interval", cfg.Poll.Interval.String(),
		"log_enabled", cfg.Log.Enabled,
		"log_level", cfg.Log.Level,
	)
	a.restartWatcher()
}

// Stop cancels the polling loop.
func (a *App) Stop() {
	a.log.Info("app stopping")
	a.mu.Lock()
	cancel := a.cancel
	a.cancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Config returns a snapshot of the current configuration.
func (a *App) Config() config.Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

// Repos implements ui.Controller.
func (a *App) Repos() []config.RepoConfig {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]config.RepoConfig(nil), a.cfg.Repos...)
}

// OnUpdate installs a callback that runs after every watcher cycle, so the
// UI can refresh release data. It is called from the watcher goroutine.
func (a *App) OnUpdate(fn func()) {
	a.mu.Lock()
	a.onUpdate = fn
	a.mu.Unlock()
}

// OnUnreadChange installs a callback that runs after persisted read state
// changes, including watcher cycles and mark-read actions.
func (a *App) OnUnreadChange(fn func()) {
	a.mu.Lock()
	a.onUnreadChange = fn
	a.mu.Unlock()
}

// OnNotifyChange installs a callback that runs after the global card or sound
// notification switches change, so Settings and the tray stay in sync.
func (a *App) OnNotifyChange(fn func(card, sound bool)) {
	a.mu.Lock()
	a.onNotifyChange = fn
	a.mu.Unlock()
}

func (a *App) notifyNotifyChange() {
	a.mu.RLock()
	fn := a.onNotifyChange
	cfg := a.cfg.Notify
	a.mu.RUnlock()
	if fn != nil {
		fn(cfg.CardEnabled, cfg.SoundEnabled)
	}
}

func (a *App) notifyUpdate() {
	a.mu.RLock()
	fn := a.onUpdate
	a.mu.RUnlock()
	if fn != nil {
		fn()
	}
	a.notifyUnreadChange()
}

func (a *App) notifyUnreadChange() {
	a.mu.RLock()
	fn := a.onUnreadChange
	a.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// FeedSnapshot returns the stored poll state and latest releases of one feed.
func (a *App) FeedSnapshot(name string) domain.FeedSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			a.log.Error("load feed snapshot", "feed", name, "err", err)
		}
		return domain.FeedSnapshot{}
	}
	fs := state.Feeds[name]
	if fs == nil {
		return domain.FeedSnapshot{}
	}
	unread := unreadReleaseIDs(fs)
	return domain.FeedSnapshot{
		LastChecked: fs.LastChecked,
		LastVersion: fs.LastVersion,
		Releases:    append([]domain.Release(nil), fs.Releases...),
		UnreadIDs:   unread,
		Error:       feedErrorFor(fs),
	}
}

func feedErrorFor(fs *domain.FeedState) domain.FeedError {
	if fs == nil {
		return domain.FeedError{}
	}
	kind := fs.ErrorKind
	if kind == "" {
		kind = domain.FeedErrorKindForStatus(fs.UnavailableCode)
	}
	return domain.FeedError{Kind: kind, At: fs.ErrorAt}
}

// UnreadFeeds reports which feeds currently have at least one unread release.
func (a *App) UnreadFeeds() map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			a.log.Error("load unread feeds", "err", err)
		}
		return nil
	}
	return unreadFeedsFromState(state)
}

// HasUnread reports whether any feed currently has an unread release.
func (a *App) HasUnread() bool { return len(a.UnreadFeeds()) > 0 }

func unreadFeedsFromState(state domain.SeenState) map[string]bool {
	out := make(map[string]bool, len(state.Feeds))
	for name, fs := range state.Feeds {
		if len(unreadReleaseIDs(fs)) > 0 {
			out[name] = true
		}
	}
	return out
}

func unreadReleaseIDs(fs *domain.FeedState) map[string]bool {
	unread := make(map[string]bool)
	if fs == nil {
		return unread
	}
	for _, r := range fs.Releases {
		key := r.Key()
		if key == "" {
			continue
		}
		if _, read := fs.ReadIDs[key]; !read {
			unread[key] = true
		}
	}
	return unread
}

// MarkReleaseRead implements ui.Controller. It records one release as read
// without touching the watcher's state snapshot.
func (a *App) MarkReleaseRead(feed, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.st.MarkReleaseRead(ctx, feed, id); err != nil {
		a.log.Error("mark release read", "feed", feed, "id", id, "err", err)
		return err
	}
	a.notifyUnreadChange()
	return nil
}

// UnmarkReleaseRead implements ui.Controller. It clears the read mark of one
// release so it shows as unread again.
func (a *App) UnmarkReleaseRead(feed, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.st.UnmarkReleaseRead(ctx, feed, id); err != nil {
		a.log.Error("unmark release read", "feed", feed, "id", id, "err", err)
		return err
	}
	a.notifyUnreadChange()
	return nil
}

// MarkNotificationRead marks the release opened from a notification card as
// read. The URL identifies the opened release inside the feed's stored
// releases, matching the card's behavior of opening the newest release when
// several versions arrive together.
func (a *App) MarkNotificationRead(feed, url string) error {
	feed = strings.TrimSpace(feed)
	url = strings.TrimSpace(url)
	if feed == "" || url == "" {
		return nil
	}
	key := ""
	for _, r := range a.FeedSnapshot(feed).Releases {
		if r.URL != "" && strings.EqualFold(r.URL, url) {
			key = r.Key()
			break
		}
	}
	if key == "" {
		key = url
	}
	if err := a.MarkReleaseRead(feed, key); err != nil {
		return err
	}
	a.notifyUpdate()
	return nil
}

// MarkAllReleasesRead implements ui.Controller. It records every release
// currently displayed for the feed as read.
func (a *App) MarkAllReleasesRead(feed string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.st.MarkAllReleasesRead(ctx, feed); err != nil {
		a.log.Error("mark all releases read", "feed", feed, "err", err)
		return err
	}
	a.notifyUnreadChange()
	return nil
}

// LatestReleaseTimes returns each feed's newest release publish time, used
// for sorting subscriptions by their last update.
func (a *App) LatestReleaseTimes() map[string]time.Time {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			a.log.Error("load latest release times", "err", err)
		}
		return nil
	}
	out := make(map[string]time.Time, len(state.Feeds))
	for name, fs := range state.Feeds {
		var latest time.Time
		for _, r := range fs.Releases {
			if t := r.EffectiveTime(); t.After(latest) {
				latest = t
			}
		}
		if !latest.IsZero() {
			out[name] = latest
		}
	}
	return out
}

// LastCheckedTimes returns when each feed was last checked successfully.
func (a *App) LastCheckedTimes() map[string]time.Time {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			a.log.Error("load last checked times", "err", err)
		}
		return nil
	}
	out := make(map[string]time.Time, len(state.Feeds))
	for name, fs := range state.Feeds {
		if !fs.LastChecked.IsZero() {
			out[name] = fs.LastChecked
		}
	}
	return out
}

// FeedErrors returns the current fetch error of each feed, used by the UI to
// show error badges and the latest failure time.
func (a *App) FeedErrors() map[string]domain.FeedError {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := a.st.Load(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			a.log.Error("load feed errors", "err", err)
		}
		return nil
	}
	out := make(map[string]domain.FeedError)
	for name, fs := range state.Feeds {
		if err := feedErrorFor(fs); err.Kind != "" {
			out[name] = err
		}
	}
	return out
}

// buildHTTPClient returns a shared client configured with the proxy from cfg,
// or nil when no proxy is configured so sources keep their default client.
func buildHTTPClient(cfg config.Config) (*http.Client, error) {
	u, err := config.ParseProxy(cfg.HTTP.Proxy)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(u)
	return &http.Client{Transport: transport, Timeout: cfg.HTTP.Timeout.D()}, nil
}

// buildTasks converts repo config into watcher tasks. State persistence is
// handled by the shared SQLite store passed to the watcher.
func (a *App) buildTasks(cfg config.Config) []watcher.FeedTask {
	baseOpts := map[string]string{
		"http_timeout":     cfg.HTTP.Timeout.String(),
		"retry_max":        strconv.Itoa(cfg.HTTP.RetryMax),
		"retry_base_delay": cfg.HTTP.RetryBaseDelay.String(),
		"conditional":      strconv.FormatBool(cfg.HTTP.Conditional),
		"user_agent":       cfg.HTTP.UserAgent,
	}
	client, err := buildHTTPClient(cfg)
	if err != nil {
		a.log.Error("build http client", "err", err)
		return nil
	}

	tasks := make([]watcher.FeedTask, 0, len(cfg.Repos))
	srcReg := source.NewRegistry()
	srcReg.Register(github.SourceType, github.New)
	srcReg.Register("atom", atom.New)
	for _, typ := range forge.Types {
		srcReg.Register(typ, forge.New)
	}

	for _, r := range cfg.Repos {
		if !r.Enabled {
			continue
		}
		opts := make(map[string]string, len(baseOpts)+3)
		maps.Copy(opts, baseOpts)
		token := strings.TrimSpace(r.Token)
		if token == "" && r.Type == "github" {
			token = strings.TrimSpace(cfg.GitHubToken)
		}
		if token != "" {
			opts["token"] = token
		}
		scope := r.EffectiveReleaseScope()
		if config.IsReleasesSource(r.Type) {
			opts["release_scope"] = scope
		}

		src, err := srcReg.Build(source.SourceSpec{
			Name:    r.Name,
			Type:    r.Type,
			URL:     r.URL,
			Options: opts,
			Client:  client,
		}, a.log)
		if err != nil {
			a.log.Error("build source", "feed", r.Name, "url", r.URL, "err", err)
			continue
		}

		var rules filter.Rules
		if config.IsReleasesSource(r.Type) {
			rules = filter.Rules{
				TrustSourceStability: true,
				Include:              r.Filter.Include,
				Exclude:              r.Filter.Exclude,
				VersionPattern:       r.Filter.VersionPattern,
				StableOnly:           r.Filter.StableOnly,
			}
		} else {
			// Atom has no structured stable/prerelease field. Keep every entry;
			// the pattern only extracts a readable version for display.
			const atomDisplayVersionPattern = `(\d+(?:\.\d+)+)`
			rules = filter.Rules{VersionPattern: atomDisplayVersionPattern}
		}
		f, err := filter.New(rules)
		if err != nil {
			a.log.Error("build filter", "feed", r.Name, "url", r.URL, "err", err)
			continue
		}
		tasks = append(tasks, watcher.FeedTask{
			Name:     r.Name,
			URL:      r.URL,
			Source:   src,
			Filter:   f,
			Interval: r.Interval.D(),
		})
	}
	return tasks
}

// newWatcher assembles a watcher for a config snapshot.
func (a *App) newWatcher(cfg config.Config) (*watcher.Watcher, error) {
	return a.newWatcherFor(a.buildTasks(cfg), cfg), nil
}

// newWatcherFor assembles a watcher for the given tasks. It is shared by the
// full watcher and single-feed manual checks so both use the same notifier,
// options and GraphQL prefetch hook.
func (a *App) newWatcherFor(tasks []watcher.FeedTask, cfg config.Config) *watcher.Watcher {
	n := notifier.NewDesktop(a.notificationShow(), a.log)
	n.SetPlay(a.playNotifySound)
	n.SetMode(a.notifyModeForFeed)
	w := watcher.New(tasks, a.st, n, watcher.Options{
		Interval:         cfg.Poll.Interval.D(),
		Timeout:          2 * time.Minute,
		RunOnStart:       cfg.Poll.RunOnStart,
		NotifyMode:       "digest",
		FetchConcurrency: cfg.Poll.Concurrency,
		FetchSpacing:     cfg.Poll.RequestSpacing.D(),
		HistoryLimit:     cfg.Poll.HistoryLimit,
		OnCycle:          a.notifyUpdate,
		OnCheckStart:     a.checkStart,
		OnCheckFeed:      a.checkFeed,
		OnCheckFinish:    a.checkFinish,
		CycleLock:        &a.pollMu,
	}, a.log)
	if hook := a.githubPrefetchHook(tasks, cfg); hook != nil {
		w.SetPrefetch(hook)
	}
	return w
}

// githubBatchSource is the capability a GitHub source exposes for the
// per-cycle GraphQL prefetch: its repo key, token, scope and limit.
type githubBatchSource interface {
	RepoKey() string
	Token() string
	Scope() github.ReleaseScope
	Limit() int
}

// githubPrefetchHook builds a per-cycle hook that prefetches GitHub release
// metadata for the tasks due in that cycle only. Fetchers are kept per token
// for the watcher's lifetime so repeated cycles reuse them. The metadata
// carries no release bodies, so a repo is cached as Unchanged only when every
// subscription watching it already has all its release IDs in the seen state;
// otherwise it stays out of the cache and each source falls through to REST
// for the full list with bodies. Sources without a token stay on REST.
func (a *App) githubPrefetchHook(tasks []watcher.FeedTask, cfg config.Config) func(context.Context, []watcher.FeedTask, domain.SeenState) context.Context {
	client, err := buildHTTPClient(cfg)
	if err != nil {
		a.log.Error("build http client for graphql batch", "err", err)
		return nil
	}
	hasToken := false
	for _, t := range tasks {
		if src, ok := t.Source.(githubBatchSource); ok && strings.TrimSpace(src.Token()) != "" {
			hasToken = true
			break
		}
	}
	if !hasToken {
		return nil
	}
	fetchers := make(map[string]*github.GraphQLBatchFetcher)
	return func(ctx context.Context, due []watcher.FeedTask, state domain.SeenState) context.Context {
		type batchGroup struct {
			fetcher *github.GraphQLBatchFetcher
			repos   []string
			tasks   map[string][]watcher.FeedTask // repo -> due tasks watching it
		}
		var groups []*batchGroup
		byToken := make(map[string]*batchGroup)
		for _, t := range due {
			src, ok := t.Source.(githubBatchSource)
			if !ok {
				continue
			}
			token := strings.TrimSpace(src.Token())
			repo := src.RepoKey()
			if token == "" || repo == "" {
				continue
			}
			g, ok := byToken[token]
			if !ok {
				fetcher := fetchers[token]
				if fetcher == nil {
					fetcher = github.NewGraphQLBatchFetcher(token, client, a.log)
					if fetcher == nil {
						continue
					}
					fetchers[token] = fetcher
				}
				g = &batchGroup{fetcher: fetcher, tasks: make(map[string][]watcher.FeedTask)}
				byToken[token] = g
				groups = append(groups, g)
			}
			if _, exists := g.tasks[repo]; !exists {
				g.repos = append(g.repos, repo)
			}
			g.tasks[repo] = append(g.tasks[repo], t)
		}
		if len(groups) == 0 {
			return ctx
		}
		cache := github.NewCache()
		for _, g := range groups {
			for repo, res := range g.fetcher.Prefetch(ctx, g.repos) {
				if res.Err != nil {
					continue // REST fallback inside the source
				}
				if allMetadataKnown(res.Nodes, g.tasks[repo], state) {
					cache.Put(repo, github.BatchResult{Unchanged: true})
				}
			}
		}
		return github.WithCache(ctx, cache)
	}
}

// allMetadataKnown reports whether every subscription watching the repo
// already has every release from the metadata batch in its seen state. Any
// missing feed state, unseen release or history that still needs its message
// refilled returns false so the source fetches the full list over REST.
func allMetadataKnown(nodes []github.ReleaseNode, tasks []watcher.FeedTask, state domain.SeenState) bool {
	for _, t := range tasks {
		src, ok := t.Source.(githubBatchSource)
		if !ok {
			return false
		}
		fs := state.Feeds[t.Name]
		if fs == nil || len(fs.SeenIDs) == 0 || fs.NeedsMessageRefresh() {
			return false
		}
		for _, id := range github.MetadataIDs(nodes, src.Scope(), src.Limit()) {
			if _, seen := fs.SeenIDs[id]; !seen {
				return false
			}
		}
	}
	return true
}

// restartWatcher stops the current loop and starts a fresh one with the
// latest config. It is called on startup and whenever settings change.
func (a *App) restartWatcher() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.runID++
	id := a.runID
	cfg := a.cfg
	a.mu.Unlock()

	w, err := a.newWatcher(cfg)
	if err != nil {
		a.log.Error("start watcher", "err", err)
		return
	}
	feeds := make([]string, 0, len(cfg.Repos))
	for _, r := range cfg.Repos {
		feeds = append(feeds, r.Name+"="+r.URL)
	}
	a.log.Debug("watcher restarted", "repos", len(cfg.Repos), "feeds", feeds)
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	// A newer restart won the race; discard this one.
	if id != a.runID {
		a.mu.Unlock()
		cancel()
		return
	}
	a.cancel = cancel
	a.mu.Unlock()

	go func() {
		if err := w.Run(ctx); err != nil {
			a.log.Error("watcher stopped", "err", err)
		}
	}()
}

// CheckNow implements ui.Controller: it starts a one-off watcher cycle using
// the current config, without disturbing the running loop.
func (a *App) CheckNow() {
	a.log.Info("manual check requested")
	cfg := a.Config()
	w, err := a.newWatcher(cfg)
	if err != nil {
		a.log.Error("check now", "err", err)
		return
	}
	// Force a cycle even if run_on_start is false for the periodic loop.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := w.RunOnce(ctx); err != nil {
			a.log.Error("manual check failed", "err", err)
		}
	}()
}

// CheckFeed implements ui.Controller: it runs a one-off cycle for a single
// subscription and leaves the other feeds untouched.
func (a *App) CheckFeed(name string) {
	a.log.Info("manual check requested", "feed", name)
	cfg := a.Config()
	tasks := make([]watcher.FeedTask, 0, 1)
	for _, t := range a.buildTasks(cfg) {
		if t.Name == name {
			tasks = append(tasks, t)
			break
		}
	}
	if len(tasks) == 0 {
		a.log.Warn("manual check skipped: feed missing or disabled", "feed", name)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		w := a.newWatcherFor(tasks, cfg)
		if _, err := a.st.Load(ctx); errors.Is(err, store.ErrNotFound) {
			// Without a stored state the first cycle is a baseline over every
			// feed. A single-feed baseline would save a partial state and make
			// the other feeds notify their whole history on the next poll, so
			// fall back to the full baseline cycle here.
			a.log.Info("manual feed check needs a full baseline; checking all feeds", "feed", name)
			w = a.newWatcherFor(a.buildTasks(cfg), cfg)
		}
		if err := w.RunOnce(ctx); err != nil {
			a.log.Error("manual check failed", "err", err)
		}
	}()
}

func feedNeedsRefresh(old, next config.RepoConfig) bool {
	if old.Type != next.Type || old.URL != next.URL || old.Token != next.Token {
		return true
	}
	if old.EffectiveReleaseScope() != next.EffectiveReleaseScope() {
		return true
	}
	return !reflect.DeepEqual(old.Filter, next.Filter)
}

// logSubscriptionChange records what actually changed, in particular old and
// new URLs, so the log can distinguish a user-driven address change from a
// feed recovering on its own. Credentials such as tokens are never logged.
func logSubscriptionChange(log *slog.Logger, action string, old, next config.RepoConfig, oldName string) {
	attrs := []any{
		"action", action,
		"feed", next.Name,
		"url", next.URL,
		"type", next.Type,
		"old_url", old.URL,
		"old_type", old.Type,
		"url_changed", old.URL != next.URL,
		"type_changed", old.Type != next.Type,
	}
	if oldName != "" && oldName != next.Name {
		attrs = append(attrs, "old_name", oldName)
	}
	log.Info("subscription config changed", attrs...)
}

// UpdateRepo implements ui.Controller. It replaces the subscription named
// oldName in place; when the name changes, the persisted feed state and
// seen-release history move to the new name as well.
func (a *App) UpdateRepo(oldName string, r config.RepoConfig) error {
	r.UpdatedAt = time.Now().UTC()
	a.mu.Lock()
	next := a.cfg
	next.Repos = append([]config.RepoConfig(nil), a.cfg.Repos...)
	idx := -1
	for i := range next.Repos {
		if next.Repos[i].Name == oldName {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		return errors.New(locales.AppErrNoSuchRepo(oldName))
	}
	if r.Name != oldName {
		for i := range next.Repos {
			if i != idx && next.Repos[i].Name == r.Name {
				a.mu.Unlock()
				return errors.New(locales.AppErrRepoExists(r.Name))
			}
		}
	}
	old := next.Repos[idx]
	next.Repos[idx] = r
	a.mu.Unlock()
	if err := next.Validate(); err != nil {
		return err
	}

	rename := func(from, to string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return a.st.RenameFeed(ctx, from, to)
	}
	invalidate := func(name string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return a.st.InvalidateFeed(ctx, name)
	}
	if oldName != r.Name {
		if err := rename(oldName, r.Name); err != nil {
			return err
		}
	}
	if feedNeedsRefresh(old, r) {
		if err := invalidate(r.Name); err != nil {
			if oldName != r.Name {
				_ = rename(r.Name, oldName)
			}
			return err
		}
	}
	if err := a.st.SaveConfig(next); err != nil {
		if oldName != r.Name {
			_ = rename(r.Name, oldName)
		}
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	logSubscriptionChange(a.log, "update", old, r, oldName)
	a.restartWatcher()
	return nil
}

// UpsertRepo implements ui.Controller.
func (a *App) UpsertRepo(r config.RepoConfig) error {
	r.UpdatedAt = time.Now().UTC()
	a.mu.Lock()
	next := a.cfg
	next.Repos = append([]config.RepoConfig(nil), a.cfg.Repos...)
	found := false
	var old config.RepoConfig
	for i := range next.Repos {
		if next.Repos[i].Name == r.Name {
			old = next.Repos[i]
			next.Repos[i] = r
			found = true
			break
		}
	}
	if !found {
		next.Repos = append(next.Repos, r)
	}
	a.mu.Unlock()

	if err := next.Validate(); err != nil {
		return err
	}
	if found && feedNeedsRefresh(old, r) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := a.st.InvalidateFeed(ctx, r.Name)
		cancel()
		if err != nil {
			return err
		}
	}
	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	if found {
		logSubscriptionChange(a.log, "update", old, r, "")
	} else {
		logSubscriptionChange(a.log, "add", config.RepoConfig{}, r, "")
	}
	a.restartWatcher()
	return nil
}

// RemoveRepo implements ui.Controller.
func (a *App) RemoveRepo(name string) error {
	a.mu.Lock()
	next := a.cfg
	next.Repos = make([]config.RepoConfig, 0, len(a.cfg.Repos))
	var removed config.RepoConfig
	for _, r := range a.cfg.Repos {
		if r.Name != name {
			next.Repos = append(next.Repos, r)
		} else {
			removed = r
		}
	}
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.log.Info("subscription config changed", "action", "remove",
		"feed", name, "url", removed.URL, "type", removed.Type)
	a.restartWatcher()
	return nil
}

// SetEnabled implements ui.Controller.
func (a *App) SetEnabled(name string, enabled bool) error {
	a.mu.Lock()
	next := a.cfg
	next.Repos = append([]config.RepoConfig(nil), a.cfg.Repos...)
	found := false
	var target config.RepoConfig
	for i := range next.Repos {
		if next.Repos[i].Name == name {
			next.Repos[i].Enabled = enabled
			target = next.Repos[i]
			found = true
			break
		}
	}
	if !found {
		a.mu.Unlock()
		return errors.New(locales.AppErrNoSuchRepo(name))
	}
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.log.Info("subscription enabled state changed", "feed", name,
		"url", target.URL, "enabled", enabled)
	a.restartWatcher()
	return nil
}

// SetTheme implements ui.Controller.
func (a *App) SetTheme(t config.Theme) error {
	a.mu.Lock()
	next := a.cfg
	next.Theme = t
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	ApplyTheme(t)
	return nil
}

// GitHubToken implements ui.Controller.
func (a *App) GitHubToken() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.GitHubToken
}

// SetGitHubToken implements ui.Controller. An empty token clears the global
// fallback; per-subscription tokens keep overriding it when set.
func (a *App) SetGitHubToken(token string) error {
	a.mu.Lock()
	next := a.cfg
	next.GitHubToken = strings.TrimSpace(token)
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.restartWatcher()
	return nil
}

// SetNotifyDuration implements ui.Controller.
func (a *App) SetNotifyDuration(d time.Duration) error {
	if d <= 0 {
		return errors.New(locales.AppErrNotifyDuration())
	}
	a.mu.Lock()
	next := a.cfg
	next.Notify.Duration = config.Duration(d)
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	return nil
}

// playNotifySound reads the live setting so the UI switch takes effect on the
// next notification without rebuilding the watcher.
func (a *App) playNotifySound() {
	a.mu.RLock()
	enabled := a.cfg.Notify.SoundEnabled
	a.mu.RUnlock()
	if !enabled {
		return
	}
	a.notifySound.Play()
}

// SetNotifySoundEnabled implements ui.Controller. The switch is persisted
// before the live config is updated so a failed save leaves the old value.
func (a *App) SetNotifySoundEnabled(enabled bool) error {
	a.mu.Lock()
	next := a.cfg
	next.Notify.SoundEnabled = enabled
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.notifyNotifyChange()
	return nil
}

// LogFilePath returns the path of the live log file shown by the log viewer
// and file-manager shortcut in Settings.
func (a *App) LogFilePath() string {
	a.mu.RLock()
	logger := a.logFile
	a.mu.RUnlock()
	return logger.LatestPath()
}

// SetLogEnabled implements ui.Controller. The switch is persisted first, then
// applied to the live file log without touching the polling loop.
func (a *App) SetLogEnabled(enabled bool) error {
	a.mu.Lock()
	next := a.cfg
	next.Log.Enabled = enabled
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	logger := a.logFile
	a.mu.Unlock()
	if logger != nil {
		logger.Reconfigure(enabled, next.Log.Level)
	}
	a.log.Info("file log switch updated", "enabled", enabled)
	return nil
}

// SetLogLevel implements ui.Controller. It stores the normalised level and
// applies it immediately through slog.LevelVar.
func (a *App) SetLogLevel(raw string) error {
	level, err := config.NormalizeLogLevel(raw)
	if err != nil {
		return err
	}
	a.mu.Lock()
	next := a.cfg
	next.Log.Level = level
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	logger := a.logFile
	a.mu.Unlock()
	if logger != nil {
		logger.Reconfigure(next.Log.Enabled, level)
	}
	a.log.Info("file log level updated", "level", level)
	return nil
}

// SetProxy implements ui.Controller. An empty value disables the proxy.
func (a *App) SetProxy(raw string) error {
	if _, err := config.ParseProxy(raw); err != nil {
		return err
	}
	proxy := strings.TrimSpace(raw)
	a.mu.Lock()
	next := a.cfg
	next.HTTP.Proxy = proxy
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.restartWatcher()
	return nil
}

// SetUpdateChannel implements ui.Controller.
func (a *App) SetUpdateChannel(channel string) error {
	ch, err := config.NormalizeUpdateChannel(channel)
	if err != nil {
		return err
	}
	a.mu.Lock()
	next := a.cfg
	next.Update.Channel = ch
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	return nil
}

// SetInterval implements ui.Controller.
func (a *App) SetInterval(d time.Duration) error {
	a.mu.Lock()
	next := a.cfg
	next.Poll.Interval = config.Duration(d)
	a.mu.Unlock()

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.restartWatcher()
	return nil
}

// SetPollHistoryLimit implements ui.Controller. The new limit applies from the
// next poll cycle, which keeps fewer or more releases per feed for browsing.
func (a *App) SetPollHistoryLimit(limit int) error {
	a.mu.Lock()
	next := a.cfg
	next.Poll.HistoryLimit = limit
	a.mu.Unlock()
	if err := next.Validate(); err != nil {
		return err
	}

	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	a.restartWatcher()
	return nil
}

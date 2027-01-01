// Package watcher is the core orchestration: fetch -> filter -> diff -> notify
// -> commit. It depends only on interfaces and the domain model; it does not
// know config, Atom, Resend or JSON files.
package watcher

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"feedwatch/internal/domain"
	"feedwatch/internal/filter"
	"feedwatch/internal/notifier"
	"feedwatch/internal/pace"
	"feedwatch/internal/source"
	"feedwatch/internal/store"
)

type FeedTask struct {
	Name   string
	URL    string // configured feed address, logged with every poll event
	Source source.Source
	Filter filter.Filter // nil means "no filtering" (useful for tests / custom sources)
	// Interval overrides Options.Interval for this feed. Zero follows the
	// global interval.
	Interval time.Duration
}

type Options struct {
	Interval   time.Duration
	Timeout    time.Duration
	RunOnStart bool
	NotifyMode string // "digest" (default) | "per_feed"
	// FetchConcurrency caps simultaneous feed requests; 1 (the default) keeps
	// the original fully serial behaviour. FetchSpacing additionally paces the
	// START of each request, which caps the aggregate rate against one host.
	FetchConcurrency int
	FetchSpacing     time.Duration
	// HistoryLimit caps how many releases are kept per feed for the UI.
	// Zero uses the default.
	HistoryLimit int
	// OnCycle, when set, runs after every RunOnce cycle finishes, whatever
	// its outcome, so the app can refresh views that read stored state.
	OnCycle func()
	// OnCheckStart, when set, runs after a cycle acquires the cycle lock and
	// before fetching, with the names of the feeds it checks.
	OnCheckStart func(feeds []string)
	// OnCheckFeed, when set, runs from a fetch worker after each feed's
	// fetch finishes. It may be called concurrently.
	OnCheckFeed func(feed string, status domain.FeedCheckStatus, errText string)
	// OnCheckFinish, when set, runs after a cycle finishes, whatever its
	// outcome. It runs only when OnCheckStart ran.
	OnCheckFinish func()
	// CycleLock, when set, is shared by every Watcher that must not poll at
	// the same time. RunOnce skips a cycle when its trylock fails.
	CycleLock *sync.Mutex
}

type Watcher struct {
	tasks     []FeedTask
	st        store.StateStore
	n         notifier.Notifier
	opt       Options
	log       *slog.Logger
	now       func() time.Time // injectable for deterministic tests
	fetchGate *pace.Gate       // shared by every feed in every cycle
	// prefetch, when set, runs once at the start of every cycle before the
	// parallel fetch loop. It gets the cycle context and the tasks due in this
	// cycle, and returns a derived context (typically carrying a per-cycle
	// batch cache). The composition root wires this so watcher stays unaware
	// of any concrete source implementation.
	prefetch func(context.Context, []FeedTask) context.Context
}

// SetPrefetch installs an optional per-cycle prefetch hook.
func (w *Watcher) SetPrefetch(f func(context.Context, []FeedTask) context.Context) {
	w.prefetch = f
}

func New(tasks []FeedTask, st store.StateStore, n notifier.Notifier, opt Options, log *slog.Logger) *Watcher {
	if opt.Interval <= 0 {
		opt.Interval = 30 * time.Minute
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 2 * time.Minute
	}
	if opt.NotifyMode == "" {
		opt.NotifyMode = "digest"
	}
	if opt.FetchConcurrency < 1 {
		opt.FetchConcurrency = 1
	}
	if opt.HistoryLimit <= 0 {
		opt.HistoryLimit = defaultHistoryLimit
	}
	if log == nil {
		log = slog.Default()
	}
	return &Watcher{
		tasks: tasks, st: st, n: n, opt: opt, log: log, now: time.Now,
		fetchGate: pace.New(opt.FetchConcurrency, opt.FetchSpacing),
	}
}

type outcome struct {
	name            string
	url             string
	res             source.Result
	all             []domain.Release
	stable          []domain.Release
	notModified     bool
	err             error
	unavailableCode int    // permanent HTTP status (404, 410, 451)
	errorKind       string // visible error badge kind (redirect, etc.)
}

// RunOnce executes exactly one poll cycle covering every task. It is the entry
// point for -once and for the tests that assert the first-run / restart /
// retry semantics.
func (w *Watcher) RunOnce(ctx context.Context) error {
	return w.runTasks(ctx, w.tasks)
}

// runTasks executes one poll cycle for the given tasks. The rest of the
// watcher state stays untouched, so per-task scheduling can refresh only the
// feeds whose own interval elapsed.
func (w *Watcher) runTasks(ctx context.Context, tasks []FeedTask) error {
	if w.opt.CycleLock != nil {
		if !w.opt.CycleLock.TryLock() {
			w.log.Info("poll cycle skipped: another check is already running")
			return nil
		}
		defer w.opt.CycleLock.Unlock()
	}
	if w.opt.OnCycle != nil {
		defer w.opt.OnCycle()
	}
	if w.opt.OnCheckStart != nil {
		names := make([]string, len(tasks))
		for i, t := range tasks {
			names[i] = t.Name
		}
		w.opt.OnCheckStart(names)
		if w.opt.OnCheckFinish != nil {
			defer w.opt.OnCheckFinish()
		}
	}
	pollCtx, cancel := context.WithTimeout(ctx, w.opt.Timeout)
	defer cancel()

	state, err := w.st.Load(pollCtx)
	firstRun := errors.Is(err, store.ErrNotFound)
	if err != nil && !firstRun {
		// A damaged state file must never be mistaken for a first run: doing so
		// would silently re-send the baseline email.
		return fmt.Errorf("watcher: load state: %w", err)
	}
	if firstRun {
		state = domain.NewSeenState()
		w.log.Info("no state found: this is a first run, baseline will be sent")
	}
	if state.Feeds == nil {
		state.Feeds = make(map[string]*domain.FeedState)
	}
	// Older caches may have dropped releases that the current stable-version
	// rules accept (for example Node.js titles with trailing metadata). Drop
	// validators once so the next poll refills their release lists.
	if state.SchemaVersion < domain.SchemaVersion {
		for _, fs := range state.Feeds {
			fs.ETag = ""
			fs.LastModified = ""
		}
		state.SchemaVersion = domain.SchemaVersion
	}
	// Releases cached before Message existed only carry the truncated Summary.
	// Drop validators once so the next fetch refills them with full messages.
	for _, fs := range state.Feeds {
		if needsMessageRefresh(fs) {
			fs.ETag = ""
			fs.LastModified = ""
		}
	}
	now := w.now().UTC()

	// Prefetch runs before the fetch workers and outside any store transaction.
	if w.prefetch != nil {
		pollCtx = w.prefetch(pollCtx, tasks)
	}
	outs := w.fetchAll(pollCtx, tasks, state)
	if firstRun {
		return w.baseline(pollCtx, &state, outs, now)
	}
	return w.regular(pollCtx, &state, outs, now)
}

// fetchAll uses a bounded worker pool plus a shared rate limiter. outcomes
// are stored by task index, so diff and commit stay deterministic no matter
// which worker finishes first. A cancelled/timed-out context makes the
// remaining Acquire calls fail fast; those feeds are simply skipped (and stay
// uncommitted) until the next cycle.
func (w *Watcher) fetchAll(ctx context.Context, tasks []FeedTask, state domain.SeenState) []outcome {
	outs := make([]outcome, len(tasks))
	if len(tasks) == 0 {
		return outs
	}
	indices := make(chan int)
	workers := min(w.fetchGate.Concurrency(), len(tasks))
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range indices {
				o := w.fetchOne(ctx, tasks[i], state)
				outs[i] = o
				if w.opt.OnCheckFeed != nil {
					status, errText := checkOutcome(o)
					w.opt.OnCheckFeed(o.name, status, errText)
				}
			}
		})
	}
	for i := range tasks {
		indices <- i
	}
	close(indices)
	wg.Wait()
	return outs
}

// checkOutcome maps one fetch outcome to the check summary shown in the UI.
func checkOutcome(o outcome) (domain.FeedCheckStatus, string) {
	switch {
	case o.unavailableCode != 0:
		if o.err != nil {
			return domain.FeedCheckSkipped, o.err.Error()
		}
		return domain.FeedCheckSkipped, ""
	case o.err != nil:
		return domain.FeedCheckFailed, o.err.Error()
	case o.notModified:
		return domain.FeedCheckUnchanged, ""
	default:
		return domain.FeedCheckOK, ""
	}
}

func (w *Watcher) fetchOne(ctx context.Context, t FeedTask, state domain.SeenState) outcome {
	fs := state.Feeds[t.Name]
	// Feeds that previously returned a permanent error are skipped without
	// acquiring a rate-limit slot or making an HTTP request. Editing the
	// subscription clears the marker via InvalidateFeed.
	if fs != nil && fs.UnavailableCode != 0 {
		w.log.Debug("feed skipped: permanently unavailable", "feed", t.Name,
			"url", t.URL, "status", fs.UnavailableCode)
		return outcome{name: t.Name, url: t.URL, unavailableCode: fs.UnavailableCode}
	}
	release, err := w.fetchGate.Acquire(ctx)
	if err != nil {
		return outcome{name: t.Name, url: t.URL, err: err}
	}
	defer release()

	var cur source.Cursor
	cachedReleases := 0
	lastVersion := ""
	hadError := false
	if fs != nil {
		cur = source.Cursor{ETag: fs.ETag, LastModified: fs.LastModified}
		cachedReleases = len(fs.Releases)
		lastVersion = fs.LastVersion
		hadError = fs.ErrorKind != "" || fs.UnavailableCode != 0
	}
	w.log.Debug("feed fetch started", "feed", t.Name, "url", t.URL,
		"has_etag", cur.ETag != "", "has_last_modified", cur.LastModified != "",
		"cached_releases", cachedReleases, "had_error", hadError)
	res, err := t.Source.Fetch(ctx, cur)
	if err != nil {
		code := source.PermanentError(err)
		if code != 0 {
			w.log.Warn("feed permanently unavailable; skipping future polls",
				"feed", t.Name, "url", t.URL, "status", code, "err", err)
			return outcome{name: t.Name, url: t.URL, err: err, unavailableCode: code,
				errorKind: domain.FeedErrorKindForStatus(code)}
		}
		if redir, ok := errors.AsType[*source.RedirectContentError](err); ok {
			w.log.Warn("feed redirected to non-feed content",
				"feed", t.Name, "url", t.URL, "final_url", redir.FinalURL, "err", err)
			return outcome{name: t.Name, url: t.URL, err: err, errorKind: domain.FeedErrorRedirect}
		}
		w.log.Error("feed fetch failed; skipping this feed for this cycle",
			"feed", t.Name, "url", t.URL, "err", err)
		return outcome{name: t.Name, url: t.URL, err: err}
	}
	if res.NotModified {
		w.log.Debug("feed not modified (304)", "feed", t.Name, "url", t.URL,
			"has_validator", cur.ETag != "" || cur.LastModified != "",
			"cached_releases", cachedReleases, "cached_last_version", lastVersion)
		return outcome{name: t.Name, url: t.URL, res: res, notModified: true}
	}
	stable := res.Releases
	if t.Filter != nil {
		stable = t.Filter.Apply(res.Releases)
	}
	dropped := len(res.Releases) - len(stable)
	w.log.Info("feed fetched", "feed", t.Name, "url", t.URL,
		"entries", len(res.Releases), "stable", len(stable),
		"dropped", dropped, "cached_releases", cachedReleases)
	if dropped > 0 {
		w.log.Debug("feed entries dropped by filter", "feed", t.Name, "url", t.URL,
			"dropped", dropped, "titles", droppedTitles(res.Releases, stable, 3))
	}
	return outcome{name: t.Name, url: t.URL, res: res, all: res.Releases, stable: stable}
}

// baseline sends exactly one summary mail listing each feed's current latest
// stable version. It is all-or-nothing: if any feed failed, the whole baseline
// is postponed (no mail, no state write) and retried next cycle. mode=per_feed
// does NOT apply here: the baseline is always one summary.
func (w *Watcher) baseline(ctx context.Context, state *domain.SeenState, outs []outcome, now time.Time) error {
	for _, o := range outs {
		if o.err != nil && o.unavailableCode == 0 && o.errorKind == "" {
			w.log.Warn("baseline postponed because a feed failed",
				"feed", o.name, "url", o.url, "err", o.err)
			return nil
		}
	}

	items := make([]domain.ReleaseItem, 0, len(outs))
	for _, o := range outs {
		if o.err != nil || o.notModified {
			continue
		}
		if latest := latestStable(o.stable); latest != nil {
			items = append(items, toItem(o.name, *latest, false))
		}
	}
	if len(items) == 0 {
		w.log.Warn("baseline found no stable releases; committing without sending a mail")
		w.commit(state, outs, now, nil)
		return w.save(ctx, *state)
	}

	note := domain.Notification{Kind: domain.KindBaseline, GeneratedAt: now, Items: items}
	if err := w.n.Send(ctx, note); err != nil {
		return fmt.Errorf("watcher: send baseline: %w", err)
	}
	w.commit(state, outs, now, nil)
	return w.save(ctx, *state)
}

// regular notifies only about stable releases whose IDs are not yet seen.
//
// Batches are committed INDEPENDENTLY. Under per_feed mode a failure in batch
// k used to abort the whole cycle without any state write, so the next cycle
// re-sent batches 1..k-1 as well. Now only the feeds in failed batches are
// held back; successful feeds have their IDs and validators persisted even
// when a later batch fails. digest mode has exactly one batch, so its
// behaviour is unchanged (all-or-nothing).
func (w *Watcher) regular(ctx context.Context, state *domain.SeenState, outs []outcome, now time.Time) error {
	var newItems []domain.ReleaseItem
	for _, o := range outs {
		if o.err != nil || o.notModified {
			continue
		}
		fs := state.EnsureFeed(o.name)
		seen := fs.SeenIDs
		var history map[string]string
		if len(fs.Releases) > 0 {
			history = releaseHistoryIndex(fs.Releases)
		}
		for _, r := range o.stable {
			if _, ok := seen[r.Key()]; ok {
				continue
			}
			// Changing a subscription's feed URL often changes every source
			// ID while returning the same releases. Inherit seen/read state
			// from a content match in the previous history so those releases
			// are neither re-notified nor marked unread.
			if old := matchHistoryKey(history, r); old != "" {
				if _, wasSeen := seen[old]; wasSeen {
					seen[r.Key()] = now
					if readAt, wasRead := fs.ReadIDs[old]; wasRead {
						fs.ReadIDs[r.Key()] = readAt
					}
					continue
				}
			}
			newItems = append(newItems, toItem(o.name, r, true))
		}
	}

	blocked := make(map[string]struct{})
	var sendErr error
	failed := 0
	if len(newItems) == 0 {
		w.log.Debug("no new stable releases; staying silent")
	} else {
		for _, b := range w.batch(newItems) {
			note := domain.Notification{
				Kind: domain.KindNewReleases, GeneratedAt: now,
				Items: b.Items, Scope: b.Scope,
			}
			if err := w.n.Send(ctx, note); err != nil {
				failed++
				if sendErr == nil {
					sendErr = err
				}
				for _, it := range b.Items {
					blocked[it.Feed] = struct{}{}
				}
				w.log.Error("notification batch failed; only these feeds will be retried",
					"scope", b.Scope, "items", len(b.Items), "err", err)
				continue
			}
		}
	}
	if failed > 0 {
		w.log.Warn("some notification batches failed; committing only the delivered feeds",
			"failed_batches", failed, "blocked_feeds", len(blocked))
	}

	w.commit(state, outs, now, blocked)
	saveErr := w.save(ctx, *state)
	if sendErr != nil {
		wrapped := fmt.Errorf("watcher: send notification: %w", sendErr)
		if saveErr != nil {
			return errors.Join(wrapped, saveErr)
		}
		return wrapped
	}
	return saveErr
}

// notificationBatch is one Send() call. Scope is set only for per_feed
// batches, so templates can name the project in the subject.
type notificationBatch struct {
	Items []domain.ReleaseItem
	Scope string
}

func (w *Watcher) batch(items []domain.ReleaseItem) []notificationBatch {
	if w.opt.NotifyMode != "per_feed" {
		return []notificationBatch{{Items: items}}
	}
	groups := make(map[string][]domain.ReleaseItem)
	var order []string
	for _, it := range items {
		if _, ok := groups[it.Feed]; !ok {
			order = append(order, it.Feed)
		}
		groups[it.Feed] = append(groups[it.Feed], it)
	}
	out := make([]notificationBatch, 0, len(order))
	for _, name := range order {
		out = append(out, notificationBatch{Items: groups[name], Scope: name})
	}
	return out
}

// commit only touches feeds that succeeded in this cycle AND are not blocked
// by a failed notification. All fetched IDs are marked seen (including
// prereleases and non-version tags), so they never trigger repeated diffs.
// Skipping a blocked feed also keeps its OLD ETag: committing the new one
// would make the next poll return 304 and the pending release would never be
// re-notified.
func (w *Watcher) commit(state *domain.SeenState, outs []outcome, now time.Time, blocked map[string]struct{}) {
	for _, o := range outs {
		if o.unavailableCode != 0 {
			fs := state.EnsureFeed(o.name)
			fs.UnavailableCode = o.unavailableCode
			fs.ErrorKind = domain.FeedErrorKindForStatus(o.unavailableCode)
			fs.ErrorAt = now
			fs.ETag = ""
			fs.LastModified = ""
			continue
		}
		if o.errorKind != "" {
			fs := state.EnsureFeed(o.name)
			fs.ErrorKind = o.errorKind
			fs.ErrorAt = now
			continue
		}
		if o.err != nil {
			continue
		}
		if _, skip := blocked[o.name]; skip {
			continue
		}
		fs := state.EnsureFeed(o.name)
		prevKind := fs.ErrorKind
		prevErrorAt := fs.ErrorAt
		if prevKind != "" || fs.UnavailableCode != 0 {
			w.log.Info("feed recovered", "feed", o.name, "url", o.url,
				"previous_error", prevKind, "previous_error_at", prevErrorAt,
				"not_modified", o.notModified)
		}
		fs.UnavailableCode = 0
		fs.ErrorKind = ""
		fs.ErrorAt = time.Time{}
		fs.LastChecked = now
		if o.notModified {
			// 304: never rewrite SeenIDs or validators.
			continue
		}
		fs.ETag = o.res.ETag
		fs.LastModified = o.res.LastModified
		for _, r := range o.all {
			key := r.Key()
			if key == "" {
				continue
			}
			if _, exists := fs.SeenIDs[key]; !exists {
				fs.SeenIDs[key] = now
			}
		}
		if latest := latestStable(o.stable); latest != nil {
			fs.LastVersion = latest.Version
			if fs.LastVersion == "" {
				fs.LastVersion = latest.Title
			}
		}
		fs.Releases = compactReleases(o.name, o.stable, w.opt.HistoryLimit)
		w.log.Info("release cache updated", "feed", o.name, "url", o.url,
			"releases", len(fs.Releases), "last_version", fs.LastVersion)
	}
	state.UpdatedAt = now
}

// defaultHistoryLimit caps how many releases are kept per feed for the UI
// when Options.HistoryLimit is not set.
const defaultHistoryLimit = 100

// needsMessageRefresh reports whether a feed's cached releases predate the
// full Message field and need a fresh fetch to fill it.
func needsMessageRefresh(fs *domain.FeedState) bool {
	if fs == nil || len(fs.Releases) == 0 {
		return false
	}
	for _, r := range fs.Releases {
		if r.Summary != "" && r.Message == "" {
			return true
		}
	}
	return false
}

// droppedTitles returns up to limit titles present in all but absent from
// kept, in feed order. It is only used for diagnostic logging.
func droppedTitles(all, kept []domain.Release, limit int) []string {
	if limit <= 0 {
		return nil
	}
	keptKeys := make(map[string]struct{}, len(kept))
	for _, r := range kept {
		keptKeys[r.Key()] = struct{}{}
	}
	out := make([]string, 0, limit)
	for _, r := range all {
		if _, ok := keptKeys[r.Key()]; ok {
			continue
		}
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = strings.TrimSpace(r.Version)
		}
		if title == "" {
			continue
		}
		out = append(out, title)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// compactReleases returns the newest releases in a lightweight form: no
// HTML body, newest first, capped at limit.
func compactReleases(feed string, releases []domain.Release, limit int) []domain.Release {
	if len(releases) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	out := make([]domain.Release, 0, min(len(releases), limit))
	for _, r := range releases {
		r.Feed = feed
		r.ContentHTML = ""
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b domain.Release) int {
		return cmp.Compare(b.EffectiveTime().UnixNano(), a.EffectiveTime().UnixNano())
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// releaseFingerprints returns candidate keys identifying the same release
// even when switching a subscription's URL changes the source's own ID.
// Ordered from strongest to weakest; any match is enough to inherit state.
func releaseFingerprints(r domain.Release) []string {
	var out []string
	if u := strings.TrimSpace(r.URL); u != "" {
		out = append(out, "url:"+u)
	}
	title := strings.ToLower(strings.TrimSpace(r.Title))
	if title == "" {
		title = strings.ToLower(strings.TrimSpace(r.Version))
	}
	summary := summaryFingerprint(r.Summary)
	if title == "" {
		return out
	}
	if t := r.EffectiveTime().UTC(); !t.IsZero() {
		out = append(out, "tt:"+title+"|"+t.Format(time.RFC3339))
		if summary != "" {
			out = append(out, "td:"+title+"|"+t.Format("2006-01-02")+"|"+
				strings.ToLower(strings.TrimSpace(r.Version))+"|"+summary)
		}
	}
	if summary != "" {
		out = append(out, "ts:"+title+"|"+summary)
	}
	return out
}

func summaryFingerprint(s string) string {
	s = strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
	const limit = 120
	if runes := []rune(s); len(runes) > limit {
		s = string(runes[:limit])
	}
	return s
}

func releaseHistoryIndex(releases []domain.Release) map[string]string {
	idx := make(map[string]string, len(releases)*3)
	for _, r := range releases {
		key := r.Key()
		if key == "" {
			continue
		}
		for _, fp := range releaseFingerprints(r) {
			if _, exists := idx[fp]; !exists {
				idx[fp] = key
			}
		}
	}
	return idx
}

func matchHistoryKey(idx map[string]string, r domain.Release) string {
	for _, fp := range releaseFingerprints(r) {
		if key, ok := idx[fp]; ok {
			return key
		}
	}
	return ""
}

// save uses its own short, cancellation-independent deadline. A poll cycle
// with many feeds can hit poll.timeout after some notifications were already
// delivered; dropping that state write would re-send them on the next cycle.
func (w *Watcher) save(ctx context.Context, state domain.SeenState) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := w.st.Save(saveCtx, state); err != nil {
		return fmt.Errorf("watcher: save state: %w", err)
	}
	return nil
}

// latestStable picks the highest semantic version, not the newest timestamp:
// GitHub often publishes several maintenance branches on the same day, so an
// "updated" timestamp can make go1.26.10 or v3.11.18 look newer than the real
// head (go1.27.3 / v3.15.2). Time is only a tie-breaker.
func latestStable(rs []domain.Release) *domain.Release {
	var best *domain.Release
	for i := range rs {
		r := &rs[i]
		if best == nil {
			best = r
			continue
		}
		switch c := filter.CompareVersion(r.CoreVersion, best.CoreVersion); {
		case c > 0:
			best = r
		case c == 0 && r.EffectiveTime().After(best.EffectiveTime()):
			best = r
		}
	}
	return best
}

func toItem(feed string, r domain.Release, isNew bool) domain.ReleaseItem {
	version := r.Version
	if version == "" {
		version = r.Title
	}
	return domain.ReleaseItem{
		Feed: feed, Version: version, URL: r.URL,
		PublishedAt: r.EffectiveTime(), IsNew: isNew,
	}
}

// Run executes a cycle immediately (when configured), then runs each feed on
// its own interval: feeds with a per-task Interval are polled that often while
// the rest follow Options.Interval. cycles never overlap; ctx cancellation
// propagates into the in-flight HTTP requests.
func (w *Watcher) Run(ctx context.Context) error {
	if w.opt.RunOnStart {
		if err := w.runTasks(ctx, w.tasks); err != nil {
			w.log.Error("initial poll failed", "err", err)
		}
	}
	now := w.now()
	next := make([]time.Time, len(w.tasks))
	for i, t := range w.tasks {
		next[i] = now.Add(w.taskInterval(t))
	}
	// The first scheduled cycle covers every task so a deferred first run
	// establishes the baseline for all feeds at once.
	firstCycle := !w.opt.RunOnStart
	for {
		timer := time.NewTimer(nextWake(w.now(), next))
		select {
		case <-ctx.Done():
			timer.Stop()
			w.log.Info("shutting down")
			return nil
		case <-timer.C:
			now := w.now()
			var due []FeedTask
			if firstCycle {
				firstCycle = false
				due = append(due, w.tasks...)
				for i := range next {
					next[i] = now.Add(w.taskInterval(w.tasks[i]))
				}
			} else {
				for i, t := range w.tasks {
					if !next[i].After(now) {
						due = append(due, t)
						next[i] = now.Add(w.taskInterval(t))
					}
				}
			}
			if len(due) == 0 {
				continue
			}
			if err := w.runTasks(ctx, due); err != nil {
				w.log.Error("poll failed", "err", err)
			}
		}
	}
}

// taskInterval returns the effective polling interval of one task.
func (w *Watcher) taskInterval(t FeedTask) time.Duration {
	if t.Interval > 0 {
		return t.Interval
	}
	return w.opt.Interval
}

// nextWake returns how long to wait until the earliest scheduled task is due.
func nextWake(now time.Time, next []time.Time) time.Duration {
	if len(next) == 0 {
		return time.Hour
	}
	wait := next[0].Sub(now)
	for _, t := range next[1:] {
		if d := t.Sub(now); d < wait {
			wait = d
		}
	}
	if wait <= 0 {
		return time.Millisecond
	}
	return wait
}

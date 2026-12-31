// Package filter decides which feed entries count as stable releases and
// normalises their version strings. Rules are configured per feed.
package filter

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"feedwatch/internal/domain"
	"feedwatch/resources/data/locales"
)

type Rules struct {
	StableOnly bool
	// PrereleaseOnly keeps only entries whose title looks like a prerelease.
	PrereleaseOnly bool
	// TrustSourceStability leaves Release.IsStable as set by the source.
	// GitHub releases carry authoritative is_prerelease/is_draft flags and
	// apply their own stable/prerelease/all scope, so inferring stability from
	// the human-readable title would both mislabel and re-filter them.
	TrustSourceStability bool
	Include              []string
	Exclude              []string
	VersionPattern       string
}

// GitHub release titles are human-readable, not bare version strings, e.g.
//
//	"[release-branch.go1.27] go1.27.3"  (golang/go)
//	"Rust 1.99.1"                       (rust-lang/rust)
//	"v3.15.2"                           (python/cpython)
//
// So instead of anchoring the whole title we extract a 3~4 segment numeric
// core and inspect what follows it. Requiring 3 segments also drops non-version
// tags such as the CPython "Python 3.10 end of life" entry.
const defaultVersionPattern = `(\d+\.\d+\.\d+(?:\.\d+)?)`

var defaultVersionRe = regexp.MustCompile(defaultVersionPattern)

var defaultExcludePatterns = []string{
	`(?i)[-._]?(rc|alpha|beta|pre|dev|nightly|snapshot)\d*$`,
	`(?i)[ab]\d+$`,
}

var defaultExcludeRe = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(defaultExcludePatterns))
	for _, p := range defaultExcludePatterns {
		out = append(out, regexp.MustCompile(p))
	}
	return out
}()

var (
	fallbackCoreRe   = regexp.MustCompile(`\d+(?:\.\d+)+`)
	harmlessSuffixRe = regexp.MustCompile(`^[\s\])}>,;]*$`)
	trimTokenCutset  = "[](){}<>,;\"'"

	prereleaseTokenRe = regexp.MustCompile(
		`(?i)(?:[-._](?:rc|alpha|beta|pre|preview|dev|nightly|snapshot|canary)\d*|` +
			`(?:rc|alpha|beta|pre|preview|dev|nightly|snapshot|canary)\d+$|[ab]\d+$)`,
	)
	prereleaseMetaRe = regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9])(?:rc|alpha|beta|pre|preview|dev|nightly|snapshot|canary)\d*(?:[^a-z0-9]|$)`,
	)
	mentionRe = regexp.MustCompile(`@[A-Za-z0-9_.-]+`)
)

type Filter interface {
	Apply(rs []domain.Release) []domain.Release
	Keep(r domain.Release) (domain.Release, bool)
}

type compiled struct {
	stableOnly           bool
	prereleaseOnly       bool
	trustSourceStability bool
	versionRe            *regexp.Regexp
	include              []*regexp.Regexp
	defaultExclude       []*regexp.Regexp
	exclude              []*regexp.Regexp
}

func compileAll(patterns []string, label string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			if label == "exclude" {
				return nil, errors.New(locales.FilterErrExclude(p, err.Error()))
			}
			return nil, errors.New(locales.FilterErrInclude(p, err.Error()))
		}
		out = append(out, re)
	}
	return out, nil
}

// New compiles all rules up front so a bad regex fails during startup rather
// than in the middle of a poll cycle.
func New(r Rules) (Filter, error) {
	pattern := r.VersionPattern
	if pattern == "" {
		pattern = defaultVersionPattern
	}
	versionRe, err := regexp.Compile(pattern)
	if err != nil {
		return nil, errors.New(locales.FilterErrVersion(pattern, err.Error()))
	}
	include, err := compileAll(r.Include, "include")
	if err != nil {
		return nil, err
	}
	// When stable_only is false the user wants every entry, so only explicit
	// custom excludes apply; the built-in prerelease patterns are informational
	// (they still drive Release.IsStable) rather than filtering.
	var defaultExclude []*regexp.Regexp
	if r.StableOnly {
		defaultExclude = defaultExcludeRe
	}
	exclude, err := compileAll(r.Exclude, "exclude")
	if err != nil {
		return nil, err
	}
	return &compiled{
		stableOnly:           r.StableOnly,
		prereleaseOnly:       r.PrereleaseOnly,
		trustSourceStability: r.TrustSourceStability,
		versionRe:            versionRe,
		include:              include,
		defaultExclude:       defaultExclude,
		exclude:              exclude,
	}, nil
}

// withoutMentions removes @author handles so a handle such as "@dev" is not
// mistaken for a prerelease marker.
func withoutMentions(title string) string {
	return mentionRe.ReplaceAllString(title, "")
}

// extractCore finds the last numeric version triple in a title and returns the
// core plus the match boundaries. A non-empty meaningful suffix (rc1, a1,
// -beta.1, ...) marks a prerelease.
func extractCore(title string) (core string, start, end int, ok bool) {
	matches := defaultVersionRe.FindAllStringSubmatchIndex(title, -1)
	if len(matches) == 0 {
		return "", 0, 0, false
	}
	m := matches[len(matches)-1]
	core = title[m[2]:m[3]]
	if !stableVersion(title, m) {
		return core, m[0], m[1], false
	}
	return core, m[0], m[1], true
}

// looksStable is metadata only; it is independent of the configured rules so
// a notifier can still label prereleases when stable_only is false.
func looksStable(title string) bool {
	_, _, _, ok := extractCore(title)
	if !ok {
		return false
	}
	metaTitle := withoutMentions(title)
	for _, re := range defaultExcludeRe {
		if re.MatchString(metaTitle) {
			return false
		}
	}
	return true
}

// looksPrerelease reports whether a title carries a version and an explicit
// prerelease marker, excluding ordinary non-release titles.
func looksPrerelease(title string) bool {
	if !fallbackCoreRe.MatchString(title) || looksStable(title) {
		return false
	}
	metaTitle := withoutMentions(title)
	return prereleaseTokenRe.MatchString(metaTitle) || prereleaseMetaRe.MatchString(metaTitle)
}

// displayVersion returns the whitespace-delimited token containing the version
// match, e.g. "go1.27.3" from "[release-branch.go1.27] go1.27.3", or "1.99.1"
// from "Rust 1.99.1". This is what appears in the email table.
func displayVersion(title string, matchStart, matchEnd int) string {
	start := matchStart
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(title[:start])
		if unicode.IsSpace(r) {
			break
		}
		start -= size
	}
	end := matchEnd
	for end < len(title) {
		r, size := utf8.DecodeRuneInString(title[end:])
		if unicode.IsSpace(r) {
			break
		}
		end += size
	}
	return strings.Trim(title[start:end], trimTokenCutset)
}

// stableVersion reports whether the matched version looks like a stable
// release. Release titles may carry trailing metadata after the version, such
// as Node.js's "(LTS), @author", which is accepted unless the version token
// or metadata names a prerelease.
func stableVersion(title string, m []int) bool {
	token := displayVersion(title, m[0], m[1])
	if prereleaseTokenRe.MatchString(token) {
		return false
	}
	after := title[m[1]:]
	if harmlessSuffixRe.MatchString(after) {
		return true
	}
	first, _ := utf8.DecodeRuneInString(after)
	if !unicode.IsSpace(first) && first != ',' && first != '(' && first != '[' && first != '-' && first != '—' {
		return false
	}
	meta := mentionRe.ReplaceAllString(after, "")
	return !prereleaseMetaRe.MatchString(meta)
}

func (f *compiled) Keep(r domain.Release) (domain.Release, bool) {
	out, kept, _, _ := f.keep(r)
	return out, kept
}

// TestResult explains how one release title is treated by a rule set.
type TestResult struct {
	Kept bool
	// Reason is empty when Kept is true; otherwise it names the rule that
	// dropped the title.
	Reason         string
	Version        string
	CoreVersion    string
	Stable         bool
	VersionMatched bool
}

// Test runs the rule set against one release title and reports the parsed
// version and why the title would be kept or dropped.
func Test(r Rules, title string) (TestResult, error) {
	filtered, err := New(r)
	if err != nil {
		return TestResult{}, err
	}
	f := filtered.(*compiled)
	rel, kept, reason, matched := f.keep(domain.Release{Title: title})
	return TestResult{
		Kept:           kept,
		Reason:         reason,
		Version:        rel.Version,
		CoreVersion:    rel.CoreVersion,
		Stable:         looksStable(strings.TrimSpace(title)),
		VersionMatched: matched,
	}, nil
}

func (f *compiled) keep(r domain.Release) (domain.Release, bool, string, bool) {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		return r, false, locales.FilterReasonEmptyTitle(), false
	}
	if !f.trustSourceStability {
		r.IsStable = looksStable(title)
	}

	matches := f.versionRe.FindAllStringSubmatchIndex(title, -1)
	versionMatched := len(matches) > 0
	if f.stableOnly && !versionMatched {
		return r, false, locales.FilterReasonVersionRegexUnmatched(), false
	}
	if versionMatched {
		m := matches[len(matches)-1]
		if f.stableOnly && !stableVersion(title, m) {
			return r, false, locales.FilterReasonPrerelease(), true
		}
		if len(m) >= 4 {
			r.CoreVersion = title[m[2]:m[3]]
		} else {
			r.CoreVersion = title[m[0]:m[1]]
		}
		if display := displayVersion(title, m[0], m[1]); display != "" {
			r.Version = display
		}
	}
	if r.CoreVersion == "" {
		r.CoreVersion = fallbackCoreRe.FindString(title)
	}
	if r.Version == "" {
		r.Version = title
	}
	if f.prereleaseOnly {
		if r.IsStable {
			return r, false, locales.FilterReasonNotPrerelease(), versionMatched
		}
		if !f.trustSourceStability && !looksPrerelease(title) {
			return r, false, locales.FilterReasonNotPrerelease(), versionMatched
		}
	}

	metaTitle := withoutMentions(title)
	for _, re := range f.defaultExclude {
		if re.MatchString(metaTitle) {
			return r, false, locales.FilterReasonDefaultPrereleaseExcluded(re.String()), versionMatched
		}
	}
	for _, re := range f.exclude {
		if re.MatchString(title) {
			return r, false, locales.FilterReasonExcludedByRegex(re.String()), versionMatched
		}
	}
	if len(f.include) > 0 {
		matched := false
		for _, re := range f.include {
			if re.MatchString(title) {
				matched = true
				break
			}
		}
		if !matched {
			return r, false, locales.FilterReasonIncludeUnmatched(), versionMatched
		}
	}
	return r, true, "", versionMatched
}

func (f *compiled) Apply(rs []domain.Release) []domain.Release {
	out := make([]domain.Release, 0, len(rs))
	for _, r := range rs {
		if kept, ok := f.Keep(r); ok {
			out = append(out, kept)
		}
	}
	return out
}

// CompareVersion compares two dotted numeric cores (1.9.0 < 1.10.0).
// Invalid cores compare equal, letting the caller fall back to timestamps.
func CompareVersion(a, b string) int {
	as, okA := versionSegments(a)
	bs, okB := versionSegments(b)
	if !okA || !okB {
		return 0
	}
	n := max(len(bs), len(as))
	for i := range n {
		av, bv := 0, 0
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		if av != bv {
			if av > bv {
				return 1
			}
			return -1
		}
	}
	return 0
}

func versionSegments(core string) ([]int, bool) {
	if core == "" {
		return nil, false
	}
	parts := strings.Split(core, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

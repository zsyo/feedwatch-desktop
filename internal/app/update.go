package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/mod/semver"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
)

const updateReleasesURL = "https://api.github.com/repos/zsyo/feedwatch-desktop/releases?per_page=20"

type updateRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	HTMLURL    string `json:"html_url"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}

// CheckUpdate implements ui.Controller. It queries GitHub Releases in the
// background and reports the comparison result or an error to done.
func (a *App) CheckUpdate(channel, currentVersion string, done func(domain.UpdateInfo, error)) {
	go func() {
		info, err := a.checkUpdate(channel, currentVersion)
		if done != nil {
			done(info, err)
		}
	}()
}

func (a *App) checkUpdate(channel, currentVersion string) (domain.UpdateInfo, error) {
	ch, err := config.NormalizeUpdateChannel(channel)
	if err != nil {
		return domain.UpdateInfo{}, err
	}
	cfg := a.Config()
	client, err := buildHTTPClient(cfg)
	if err != nil {
		return domain.UpdateInfo{}, err
	}
	if client == nil {
		client = &http.Client{Timeout: cfg.HTTP.Timeout.D()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.Timeout.D())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateReleasesURL, nil)
	if err != nil {
		return domain.UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", cfg.HTTP.UserAgent)
	if token := strings.TrimSpace(cfg.GitHubToken); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return domain.UpdateInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.UpdateInfo{}, fmt.Errorf("GitHub Releases: HTTP %d", resp.StatusCode)
	}
	var releases []updateRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return domain.UpdateInfo{}, fmt.Errorf("decode releases: %w", err)
	}
	for _, r := range releases {
		if r.Draft || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		if ch == config.UpdateChannelStable && r.Prerelease {
			continue
		}
		tag := strings.TrimSpace(r.TagName)
		if canonicalVersion(currentVersion) == "" || canonicalVersion(tag) == "" {
			a.log.Warn("cannot compare update versions", "current", currentVersion, "latest", tag)
		}
		return classifyUpdate(tag, strings.TrimSpace(r.HTMLURL), currentVersion), nil
	}
	return domain.UpdateInfo{Status: domain.UpdateNone}, nil
}

// classifyUpdate compares the running version with the matching release tag.
// An unparsable version is treated as an available update so dev builds still
// offer the release link instead of claiming to be current.
func classifyUpdate(tag, releaseURL, currentVersion string) domain.UpdateInfo {
	info := domain.UpdateInfo{
		Status:  domain.UpdateAvailable,
		Version: tag,
		URL:     releaseURL,
	}
	current := canonicalVersion(currentVersion)
	latest := canonicalVersion(tag)
	if current != "" && latest != "" && semver.Compare(latest, current) <= 0 {
		info.Status = domain.UpdateCurrent
		info.URL = ""
	}
	return info
}

// canonicalVersion accepts both "0.1.1" and "v0.1.1" and returns the
// canonical "v..." form expected by semver, or empty for non-semver values.
func canonicalVersion(raw string) string {
	v := strings.TrimSpace(raw)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if v == "" {
		return ""
	}
	return semver.Canonical("v" + v)
}

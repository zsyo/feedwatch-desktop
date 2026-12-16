package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"feedwatch/internal/config"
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
// background and reports the latest matching version or an error to done.
func (a *App) CheckUpdate(channel string, done func(string, error)) {
	go func() {
		msg, err := a.checkUpdate(channel)
		if done != nil {
			done(msg, err)
		}
	}()
}

func (a *App) checkUpdate(channel string) (string, error) {
	ch, err := config.NormalizeUpdateChannel(channel)
	if err != nil {
		return "", err
	}
	cfg := a.Config()
	client, err := buildHTTPClient(cfg)
	if err != nil {
		return "", err
	}
	if client == nil {
		client = &http.Client{Timeout: cfg.HTTP.Timeout.D()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.Timeout.D())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateReleasesURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", cfg.HTTP.UserAgent)
	if token := strings.TrimSpace(cfg.GitHubToken); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub Releases: HTTP %d", resp.StatusCode)
	}
	var releases []updateRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return "", fmt.Errorf("decode releases: %w", err)
	}
	for _, r := range releases {
		if r.Draft || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		if ch == config.UpdateChannelStable && r.Prerelease {
			continue
		}
		return "最新版本：" + r.TagName, nil
	}
	return "暂无可用版本", nil
}

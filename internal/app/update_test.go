package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/domain"
)

func TestClassifyUpdate(t *testing.T) {
	const releaseURL = "https://github.com/zsyo/feedwatch-desktop/releases/tag/v0.2.0"

	tests := []struct {
		name    string
		tag     string
		current string
		want    domain.UpdateStatus
	}{
		{name: "older current without v prefix", tag: "v0.2.0", current: "0.1.1", want: domain.UpdateAvailable},
		{name: "equal versions", tag: "v0.2.0", current: "v0.2.0", want: domain.UpdateCurrent},
		{name: "newer current", tag: "v0.2.0", current: "0.3.0", want: domain.UpdateCurrent},
		{name: "prerelease current", tag: "v0.2.0", current: "v0.2.0-beta.1", want: domain.UpdateAvailable},
		{name: "unparsable current", tag: "v0.2.0", current: "dev", want: domain.UpdateAvailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := classifyUpdate(tt.tag, releaseURL, tt.current)
			if info.Status != tt.want {
				t.Fatalf("status = %q, want %q", info.Status, tt.want)
			}
			if info.Version != tt.tag {
				t.Fatalf("version = %q, want %q", info.Version, tt.tag)
			}
			wantURL := releaseURL
			if tt.want == domain.UpdateCurrent {
				wantURL = ""
			}
			if info.URL != wantURL {
				t.Fatalf("url = %q, want %q", info.URL, wantURL)
			}
		})
	}
}

func TestCanonicalVersion(t *testing.T) {
	for _, raw := range []string{"0.1.1", "v0.1.1", " V0.1.1 "} {
		if got := canonicalVersion(raw); got != "v0.1.1" {
			t.Fatalf("canonicalVersion(%q) = %q, want v0.1.1", raw, got)
		}
	}
	if got := canonicalVersion("dev"); got != "" {
		t.Fatalf("canonicalVersion(dev) = %q, want empty", got)
	}
}

func TestUnreadFeedsFromState(t *testing.T) {
	state := domain.NewSeenState()
	partial := state.EnsureFeed("partial")
	partial.Releases = []domain.Release{{ID: "read"}, {ID: "unread"}}
	partial.ReadIDs["read"] = time.Now()
	clear := state.EnsureFeed("clear")
	clear.Releases = []domain.Release{{ID: "read"}}
	clear.ReadIDs["read"] = time.Now()
	empty := state.EnsureFeed("empty")
	empty.Releases = []domain.Release{{}}

	got := unreadFeedsFromState(state)
	want := map[string]bool{"partial": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unread feeds = %v, want %v", got, want)
	}
}

func TestLogSubscriptionChange(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	old := config.RepoConfig{Name: "demo", Type: "atom", URL: "https://example.test/old.xml", Token: "secret-token"}
	next := old
	next.URL = "https://example.test/new.xml"
	logSubscriptionChange(log, "update", old, next, "")

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("decode log: %v", err)
	}
	if entry["msg"] != "subscription config changed" || entry["action"] != "update" {
		t.Fatalf("unexpected log entry: %v", entry)
	}
	if entry["old_url"] != old.URL || entry["url"] != next.URL || entry["url_changed"] != true {
		t.Fatalf("log does not record the address change: %v", entry)
	}
	if bytes.Contains(buf.Bytes(), []byte("secret-token")) {
		t.Error("token must not appear in the log")
	}
}

func TestIsInstallerProcess(t *testing.T) {
	appDir := filepath.Join(`C:\Program Files`, "FeedWatch")
	tests := []struct {
		name      string
		exe       string
		path      string
		appDir    string
		installer bool
	}{
		{
			name:      "installer executable",
			exe:       "feedwatch-setup-0.4.0-amd64.exe",
			path:      filepath.Join(`C:\Users\me\Downloads`, "feedwatch-setup-0.4.0-amd64.exe"),
			appDir:    appDir,
			installer: true,
		},
		{
			name:      "installer executable case insensitive",
			exe:       "FEEDWATCH-SETUP-0.4.0-AMD64.EXE",
			path:      filepath.Join(`C:\Users\me\Downloads`, "FEEDWATCH-SETUP-0.4.0-AMD64.EXE"),
			appDir:    appDir,
			installer: true,
		},
		{
			name:      "uninstaller in app dir",
			exe:       "Uninstall.exe",
			path:      filepath.Join(appDir, "Uninstall.exe"),
			appDir:    appDir,
			installer: true,
		},
		{
			name:      "uninstaller outside app dir",
			exe:       "unins000.exe",
			path:      filepath.Join(`C:\Other`, "unins000.exe"),
			appDir:    appDir,
			installer: false,
		},
		{
			name:      "app executable",
			exe:       "FeedWatch.exe",
			path:      filepath.Join(appDir, "FeedWatch.exe"),
			appDir:    appDir,
			installer: false,
		},
		{
			name:      "uninstaller without app dir",
			exe:       "Uninstall.exe",
			path:      filepath.Join(appDir, "Uninstall.exe"),
			appDir:    "",
			installer: false,
		},
		{
			name:      "uninstaller without path",
			exe:       "Uninstall.exe",
			path:      "",
			appDir:    appDir,
			installer: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isInstallerProcess(tt.exe, tt.path, tt.appDir); got != tt.installer {
				t.Fatalf("isInstallerProcess(%q, %q, %q) = %v, want %v", tt.exe, tt.path, tt.appDir, got, tt.installer)
			}
		})
	}
}

func TestIsInstallerCloser(t *testing.T) {
	installers := map[uint32]bool{100: true, 200: true}
	tests := []struct {
		name      string
		exe       string
		parentPID uint32
		closer    bool
	}{
		{name: "powershell spawned by installer", exe: "powershell.exe", parentPID: 100, closer: true},
		{name: "powershell case insensitive", exe: "POWERSHELL.EXE", parentPID: 200, closer: true},
		{name: "powershell spawned by unrelated process", exe: "powershell.exe", parentPID: 300, closer: false},
		{name: "other process spawned by installer", exe: "cmd.exe", parentPID: 100, closer: false},
		{name: "no installers", exe: "powershell.exe", parentPID: 100, closer: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pids := installers
			if tt.name == "no installers" {
				pids = map[uint32]bool{}
			}
			if got := isInstallerCloser(tt.exe, tt.parentPID, pids); got != tt.closer {
				t.Fatalf("isInstallerCloser(%q, %d) = %v, want %v", tt.exe, tt.parentPID, got, tt.closer)
			}
		})
	}
}
